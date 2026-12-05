package scanner

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"math/big"
	"net/netip"
	"sort"
	"sync"
	"time"

	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/internal/wg"
)

// Prefixes4 are the IPv4 ranges WARP endpoints live in.
var Prefixes4 = []string{
	"162.159.192.0/24", "162.159.193.0/24", "162.159.195.0/24",
	"188.114.96.0/24", "188.114.97.0/24", "188.114.98.0/24", "188.114.99.0/24",
}

// Prefixes6 are the IPv6 ranges WARP endpoints live in.
var Prefixes6 = []string{"2606:4700:d0::/48", "2606:4700:d1::/48"}

// Ports the WARP edge listens on.
var Ports = []uint16{
	500, 854, 859, 864, 878, 880, 890, 891, 894, 903, 908, 928, 934, 939, 942,
	943, 945, 946, 955, 968, 987, 988, 1002, 1010, 1014, 1018, 1070, 1074, 1180,
	1387, 1701, 1843, 2371, 2408, 2506, 3138, 3476, 3581, 3854, 4177, 4198, 4233,
	4500, 5279, 5956, 7103, 7152, 7156, 7281, 7559, 8319, 8742, 8854, 8886,
}

// Identity is a registered key pair the WARP edge will answer.
type Identity struct {
	PrivateKey  [32]byte
	PeerKey     [32]byte
	Reserved    [3]byte
	UseReserved bool
}

// Options controls a scan.
type Options struct {
	Identities  []Identity // probes rotate over these (spreads per-key rate limits)
	Candidates  []netip.AddrPort
	Samples     int           // random candidates when Candidates is empty
	IPv4        bool          // include IPv4 ranges (default when both false)
	IPv6        bool          // include IPv6 ranges
	Ports       []uint16      // defaults to Ports
	Rate        int           // probes per second
	Concurrency int           // probes in flight
	Timeout     time.Duration // per probe
	Tries       int           // probes per endpoint; RTT is the best one
	Noise       wg.NoiseConfig
	Progress    func(done, total, ok int)
}

// Result is one endpoint that answered.
type Result struct {
	Endpoint netip.AddrPort `json:"endpoint"`
	RTT      time.Duration  `json:"rtt"`
	Loss     float64        `json:"loss"` // fraction of tries without an answer
}

func randIndex(n int) int {
	v, _ := rand.Int(rand.Reader, big.NewInt(int64(n)))
	return int(v.Int64())
}

// randomAddr picks a random host inside prefix.
func randomAddr(p netip.Prefix) netip.Addr {
	b := p.Addr().AsSlice()
	bits := p.Bits()
	rnd := make([]byte, len(b))
	_, _ = rand.Read(rnd)
	for i := range b {
		keep := bits - i*8
		switch {
		case keep >= 8:
		case keep <= 0:
			b[i] = rnd[i]
		default:
			mask := byte(0xff << (8 - keep))
			b[i] = b[i]&mask | rnd[i]&^mask
		}
	}
	a, _ := netip.AddrFromSlice(b)
	if a.Is4() {
		// Avoid .0 and .255 in the /24s.
		v := a.As4()
		if v[3] == 0 || v[3] == 255 {
			v[3] = byte(1 + randIndex(254))
		}
		a = netip.AddrFrom4(v)
	}
	return a
}

// Candidates builds n random unique endpoints from the WARP ranges.
func Candidates(n int, v4, v6 bool, ports []uint16) []netip.AddrPort {
	if !v4 && !v6 {
		v4 = true
	}
	if len(ports) == 0 {
		ports = Ports
	}
	var prefixes []netip.Prefix
	if v4 {
		for _, s := range Prefixes4 {
			prefixes = append(prefixes, netip.MustParsePrefix(s))
		}
	}
	if v6 {
		for _, s := range Prefixes6 {
			prefixes = append(prefixes, netip.MustParsePrefix(s))
		}
	}
	seen := map[netip.AddrPort]bool{}
	out := make([]netip.AddrPort, 0, n)
	for attempts := 0; len(out) < n && attempts < n*20; attempts++ {
		ap := netip.AddrPortFrom(randomAddr(prefixes[randIndex(len(prefixes))]), ports[randIndex(len(ports))])
		if !seen[ap] {
			seen[ap] = true
			out = append(out, ap)
		}
	}
	return out
}

// Probe sends one handshake initiation to ep and waits for the response.
func Probe(ctx context.Context, id Identity, ep netip.AddrPort, timeout time.Duration, noise wg.NoiseConfig) (time.Duration, error) {
	network := "udp4"
	if ep.Addr().Is6() {
		network = "udp6"
	}
	c, err := netutil.ListenUDP(network, nil)
	if err != nil {
		return 0, err
	}
	defer c.Close()
	var sb [4]byte
	_, _ = rand.Read(sb[:])
	sender := binary.LittleEndian.Uint32(sb[:])
	msg, err := BuildInitiation(id.PrivateKey, id.PeerKey, sender)
	if err != nil {
		return 0, err
	}
	if id.UseReserved {
		msg[1], msg[2], msg[3] = id.Reserved[0], id.Reserved[1], id.Reserved[2]
	}
	deadline := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = c.SetReadDeadline(deadline)
	if noise.Count > 0 {
		wg.SendNoise(c, ep, noise)
	}
	start := time.Now()
	if _, err := c.WriteToUDPAddrPort(msg, ep); err != nil {
		return 0, err
	}
	buf := make([]byte, 256)
	for {
		n, from, err := c.ReadFromUDPAddrPort(buf)
		if err != nil {
			return 0, err
		}
		if from.Addr().Unmap() != ep.Addr().Unmap() {
			continue
		}
		if n >= 4 {
			buf[1], buf[2], buf[3] = 0, 0, 0
		}
		if IsResponse(buf[:n], sender) {
			return time.Since(start), nil
		}
	}
}

// Scan probes the candidates and returns the endpoints that answered,
// fastest first.
func Scan(ctx context.Context, o Options) ([]Result, error) {
	if len(o.Identities) == 0 {
		return nil, errors.New("scanner needs at least one registered WARP account")
	}
	if o.Rate <= 0 {
		o.Rate = 40
	}
	if o.Concurrency <= 0 {
		o.Concurrency = 64
	}
	if o.Timeout <= 0 {
		o.Timeout = time.Second
	}
	if o.Tries <= 0 {
		o.Tries = 1
	}
	cands := o.Candidates
	if len(cands) == 0 {
		if o.Samples <= 0 {
			o.Samples = 300
		}
		cands = Candidates(o.Samples, o.IPv4, o.IPv6, o.Ports)
	}

	var (
		mu      sync.Mutex
		results []Result
		done    int
		wg      sync.WaitGroup
		probeN  int
	)
	sem := make(chan struct{}, o.Concurrency)
	tick := time.NewTicker(time.Second / time.Duration(o.Rate))
	defer tick.Stop()

loop:
	for _, ep := range cands {
		var best time.Duration
		var ok int
		var epWG sync.WaitGroup
		var epMu sync.Mutex
		for t := 0; t < o.Tries; t++ {
			select {
			case <-ctx.Done():
				break loop
			case <-tick.C:
			}
			sem <- struct{}{}
			id := o.Identities[probeN%len(o.Identities)]
			probeN++
			epWG.Add(1)
			go func(ep netip.AddrPort, id Identity) {
				defer epWG.Done()
				defer func() { <-sem }()
				rtt, err := Probe(ctx, id, ep, o.Timeout, o.Noise)
				if err == nil {
					epMu.Lock()
					ok++
					if best == 0 || rtt < best {
						best = rtt
					}
					epMu.Unlock()
				}
			}(ep, id)
		}
		wg.Add(1)
		go func(ep netip.AddrPort) {
			defer wg.Done()
			epWG.Wait()
			mu.Lock()
			done++
			if ok > 0 {
				results = append(results, Result{Endpoint: ep, RTT: best, Loss: 1 - float64(ok)/float64(o.Tries)})
			}
			d, total, good := done, len(cands), len(results)
			mu.Unlock()
			if o.Progress != nil {
				o.Progress(d, total, good)
			}
		}(ep)
	}
	wg.Wait()
	sort.Slice(results, func(i, j int) bool {
		if results[i].Loss != results[j].Loss {
			return results[i].Loss < results[j].Loss
		}
		return results[i].RTT < results[j].RTT
	})
	return results, ctx.Err()
}
