package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/pool"
)

type apiClient struct {
	base  string
	token string
	hc    *http.Client
}

func newAPIClient(args []string, name string, extra ...func(*flag.FlagSet)) (*apiClient, []string, error) {
	fs, cfgPath := flagSet(name)
	addr := fs.String("api", "", "API address (default: api.listen from the config)")
	token := fs.String("token", "", "API token (default: api.token from the config)")
	for _, f := range extra {
		f(fs)
	}
	pos := parse(fs, args)
	cfg, err := loadConfig(*cfgPath)
	if errors.Is(err, os.ErrPermission) {
		// /etc/lightwarp/config.yaml is readable by root and the service
		// only; fall back to the default API address.
		fmt.Fprintln(os.Stderr, "note: config not readable, using the default API address (use sudo if a token is set)")
		cfg, err = config.Load("")
	}
	if err != nil {
		return nil, nil, err
	}
	a := &apiClient{base: cfg.API.Listen, token: cfg.API.Token, hc: &http.Client{Timeout: 2 * time.Minute}}
	if *addr != "" {
		a.base = *addr
	}
	if *token != "" {
		a.token = *token
	}
	if a.base == "" {
		return nil, nil, errors.New("api.listen is empty; enable the API to use this command")
	}
	if !strings.Contains(a.base, "://") {
		a.base = "http://" + a.base
	}
	return a, pos, nil
}

func (a *apiClient) do(method, path string, out any) error {
	req, err := http.NewRequest(method, a.base+path, nil)
	if err != nil {
		return err
	}
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	resp, err := a.hc.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach LightWarp at %s (is it running?): %w", a.base, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		var e struct{ Error string }
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return errors.New(e.Error)
		}
		return fmt.Errorf("API: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if w, ok := out.(io.Writer); ok {
		_, err = w.Write(body)
		return err
	}
	if out != nil {
		return json.Unmarshal(body, out)
	}
	return nil
}

func humanBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func printStatus(st pool.Status) {
	fmt.Printf("LightWarp %s  up %s  tunnels %d/%d healthy  RAM %s (heap %s)  goroutines %d\n",
		st.Version, st.Uptime, st.Healthy, st.Count, humanBytes(st.RSSBytes), humanBytes(st.HeapBytes), st.Goroutines)
	if st.PoolSocks != "" || st.PoolHTTP != "" {
		fmt.Printf("rotating pool: socks5=%s http=%s strategy=%s failovers=%d\n", dash(st.PoolSocks), dash(st.PoolHTTP), st.Strategy, st.Failovers)
	}
	fmt.Printf("clients: %d open, %d refused by proxy.max_conns\n", st.Clients, st.Rejected)
	fmt.Println()
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "#\tSOCKS5\tSTATE\tHEALTH\tEXIT IP\tCOLO\tLATENCY\tENDPOINT\tCONNS\tRX/TX\tACCOUNT")
	for _, s := range st.Slots {
		health := "unknown"
		switch {
		case s.Healthy:
			health = "ok"
		case s.Checked:
			health = fmt.Sprintf("fail(%d)", s.Fails)
		}
		lat := "-"
		if s.LatencyMs > 0 {
			lat = fmt.Sprintf("%dms", s.LatencyMs)
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d/%d\t%s/%s\t%s\n",
			s.Index, dash(s.Socks), s.State, health, dash(s.ExitIP), dash(s.Colo), lat, dash(s.Endpoint),
			s.ActiveConns, s.TotalConns, humanBytes(s.RxBytes), humanBytes(s.TxBytes), dash(s.Account))
	}
	tw.Flush()
	for _, s := range st.Slots {
		if s.Error != "" && !s.Healthy {
			fmt.Printf("  #%d: %s\n", s.Index, s.Error)
		}
	}
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func cmdStatus(args []string) error {
	c, _, err := newAPIClient(args, "status")
	if err != nil {
		return err
	}
	var st pool.Status
	if err := c.do(http.MethodGet, "/api/status", &st); err != nil {
		return err
	}
	printStatus(st)
	return nil
}

func cmdTest(args []string) error {
	c, _, err := newAPIClient(args, "test")
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "checking every tunnel...")
	var st pool.Status
	if err := c.do(http.MethodPost, "/api/check", &st); err != nil {
		return err
	}
	printStatus(st)
	return nil
}

func cmdExport(args []string) error {
	var host string
	var healthy bool
	c, pos, err := newAPIClient(args, "export", func(fs *flag.FlagSet) {
		fs.StringVar(&host, "host", "", "host/IP to put into URLs of proxies listening on 0.0.0.0")
		fs.BoolVar(&healthy, "healthy", false, "only list healthy tunnels")
	})
	if err != nil {
		return err
	}
	format := "list"
	if len(pos) > 0 {
		format = pos[0]
	}
	if format != "list" && format != "json" {
		return errors.New("usage: lightwarp export [list|json] [--host IP] [--healthy]")
	}
	q := url.Values{"format": {format}}
	if host != "" {
		q.Set("host", host)
	}
	if healthy {
		q.Set("healthy", "1")
	}
	return c.do(http.MethodGet, "/api/export?"+q.Encode(), os.Stdout)
}

func cmdSlotAction(action string, args []string) error {
	c, pos, err := newAPIClient(args, action)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: lightwarp %s N", action)
	}
	var ss pool.SlotStatus
	if err := c.do(http.MethodPost, "/api/slots/"+pos[0]+"/"+action, &ss); err != nil {
		return err
	}
	fmt.Printf("tunnel %d: state=%s endpoint=%s account=%s\n", ss.Index, ss.State, dash(ss.Endpoint), dash(ss.Account))
	return nil
}
