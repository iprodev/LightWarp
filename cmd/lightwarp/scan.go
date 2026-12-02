package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/internal/scanner"
	"github.com/iprodev/LightWarp/internal/warp"
	"github.com/iprodev/LightWarp/internal/wg"
)

func cmdScan(args []string) error {
	fs, cfgPath := flagSet("scan")
	data := fs.String("data", "", "data directory (overrides config)")
	samples := fs.Int("n", 300, "number of random endpoints to probe")
	top := fs.Int("top", 10, "how many results to print")
	rate := fs.Int("rate", 40, "probes per second")
	timeout := fs.Duration("timeout", time.Second, "per-probe timeout")
	tries := fs.Int("tries", 1, "probes per endpoint (more = loss estimate)")
	v6 := fs.Bool("6", false, "scan IPv6 ranges too")
	only6 := fs.Bool("6only", false, "scan only IPv6 ranges")
	portsFlag := fs.String("ports", "", "comma separated ports (default: all known WARP ports)")
	endpoints := fs.String("endpoints", "", "comma separated endpoints to test instead of random ones")
	noise := fs.Int("noise", 0, "junk packets before each probe (DPI evasion)")
	out := fs.String("o", "", "write the endpoints (one per line) to this file")
	asJSON := fs.Bool("json", false, "print JSON")
	parse(fs, args)

	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	dir := cfg.DataDir
	if *data != "" {
		dir = *data
	}
	store, err := warp.OpenStore(dir)
	if err != nil {
		return err
	}
	ctx, cancel := interruptible()
	defer cancel()

	accounts := store.Active()
	if len(accounts) == 0 {
		fmt.Fprintln(os.Stderr, "no account yet; registering one (the scanner needs a registered key)...")
		a, err := warp.NewClient(nil).Register(ctx)
		if err != nil {
			return fmt.Errorf("register: %w", err)
		}
		if err := store.Add(a); err != nil {
			return err
		}
		accounts = []*warp.Account{a}
	}

	opts := scanner.Options{
		Identities:  identities(accounts, cfg.Tunnel.Reserved),
		Samples:     *samples,
		IPv4:        !*only6,
		IPv6:        *v6 || *only6,
		Rate:        *rate,
		Timeout:     *timeout,
		Tries:       *tries,
		Concurrency: 128,
		Noise:       wg.NoiseConfig{Count: *noise, MinSize: 10, MaxSize: 40, Delay: time.Millisecond},
	}
	if !*v6 && !*only6 {
		if has4, has6 := netutil.HostFamilies(); !has4 && has6 {
			fmt.Fprintln(os.Stderr, "no IPv4 connectivity: scanning IPv6 endpoints")
			opts.IPv4, opts.IPv6 = false, true
		}
	}
	if *portsFlag != "" {
		for _, p := range strings.Split(*portsFlag, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil || n < 1 || n > 65535 {
				return fmt.Errorf("bad port %q", p)
			}
			opts.Ports = append(opts.Ports, uint16(n))
		}
	}
	if *endpoints != "" {
		for _, e := range strings.Split(*endpoints, ",") {
			ap, err := netip.ParseAddrPort(strings.TrimSpace(e))
			if err != nil {
				return fmt.Errorf("bad endpoint %q (use IP:port)", e)
			}
			opts.Candidates = append(opts.Candidates, ap)
		}
	}
	if !*asJSON {
		opts.Progress = func(done, total, ok int) {
			if done%10 == 0 || done == total {
				fmt.Fprintf(os.Stderr, "\rscanned %d/%d, %d answered", done, total, ok)
			}
		}
	}
	start := time.Now()
	res, err := scanner.Scan(ctx, opts)
	if !*asJSON {
		fmt.Fprintln(os.Stderr)
	}
	if err != nil && len(res) == 0 {
		return err
	}
	if len(res) == 0 {
		return errors.New("no endpoint answered; the network may block WireGuard/UDP (try --noise 5, other --ports or -6)")
	}
	if *top > 0 && len(res) > *top {
		res = res[:*top]
	}
	if *out != "" {
		var b strings.Builder
		for _, r := range res {
			b.WriteString(r.Endpoint.String() + "\n")
		}
		if err := os.WriteFile(*out, []byte(b.String()), 0o644); err != nil {
			return err
		}
	}
	if *asJSON {
		type row struct {
			Endpoint string  `json:"endpoint"`
			RTTms    float64 `json:"rtt_ms"`
			Loss     float64 `json:"loss"`
		}
		rows := make([]row, len(res))
		for i, r := range res {
			rows[i] = row{r.Endpoint.String(), float64(r.RTT.Microseconds()) / 1000, r.Loss}
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "#\tENDPOINT\tRTT\tLOSS")
	for i, r := range res {
		fmt.Fprintf(tw, "%d\t%s\t%v\t%.0f%%\n", i+1, r.Endpoint, r.RTT.Round(100*time.Microsecond), r.Loss*100)
	}
	tw.Flush()
	fmt.Fprintf(os.Stderr, "done in %v. Put the best ones under tunnel.endpoints in your config", time.Since(start).Round(time.Second))
	if *out != "" {
		fmt.Fprintf(os.Stderr, " (saved to %s)", *out)
	}
	fmt.Fprintln(os.Stderr, ".")
	return nil
}
