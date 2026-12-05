package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/doctor"
	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/internal/pool"
	"github.com/iprodev/LightWarp/internal/version"
	"github.com/iprodev/LightWarp/internal/warp"
)

func cmdDoctor(args []string) error {
	fs, cfgPath := flagSet("doctor")
	asJSON := fs.Bool("json", false, "print the results as JSON")
	timeout := fs.Duration("timeout", 6*time.Second, "timeout per network check")
	parse(fs, args)

	path := findConfig(*cfgPath)
	cfg, cfgErr := config.Load(path)
	if cfgErr != nil {
		cfg = config.Default()
		_ = cfg.Validate()
	}
	// Read the accounts without creating anything (the data directory may
	// belong to the service user).
	var store *warp.Store
	if _, err := os.Stat(cfg.DataDir); err == nil {
		if s, err := warp.OpenStore(cfg.DataDir); err == nil {
			store = s
		}
	}
	o := doctorOptions(cfg, path, *timeout, store)
	if cfg.API.Listen != "" {
		o.ServiceStatus = func(ctx context.Context) (*doctor.Service, error) {
			c := apiClientFor(cfg)
			c.base = c.url(c.base)
			if err := c.secure(); err != nil {
				return nil, err
			}
			c.hc.Timeout = 5 * time.Second
			var st pool.Status
			if err := c.do(http.MethodGet, "/api/status", &st); err != nil {
				if strings.Contains(err.Error(), "cannot reach") {
					return nil, fmt.Errorf("nothing answers on %s", strings.TrimPrefix(c.base, "http://"))
				}
				return nil, err
			}
			return &doctor.Service{Healthy: st.Healthy, Count: st.Count, Transport: st.Transport, Uptime: st.Uptime}, nil
		}
	}

	if !*asJSON {
		fmt.Printf("LightWarp %s doctor: checking this host and network...\n\n", version.Version)
	}
	results := doctor.Run(context.Background(), o)
	if cfgErr != nil {
		results[0] = doctor.Result{Check: "config", Level: doctor.Fail, Detail: cfgErr.Error(),
			Hint: "fix the file; the other checks used the built-in defaults"}
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(results); err != nil {
			return err
		}
	} else {
		printDoctor(results)
	}
	if doctor.Failed(results) {
		return &exitStatus{code: 1}
	}
	return nil
}

func printDoctor(rs []doctor.Result) {
	fails, warns := 0, 0
	for _, r := range rs {
		fmt.Printf("[%-4s] %-14s %s\n", r.Level, r.Check, r.Detail)
		if r.Hint != "" {
			fmt.Printf("       %-14s -> %s\n", "", r.Hint)
		}
		switch r.Level {
		case doctor.Fail:
			fails++
		case doctor.Warn:
			warns++
		}
	}
	fmt.Println()
	switch {
	case fails > 0:
		fmt.Printf("%d problem(s), %d warning(s).\n", fails, warns)
	case warns > 0:
		fmt.Printf("No problems, %d warning(s).\n", warns)
	default:
		fmt.Println("All checks passed.")
	}
}

// doctorOptions sets up the checks for cfg; ServiceStatus is left to the
// caller. store may be nil.
func doctorOptions(cfg *config.Config, path string, timeout time.Duration, store *warp.Store) doctor.Options {
	o := doctor.Options{
		Config: cfg, ConfigPath: path, Timeout: timeout,
		LookupSystem: func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		},
		LookupBootstrap: netutil.LookupBootstrap,
		MasqueSNI:       cfg.Tunnel.Masque.SNI,
		API:             warp.NewClient(nil),
		APIHost:         "api.cloudflareclient.com",
	}
	if store != nil {
		o.Store = store
	}
	o.WGEndpoints = cfg.Tunnel.Endpoints
	if len(o.WGEndpoints) == 0 {
		if store != nil {
			for _, a := range store.Active() {
				if a.Endpoint != "" {
					o.WGEndpoints = append(o.WGEndpoints, a.Endpoint)
					break
				}
			}
		}
		has4, has6 := netutil.HostFamilies()
		if has4 || !has6 {
			o.WGEndpoints = append(o.WGEndpoints, pool.FallbackEndpoints[:3]...)
		}
		if has6 {
			o.WGEndpoints = append(o.WGEndpoints, pool.FallbackEndpointsV6[:2]...)
		}
	}
	o.MasqueEndpoints = cfg.Tunnel.Masque.Endpoints
	if len(o.MasqueEndpoints) == 0 {
		for _, port := range []int{443, 8443, 4443} {
			o.MasqueEndpoints = append(o.MasqueEndpoints, net.JoinHostPort(pool.MasqueHosts[0], strconv.Itoa(port)))
		}
	}
	return o
}
