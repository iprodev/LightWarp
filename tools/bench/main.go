// Command bench measures LightWarp's transfer speed, CPU use and memory with
// the WireGuard and the MASQUE transport, against local fake WARP edges:
//
//	go build -o /tmp/lightwarp ./cmd/lightwarp
//	go run ./tools/bench -bin /tmp/lightwarp
//
// LightWarp runs pinned to one CPU core (taskset -c 0); the fake edge and the
// load generator run on another core. The results show what one core of
// LightWarp can move and how much CPU and memory it needs for it; the CPU
// time per GiB is LightWarp's own cost, whichever side limited the speed.
// Over the Internet the network and Cloudflare decide the speed.
//
// On a shared VM the speed drifts over minutes. Repeating transports, e.g.
// -transports wireguard,masque,masque,wireguard, runs interleaved passes and
// reports the median over all of them.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	xproxy "golang.org/x/net/proxy"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
	"github.com/iprodev/LightWarp/internal/warp"
)

type measurement struct {
	Bytes       int64
	Seconds     float64
	CPUSec      float64 // LightWarp
	BenchCPUSec float64 // this process: the fake edge and the load generator
	PeakRSS     int64
}

func (m measurement) mbits() float64     { return float64(m.Bytes) * 8 / m.Seconds / 1e6 }
func (m measurement) cpuPct() float64    { return m.CPUSec / m.Seconds * 100 }
func (m measurement) cpuPerGiB() float64 { return m.CPUSec / (float64(m.Bytes) / (1 << 30)) }
func (m measurement) String() string {
	return fmt.Sprintf("%.0f Mbit/s, CPU %.0f%% (edge+client %.0f%%), %.2f CPU-s/GiB, peak RSS %.1f MB",
		m.mbits(), m.cpuPct(), m.BenchCPUSec/m.Seconds*100, m.cpuPerGiB(), float64(m.PeakRSS)/1e6)
}

type idleSample struct {
	CPU float64 // percent of one core
	RSS int64
}

// summary holds the medians of a test's runs and its highest RSS.
type summary struct {
	Mbits     float64
	CPUPerGiB float64
	CPUPct    float64 // percent of one core
	PeakRSS   int64
}

type report struct {
	Transport string
	Tunnels   int
	Size      int64                    // bytes per single-connection test
	Streams   int                      // connections per tunnel in the parallel test
	IdleCPU   float64                  // median, percent of one core
	IdleRSS   int64                    // median
	Tests     map[string]summary       // medians of each test
	Runs      map[string][]measurement // every run
	Idle      []idleSample             // every pass
}

// merge adds another pass of the same transport.
func (r *report) merge(o report) {
	for t, ms := range o.Runs {
		r.Runs[t] = append(r.Runs[t], ms...)
	}
	r.Idle = append(r.Idle, o.Idle...)
}

// finish computes the medians of all passes.
func (r *report) finish() {
	r.Tests = map[string]summary{}
	for t, ms := range r.Runs {
		s := summary{
			Mbits:     medianOf(ms, measurement.mbits),
			CPUPerGiB: medianOf(ms, measurement.cpuPerGiB),
			CPUPct:    medianOf(ms, measurement.cpuPct),
		}
		for _, m := range ms {
			s.PeakRSS = max(s.PeakRSS, m.PeakRSS)
		}
		r.Tests[t] = s
	}
	r.IdleCPU = medianOf(r.Idle, func(i idleSample) float64 { return i.CPU })
	r.IdleRSS = int64(medianOf(r.Idle, func(i idleSample) float64 { return float64(i.RSS) }))
}

// medianOf is the median of f over xs (the mean of the middle two for an even
// count).
func medianOf[T any](xs []T, f func(T) float64) float64 {
	v := make([]float64, len(xs))
	for i, x := range xs {
		v[i] = f(x)
	}
	sort.Float64s(v)
	n := len(v)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return v[n/2]
	}
	return (v[n/2-1] + v[n/2]) / 2
}

var (
	bin        = flag.String("bin", "", "lightwarp binary to measure (required)")
	transports = flag.String("transports", "wireguard,masque", "transports to compare; repeat them to interleave passes")
	tunnels    = flag.Int("n", 4, "tunnels")
	sizeFlag   = flag.String("size", "512MiB", "bytes per single-connection test")
	streams    = flag.Int("streams", 4, "connections per tunnel in the parallel test")
	rounds     = flag.Int("rounds", 3, "repetitions per test (the median is reported)")
	idle       = flag.Duration("idle", 60*time.Second, "idle CPU measurement window")
	lwCPUs     = flag.String("lw-cpus", "0", "CPUs for LightWarp (taskset list, empty = no pinning)")
	benchCPUs  = flag.String("bench-cpus", "1", "CPUs for the fake edge and the load generator")
	jsonOut    = flag.String("json", "", "also write the results to this JSON file")
	profileDir = flag.String("profile", "", "save a CPU profile of LightWarp during each test into this directory")
	reportFile = flag.String("report", "", "print the table of a saved -json result instead of measuring")
	pacedRate  = flag.Int("paced", 100, "Mbit/s of the fixed-rate download test (0 = skip)")
	pacedFor   = flag.Duration("paced-for", 20*time.Second, "length of the fixed-rate download test")
)

const (
	testDown     = "download, 1 connection"
	testUp       = "upload, 1 connection"
	testParallel = "download, all tunnels in parallel"
	testPaced    = "download at a fixed rate"
)

func main() {
	flag.Parse()
	if *reportFile != "" {
		b, err := os.ReadFile(*reportFile)
		if err != nil {
			log.Fatal(err)
		}
		var reports []report
		if err := json.Unmarshal(b, &reports); err != nil {
			log.Fatal(err)
		}
		for i := range reports {
			reports[i].finish()
		}
		printTable(reports)
		return
	}
	if *bin == "" {
		log.Fatal("-bin is required (go build -o /tmp/lightwarp ./cmd/lightwarp)")
	}
	pinSelf()
	size, err := config.ParseSize(*sizeFlag)
	if err != nil {
		log.Fatal(err)
	}
	byName := map[string]*report{}
	var order []string
	for _, t := range strings.Split(*transports, ",") {
		t = strings.TrimSpace(t)
		log.Printf("== %s: %d tunnels", t, *tunnels)
		r, err := run(t, size)
		if err != nil {
			log.Fatalf("%s: %v", t, err)
		}
		if prev := byName[t]; prev != nil {
			prev.merge(r)
			continue
		}
		byName[t] = &r
		order = append(order, t)
	}
	var reports []report
	for _, t := range order {
		byName[t].finish()
		reports = append(reports, *byName[t])
	}
	printTable(reports)
	if *jsonOut != "" {
		b, _ := json.MarshalIndent(reports, "", "  ")
		if err := os.WriteFile(*jsonOut, b, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// pinSelf re-executes the benchmark under taskset so the edge and the load
// generator stay off LightWarp's core.
func pinSelf() {
	if *benchCPUs == "" || os.Getenv("LW_BENCH_PINNED") != "" {
		return
	}
	ts, err := exec.LookPath("taskset")
	if err != nil {
		log.Print("taskset not found: running without CPU pinning")
		return
	}
	self, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	args := append([]string{ts, "-c", *benchCPUs, self}, os.Args[1:]...)
	env := append(os.Environ(), "LW_BENCH_PINNED=1")
	log.Fatal(syscall.Exec(ts, args, env))
}

func freeBase(n int) int {
	for base := 47000; base < 60000; base += n + 3 {
		ok := true
		var lns []net.Listener
		for i := 0; i < n; i++ {
			ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(base+i))
			if err != nil {
				ok = false
				break
			}
			lns = append(lns, ln)
		}
		for _, ln := range lns {
			ln.Close()
		}
		if ok {
			return base
		}
	}
	log.Fatal("no free port range")
	return 0
}

func run(transport string, size int64) (report, error) {
	rep := report{Transport: transport, Tunnels: *tunnels, Size: size, Streams: *streams, Runs: map[string][]measurement{}}
	dir, err := os.MkdirTemp("", "lw-bench-")
	if err != nil {
		return rep, err
	}
	defer os.RemoveAll(dir)

	var accounts []*warp.Account
	var tunnelCfg, trace string
	switch transport {
	case config.TransportMASQUE:
		mq, err := fakewarp.StartMasque(*tunnels)
		if err != nil {
			return rep, err
		}
		defer mq.Close()
		accounts, trace = mq.Accounts, mq.TraceURL()
		tunnelCfg = fmt.Sprintf("  transport: masque\n  masque:\n    endpoints: [%q]\n", mq.Endpoint())
	case config.TransportWireGuard:
		srv, err := fakewarp.Start(*tunnels)
		if err != nil {
			return rep, err
		}
		defer srv.Close()
		accounts, trace = srv.Accounts, srv.TraceURL()
		tunnelCfg = fmt.Sprintf("  endpoints: [%q]\n", srv.Endpoint())
	default:
		return rep, fmt.Errorf("unknown transport %q", transport)
	}
	data := filepath.Join(dir, "data")
	store, err := warp.OpenStore(data)
	if err != nil {
		return rep, err
	}
	if err := store.Add(accounts...); err != nil {
		return rep, err
	}
	base := freeBase(*tunnels + 1)
	apiAddr := "127.0.0.1:" + strconv.Itoa(base+*tunnels)
	cfg := fmt.Sprintf(`data_dir: %s
count: %d
socks_base_port: %d
pool: {socks: "", http: ""}
api: {listen: %q, pprof: %v}
warp: {auto_register: false}
tunnel:
%shealth:
  url: %s
`, data, *tunnels, base, apiAddr, *profileDir != "", tunnelCfg, trace)
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		return rep, err
	}

	args := []string{*bin, "run", "-c", cfgPath}
	if *lwCPUs != "" {
		if ts, err := exec.LookPath("taskset"); err == nil {
			args = append([]string{ts, "-c", *lwCPUs}, args...)
		}
	}
	logf, err := os.Create(filepath.Join(dir, "lightwarp.log"))
	if err != nil {
		return rep, err
	}
	defer logf.Close()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdout, cmd.Stderr = logf, logf
	if err := cmd.Start(); err != nil {
		return rep, err
	}
	pid := cmd.Process.Pid // taskset execs the binary: same PID
	defer func() {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		_ = cmd.Wait()
	}()
	if err := waitHealthy(apiAddr, *tunnels, 90*time.Second); err != nil {
		b, _ := os.ReadFile(filepath.Join(dir, "lightwarp.log"))
		return rep, fmt.Errorf("%w\n%s", err, b)
	}

	log.Printf("healthy; settling for 35s")
	time.Sleep(35 * time.Second)
	c0 := cpuSeconds(pid)
	time.Sleep(*idle)
	is := idleSample{CPU: (cpuSeconds(pid) - c0) / idle.Seconds() * 100, RSS: rssBytes(pid)}
	rep.Idle = append(rep.Idle, is)
	log.Printf("idle: CPU %.2f%%, RSS %.1f MB", is.CPU, float64(is.RSS)/1e6)

	port := func(i int) int { return base + i }
	per := size / int64(*streams)
	tests := []struct {
		name string
		fn   func() (int64, error)
	}{
		{testDown, func() (int64, error) { return download(port(0), size) }},
		{testUp, func() (int64, error) { return upload(port(0), size) }},
		{testParallel, func() (int64, error) { return parallel(port, *tunnels, *streams, per) }},
	}
	if *pacedRate > 0 {
		tests = append(tests, struct {
			name string
			fn   func() (int64, error)
		}{testPaced, func() (int64, error) { return pacedDownload(port(0), *pacedRate, *pacedFor) }})
	}
	for _, tc := range tests {
		var ms []measurement
		for r := 0; r < *rounds; r++ {
			time.Sleep(3 * time.Second)
			if r == 0 && *profileDir != "" {
				go profile(apiAddr, filepath.Join(*profileDir, transport+"-"+strings.ReplaceAll(strings.ReplaceAll(tc.name, ",", ""), " ", "-")+".pprof"))
			}
			m, err := measure(pid, tc.fn)
			if err != nil {
				return rep, fmt.Errorf("%s: %w", tc.name, err)
			}
			log.Printf("%s #%d: %s", tc.name, r+1, m)
			ms = append(ms, m)
		}
		rep.Runs[tc.name] = ms
	}
	return rep, nil
}

// profile saves a 3-second CPU profile of LightWarp.
func profile(api, path string) {
	resp, err := http.Get("http://" + api + "/debug/pprof/profile?seconds=3")
	if err != nil {
		log.Printf("profile: %v", err)
		return
	}
	defer resp.Body.Close()
	f, err := os.Create(path)
	if err != nil {
		log.Printf("profile: %v", err)
		return
	}
	defer f.Close()
	_, _ = io.Copy(f, resp.Body)
}

func waitHealthy(api string, n int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://" + api + "/api/status")
		if err == nil {
			var st struct{ Healthy int }
			_ = json.NewDecoder(resp.Body).Decode(&st)
			resp.Body.Close()
			if st.Healthy >= n {
				return nil
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return errors.New("tunnels did not become healthy")
}

func measure(pid int, fn func() (int64, error)) (measurement, error) {
	var peak atomic.Int64
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		t := time.NewTicker(20 * time.Millisecond)
		defer t.Stop()
		for {
			if r := rssBytes(pid); r > peak.Load() {
				peak.Store(r)
			}
			select {
			case <-stop:
				return
			case <-t.C:
			}
		}
	}()
	self := os.Getpid()
	c0, b0 := cpuSeconds(pid), cpuSeconds(self)
	start := time.Now()
	n, err := fn()
	wall := time.Since(start).Seconds()
	c1, b1 := cpuSeconds(pid), cpuSeconds(self)
	close(stop)
	wg.Wait()
	return measurement{Bytes: n, Seconds: wall, CPUSec: c1 - c0, BenchCPUSec: b1 - b0, PeakRSS: peak.Load()}, err
}

// cpuSeconds is the user+system CPU time of a process (all threads).
func cpuSeconds(pid int) float64 {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0
	}
	s := string(b)
	f := strings.Fields(s[strings.LastIndexByte(s, ')')+2:])
	// Fields after the command name start at field 3 (state); utime and
	// stime are fields 14 and 15, in clock ticks of 1/100 s.
	ut, _ := strconv.ParseFloat(f[11], 64)
	st, _ := strconv.ParseFloat(f[12], 64)
	return (ut + st) / 100
}

func rssBytes(pid int) int64 {
	f, err := os.Open(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "VmRSS:"); ok {
			kb, _ := strconv.ParseInt(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "kB")), 10, 64)
			return kb * 1024
		}
	}
	return 0
}

func client(port int) *http.Client {
	d, _ := xproxy.SOCKS5("tcp", "127.0.0.1:"+strconv.Itoa(port), nil, xproxy.Direct)
	return &http.Client{Timeout: 10 * time.Minute, Transport: &http.Transport{
		DialContext:        d.(xproxy.ContextDialer).DialContext,
		DisableCompression: true,
	}}
}

func download(port int, size int64) (int64, error) {
	resp, err := client(port).Get(fmt.Sprintf("http://%s/stream?bytes=%d", fakewarp.ServerIP, size))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	buf := make([]byte, 256<<10)
	var n int64
	for {
		k, err := resp.Body.Read(buf)
		n += int64(k)
		if err == io.EOF {
			break
		}
		if err != nil {
			return n, err
		}
	}
	if n != size {
		return n, fmt.Errorf("got %d of %d bytes", n, size)
	}
	return n, nil
}

// pacedDownload reads for d at rate Mbit/s; TCP flow control slows the sender
// down to the same rate.
func pacedDownload(port, rate int, d time.Duration) (int64, error) {
	size := int64(float64(rate) * 1e6 / 8 * d.Seconds())
	resp, err := client(port).Get(fmt.Sprintf("http://%s/stream?bytes=%d", fakewarp.ServerIP, size))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	buf := make([]byte, 32<<10)
	bytesPerSec := float64(rate) * 1e6 / 8
	start := time.Now()
	var n int64
	for {
		k, err := resp.Body.Read(buf)
		n += int64(k)
		if err == io.EOF {
			break
		}
		if err != nil {
			return n, err
		}
		if ahead := time.Duration(float64(n)/bytesPerSec*float64(time.Second)) - time.Since(start); ahead > 0 {
			time.Sleep(ahead)
		}
	}
	if n != size {
		return n, fmt.Errorf("got %d of %d bytes", n, size)
	}
	return n, nil
}

// zeros is an upload body of n bytes.
type zeros struct{ n int64 }

func (z *zeros) Read(p []byte) (int, error) {
	if z.n <= 0 {
		return 0, io.EOF
	}
	k := min(int64(len(p)), z.n)
	clear(p[:k])
	z.n -= k
	return int(k), nil
}

func upload(port int, size int64) (int64, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		"http://"+fakewarp.ServerIP+"/sink", &zeros{n: size})
	if err != nil {
		return 0, err
	}
	req.ContentLength = size
	resp, err := client(port).Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	got, _ := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if got != size {
		return got, fmt.Errorf("server got %d of %d bytes", got, size)
	}
	return got, nil
}

func parallel(port func(int) int, tunnels, streams int, per int64) (int64, error) {
	var total atomic.Int64
	var wg sync.WaitGroup
	errs := make(chan error, tunnels*streams)
	for t := 0; t < tunnels; t++ {
		for s := 0; s < streams; s++ {
			wg.Add(1)
			go func(p int) {
				defer wg.Done()
				n, err := download(p, per)
				total.Add(n)
				if err != nil {
					errs <- err
				}
			}(port(t))
		}
	}
	wg.Wait()
	close(errs)
	return total.Load(), <-errs
}

func printTable(reps []report) {
	r0 := reps[0]
	size, conns := r0.Size, r0.Streams
	if size == 0 || conns == 0 { // results saved before these fields existed
		size, _ = config.ParseSize(*sizeFlag)
		conns = *streams
	}
	fmt.Printf("\nLightWarp on one CPU core; %d tunnels; single tests move %s, the parallel test %d tunnels × %d connections × %s; median of %d runs.\n\n",
		r0.Tunnels, config.FormatSize(size), r0.Tunnels, conns, config.FormatSize(size/int64(conns)), len(r0.Runs[testDown]))
	fmt.Print("| |")
	for _, r := range reps {
		fmt.Printf(" %s |", r.Transport)
	}
	fmt.Print("\n|---|")
	for range reps {
		fmt.Print("---:|")
	}
	fmt.Println()
	row := func(name string, cell func(report) string) {
		fmt.Printf("| %s |", name)
		for _, r := range reps {
			fmt.Printf(" %s |", cell(r))
		}
		fmt.Println()
	}
	label := map[string]string{
		testDown: testDown, testUp: testUp,
		testParallel: fmt.Sprintf("download, %d tunnels × %d connections", r0.Tunnels, conns),
	}
	for _, t := range []string{testDown, testUp, testParallel} {
		row(label[t], func(r report) string { return fmt.Sprintf("%.0f Mbit/s", r.Tests[t].Mbits) })
	}
	for _, t := range []string{testDown, testUp, testParallel} {
		row("CPU time per GiB, "+label[t], func(r report) string { return fmt.Sprintf("%.1f s", r.Tests[t].CPUPerGiB) })
	}
	if _, ok := r0.Tests[testPaced]; ok {
		row(fmt.Sprintf("CPU while downloading at %d Mbit/s", *pacedRate), func(r report) string { return fmt.Sprintf("%.0f %%", r.Tests[testPaced].CPUPct) })
	}
	row("peak RSS under load", func(r report) string {
		var peak int64
		for _, m := range r.Tests {
			peak = max(peak, m.PeakRSS)
		}
		return fmt.Sprintf("%.0f MB", float64(peak)/1e6)
	})
	row("idle CPU", func(r report) string { return fmt.Sprintf("%.2f %%", r.IdleCPU) })
	row("idle RSS", func(r report) string { return fmt.Sprintf("%.1f MB", float64(r.IdleRSS)/1e6) })
}
