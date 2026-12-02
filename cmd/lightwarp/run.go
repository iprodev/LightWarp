package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/iprodev/LightWarp/internal/api"
	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/internal/pool"
	"github.com/iprodev/LightWarp/internal/scanner"
	"github.com/iprodev/LightWarp/internal/version"
	"github.com/iprodev/LightWarp/internal/warp"
	"github.com/iprodev/LightWarp/internal/wg"
)

func cmdRun(args []string) error {
	fs, cfgPath := flagSet("run")
	count := fs.Int("n", 0, "number of tunnels (overrides config count)")
	dataDir := fs.String("data", "", "data directory (overrides config data_dir)")
	listen := fs.String("listen", "", "proxy listen IP (overrides config listen)")
	parse(fs, args)

	path := findConfig(*cfgPath)
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	if *count > 0 {
		cfg.Count = *count
	}
	if *dataDir != "" {
		cfg.DataDir = *dataDir
	}
	if *listen != "" {
		cfg.Listen = *listen
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	log := newLogger(cfg.LogLevel)

	if path == "" {
		path = "(built-in defaults)"
	}
	log.Info("LightWarp starting", "version", version.Version, "config", path, "tunnels", cfg.Count, "data", cfg.DataDir)
	if cfg.Exposed() && cfg.Auth.Username == "" && cfg.Auth.Password == "" {
		log.Warn("proxies listen on a non-loopback address WITHOUT authentication; anyone who can reach this host can use them", "listen", cfg.Listen)
	}

	store, err := warp.OpenStore(cfg.DataDir)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	tuneMemory(ctx, cfg, log)

	endpoints, err := resolveEndpoints(ctx, cfg, store, log)
	if err != nil {
		return err
	}

	p, err := pool.New(cfg, store, endpoints, log)
	if err != nil {
		return err
	}
	if err := p.Start(ctx); err != nil {
		return err
	}
	defer p.Close()

	if cfg.API.Listen != "" {
		srv := &api.Server{Pool: p, Token: cfg.API.Token, Log: log, Auth: [2]string{cfg.Auth.Username, cfg.Auth.Password}, Pprof: cfg.API.Pprof, PublicHost: cfg.PublicHost}
		if err := srv.Start(cfg.API.Listen); err != nil {
			return fmt.Errorf("api: %w", err)
		}
		defer srv.Close()
		log.Info("management API listening", "addr", cfg.API.Listen)
	}
	if cfg.Pool.Socks != "" {
		log.Info("rotating SOCKS5 proxy", "addr", cfg.Pool.Socks, "strategy", cfg.Pool.Strategy)
	}
	if cfg.Pool.HTTP != "" {
		log.Info("rotating HTTP proxy", "addr", cfg.Pool.HTTP)
	}
	<-ctx.Done()
	log.Info("shutting down")
	return nil
}

// tuneMemory applies gc_percent, memory_limit and memory_trim. GOGC and
// GOMEMLIMIT in the environment win over the config file.
func tuneMemory(ctx context.Context, cfg *config.Config, log *slog.Logger) {
	if os.Getenv("GOGC") == "" && cfg.GCPercent > 0 {
		debug.SetGCPercent(cfg.GCPercent)
	}
	if os.Getenv("GOMEMLIMIT") == "" && cfg.MemoryLimit > 0 {
		debug.SetMemoryLimit(int64(cfg.MemoryLimit))
		log.Debug("memory limit set", "limit", config.FormatSize(int64(cfg.MemoryLimit)))
	}
	if cfg.MemoryTrim > 0 {
		go memoryJanitor(ctx, cfg.MemoryTrim)
	}
}

// memoryJanitor gives freed heap back to the OS after traffic bursts. The Go
// runtime does this on its own, but only after minutes; proxies are bursty,
// so without it RSS stays at the last peak for a long time.
func memoryJanitor(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	var ms runtime.MemStats
	var last uint64
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		runtime.ReadMemStats(&ms)
		// Pooled packet buffers survive one GC (sync.Pool victim cache), so
		// keep trimming while the heap is above its last trimmed size.
		if ms.HeapInuse > last+(512<<10) || ms.HeapIdle-ms.HeapReleased > 1<<20 {
			debug.FreeOSMemory()
			runtime.ReadMemStats(&ms)
		}
		last = ms.HeapInuse
	}
}

// resolveEndpoints turns tunnel.endpoints into addresses, or runs the
// scanner when scan_on_start is set.
func resolveEndpoints(ctx context.Context, cfg *config.Config, store *warp.Store, log *slog.Logger) ([]netip.AddrPort, error) {
	var out []netip.AddrPort
	for _, e := range cfg.Tunnel.Endpoints {
		rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		ap, err := netutil.ResolveAddrPort(rctx, e, false)
		cancel()
		if err != nil {
			return nil, fmt.Errorf("tunnel.endpoints: %s: %w", e, err)
		}
		out = append(out, ap)
	}
	if !cfg.Tunnel.ScanOnStart {
		return out, nil
	}

	accounts := store.Active()
	if len(accounts) == 0 {
		if !cfg.Warp.AutoRegister {
			log.Warn("scan_on_start needs an account; skipping scan")
			return out, nil
		}
		log.Info("registering a first account for the endpoint scan")
		a, err := warp.NewClient(nil).Register(ctx)
		if err != nil {
			log.Warn("registration for scan failed; skipping scan", "err", err)
			return out, nil
		}
		if err := store.Add(a); err != nil {
			return nil, err
		}
		accounts = []*warp.Account{a}
	}
	n := cfg.Tunnel.Noise
	opts := scanner.Options{
		Identities: identities(accounts, cfg.Tunnel.Reserved),
		Samples:    300, Timeout: time.Second,
		Noise: wg.NoiseConfig{Count: n.Count, MinSize: n.MinSize, MaxSize: n.MaxSize, Delay: n.Delay},
	}
	has4, has6 := netutil.HostFamilies()
	opts.IPv4, opts.IPv6 = has4 || !has6, has6 && !has4
	if len(out) > 0 {
		opts.Candidates = out
	}
	log.Info("scanning WARP endpoints", "candidates", max(len(opts.Candidates), opts.Samples))
	sctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	res, err := scanner.Scan(sctx, opts)
	if err != nil && !errors.Is(err, context.DeadlineExceeded) && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if len(res) == 0 {
		log.Warn("endpoint scan found nothing; using defaults")
		return out, nil
	}
	keep := min(max(cfg.Count, 8), len(res))
	out = out[:0]
	for _, r := range res[:keep] {
		out = append(out, r.Endpoint)
	}
	log.Info("endpoint scan done", "found", len(res), "using", len(out), "best", res[0].Endpoint, "rtt", res[0].RTT.Round(time.Millisecond))
	return out, nil
}

func identities(accounts []*warp.Account, useReserved bool) []scanner.Identity {
	var ids []scanner.Identity
	for _, a := range accounts {
		r, ok := a.Reserved()
		ids = append(ids, scanner.Identity{PrivateKey: a.PrivateKey, PeerKey: a.PeerKey, Reserved: r, UseReserved: ok && useReserved})
	}
	return ids
}
