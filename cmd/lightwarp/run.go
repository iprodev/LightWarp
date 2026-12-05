package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/iprodev/LightWarp/internal/api"
	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/logbuf"
	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/internal/pool"
	"github.com/iprodev/LightWarp/internal/proxy"
	"github.com/iprodev/LightWarp/internal/scanner"
	"github.com/iprodev/LightWarp/internal/sysvpn"
	"github.com/iprodev/LightWarp/internal/tun"
	"github.com/iprodev/LightWarp/internal/version"
	"github.com/iprodev/LightWarp/internal/warp"
	"github.com/iprodev/LightWarp/internal/wg"
)

func cmdRun(args []string) (err error) {
	fs, cfgPath := flagSet("run")
	count := fs.Int("n", 0, "number of tunnels (overrides config count)")
	dataDir := fs.String("data", "", "data directory (overrides config data_dir)")
	listen := fs.String("listen", "", "proxy listen IP (overrides config listen)")
	vpnSocket := fs.String("vpn-socket", "", "unix socket on which the app hands over its VPN (TUN) device")
	tunMode := fs.Bool("tun", false, "route this computer's traffic through the pool (TUN device; needs root/administrator)")
	parentPID := fs.Int("parent-pid", 0, "stop when the process with this ID exits (the app that started LightWarp)")
	logFile := fs.String("log-file", "", "also write the log to this file")
	parse(fs, args)

	path := findConfig(*cfgPath)
	// load reads the file and applies the command-line overrides; a reload
	// (SIGHUP) uses it again, so the overrides stay in force.
	overrides := func(cfg *config.Config) (*config.Config, error) {
		if *count > 0 {
			cfg.Count = *count
		}
		if *dataDir != "" {
			cfg.DataDir = *dataDir
		}
		if *listen != "" {
			cfg.Listen = *listen
		}
		return cfg, cfg.Validate()
	}
	load := func() (*config.Config, error) {
		cfg, err := config.Load(path)
		if err != nil {
			return nil, err
		}
		return overrides(cfg)
	}
	cfg, err := load()
	if err != nil {
		return err
	}
	if err := cfg.CheckExposure(); err != nil {
		return err
	}
	level := new(slog.LevelVar)
	level.Set(parseLevel(cfg.LogLevel))
	logs := logbuf.New(1000) // recent lines for the app (GET /api/logs)
	var logOut io.Writer = os.Stderr
	if *logFile != "" {
		f, err := os.OpenFile(*logFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return fmt.Errorf("--log-file: %w", err)
		}
		defer f.Close()
		if st, err := os.Stat(filepath.Dir(*logFile)); err == nil {
			chownLike(*logFile, st) // readable and replaceable by the app's user
		}
		logOut = io.MultiWriter(os.Stderr, f)
	}
	log := slog.New(logs.Handler(slog.NewTextHandler(logOut, &slog.HandlerOptions{Level: level})))
	slog.SetDefault(log)

	shownPath := path
	if shownPath == "" {
		shownPath = "(built-in defaults)"
	}
	// The app reads the last line of --log-file to tell why an engine it
	// cannot watch directly (one with administrator rights) stopped.
	defer func() {
		if err != nil {
			log.Error("LightWarp stopped", "err", err)
		} else {
			log.Info("LightWarp stopped")
		}
	}()
	log.Info("LightWarp starting", "version", version.Version, "config", shownPath, "tunnels", cfg.Count,
		"transport", cfg.Tunnel.Transport, "data", cfg.DataDir)
	if open := cfg.OpenListeners(); len(open) > 0 {
		log.Warn("allow_open_proxy is set: these listeners accept anyone who can reach this host", "listeners", strings.Join(open, "; "))
	}

	store, err := warp.OpenStore(cfg.DataDir)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, shutdown := context.WithCancel(ctx)
	defer shutdown()
	if *parentPID > 0 {
		go watchParent(ctx, *parentPID, log, shutdown)
	}
	if *tunMode {
		// Before any tunnel opens its socket: those must keep using the
		// real network once the VPN takes the default route.
		if _, err := sysvpn.Pin(log, "lightwarp0", "LightWarp"); err != nil {
			return err
		}
	}
	mem := &memoryTuner{ctx: ctx, log: log}
	mem.apply(cfg)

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

	if *tunMode {
		vpn, err := sysvpn.Up(sysvpn.Options{StateDir: cfg.DataDir, Log: log})
		if err != nil {
			return err
		}
		defer vpn.Close()
		st, err := tun.Start(vpn.Device, tun.Options{Pick: p.Picker(), Idle: p.IdleTimeout, Log: log})
		if err != nil {
			return err
		}
		p.SetVPN(st)
		defer st.Close()
		beforeRestart = func() { _ = st.Close(); _ = vpn.Close() }
		go func() {
			select {
			case <-st.Done():
				if err := st.Err(); err != nil {
					log.Error("VPN device failed; stopping", "err", err)
					shutdown()
				}
			case <-ctx.Done():
			}
		}()
		log.Info("VPN on: this computer's traffic goes through the pool", "device", vpn.Name)
	}

	var srv *api.Server
	var apiBans *proxy.Guard
	var reloadMu sync.Mutex
	reload := func() (api.ReloadResult, error) {
		reloadMu.Lock()
		defer reloadMu.Unlock()
		next, err := load()
		if err != nil {
			return api.ReloadResult{}, err
		}
		old := p.Config()
		changed, restart, err := p.Reload(next)
		if err != nil {
			return api.ReloadResult{}, err
		}
		cur := p.Config()
		level.Set(parseLevel(cur.LogLevel))
		mem.apply(cur)
		if srv != nil {
			srv.Update(cur.API.Token, cur.PublicHost, [2]string{cur.Auth.Username, cur.Auth.Password})
			apiBans.Update(apiBanSettings(cur))
		}
		if !slices.Equal(old.Tunnel.Endpoints, cur.Tunnel.Endpoints) {
			if eps, err := resolveConfigured(ctx, cur); err != nil {
				log.Warn("tunnel.endpoints not applied", "err", err)
			} else {
				p.SetEndpoints(eps)
			}
		}
		if len(changed) == 0 && len(restart) == 0 {
			log.Info("configuration reloaded; nothing changed")
		} else {
			log.Info("configuration reloaded", "changed", strings.Join(changed, ","))
		}
		if len(restart) > 0 {
			log.Warn("some settings only take effect after a restart", "keys", strings.Join(restart, ","))
		}
		return api.ReloadResult{Changed: changed, Restart: restart}, nil
	}

	if cfg.API.Listen != "" {
		apiBans = proxy.NewGuard(apiBanSettings(cfg))
		srv = &api.Server{Pool: p, Token: cfg.API.Token, Log: log, Auth: [2]string{cfg.Auth.Username, cfg.Auth.Password},
			Pprof: cfg.API.Pprof, PublicHost: cfg.PublicHost, Bans: apiBans, Reload: reload, Shutdown: shutdown}
		srv.Manage = &manager{
			pool: p, store: store, path: path, reload: reload, logs: logs, started: time.Now(), restart: restartSelf(),
			load: func(data []byte) (*config.Config, error) {
				c, err := config.Parse(data)
				if err != nil {
					return nil, err
				}
				return overrides(c)
			},
		}
		scheme := "http"
		if cfg.API.TLS {
			cert, err := api.LoadOrCreateCert(cfg.DataDir)
			if err != nil {
				return err
			}
			srv.TLS, scheme = &cert, "https"
			log.Info("management API uses TLS", "fingerprint", api.Fingerprint(cert.Certificate[0]))
		}
		if err := srv.Start(cfg.API.Listen); err != nil {
			return fmt.Errorf("api: %w", err)
		}
		defer srv.Close()
		log.Info("management API listening", "addr", cfg.API.Listen, "scheme", scheme)
	}
	if *vpnSocket != "" {
		if err := serveVPN(ctx, *vpnSocket, p, log); err != nil {
			return err
		}
	}
	if cfg.Pool.Socks != "" {
		log.Info("rotating SOCKS5 proxy", "addr", cfg.Pool.Socks, "strategy", cfg.Pool.Strategy)
	}
	if cfg.Pool.HTTP != "" {
		log.Info("rotating HTTP proxy", "addr", cfg.Pool.HTTP)
	}

	hup := make(chan os.Signal, 1)
	notifyReload(hup)
	for {
		select {
		case <-hup:
			if path == "" {
				log.Warn("SIGHUP ignored: running on built-in defaults, there is no config file to reload")
				continue
			}
			log.Info("SIGHUP: reloading configuration", "config", path)
			if _, err := reload(); err != nil {
				log.Error("reload failed; the running configuration stays in force", "err", err)
			}
		case <-ctx.Done():
			log.Info("shutting down")
			return nil
		}
	}
}

func apiBanSettings(c *config.Config) proxy.Settings {
	return proxy.Settings{AuthFailures: c.Auth.MaxFailures, BanTime: c.Auth.BanTime}
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(level) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	}
	return slog.LevelInfo
}

// memoryTuner applies gc_percent, memory_limit and memory_trim, again on
// every reload. GOGC and GOMEMLIMIT in the environment win over the file.
type memoryTuner struct {
	ctx      context.Context
	log      *slog.Logger
	trim     time.Duration
	stopTrim context.CancelFunc
	limited  bool
}

func (m *memoryTuner) apply(cfg *config.Config) {
	if os.Getenv("GOGC") == "" && cfg.GCPercent > 0 {
		debug.SetGCPercent(cfg.GCPercent)
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		if cfg.MemoryLimit > 0 {
			debug.SetMemoryLimit(int64(cfg.MemoryLimit))
			m.limited = true
			m.log.Debug("memory limit set", "limit", config.FormatSize(int64(cfg.MemoryLimit)))
		} else if m.limited {
			debug.SetMemoryLimit(math.MaxInt64)
			m.limited = false
		}
	}
	if cfg.MemoryTrim != m.trim {
		if m.stopTrim != nil {
			m.stopTrim()
			m.stopTrim = nil
		}
		m.trim = cfg.MemoryTrim
		if m.trim > 0 {
			ctx, cancel := context.WithCancel(m.ctx)
			m.stopTrim = cancel
			go memoryJanitor(ctx, m.trim)
		}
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

// resolveConfigured resolves tunnel.endpoints.
func resolveConfigured(ctx context.Context, cfg *config.Config) ([]netip.AddrPort, error) {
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
	return out, nil
}

// resolveEndpoints turns tunnel.endpoints into addresses, or runs the
// scanner when scan_on_start is set.
func resolveEndpoints(ctx context.Context, cfg *config.Config, store *warp.Store, log *slog.Logger) ([]netip.AddrPort, error) {
	out, err := resolveConfigured(ctx, cfg)
	if err != nil || !cfg.Tunnel.ScanOnStart {
		return out, err
	}
	if cfg.Tunnel.Transport == config.TransportMASQUE {
		log.Info("scan_on_start skipped: the scanner finds WireGuard endpoints and the transport is masque")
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
