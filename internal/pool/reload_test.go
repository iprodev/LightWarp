package pool

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	xproxy "golang.org/x/net/proxy"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
)

func socksClientAuth(t *testing.T, addr, user, pass string) *http.Client {
	var auth *xproxy.Auth
	if user != "" {
		auth = &xproxy.Auth{User: user, Password: pass}
	}
	d, err := xproxy.SOCKS5("tcp", addr, auth, xproxy.Direct)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Transport: &http.Transport{DialContext: d.(xproxy.ContextDialer).DialContext, DisableKeepAlives: true}, Timeout: 10 * time.Second}
}

// Reload: credentials and other live settings apply to new connections at
// once; listener settings are reported and keep their running values.
func TestReloadAppliesLiveSettings(t *testing.T) {
	p, _ := startPool(t, 2, "round_robin")
	url := "http://" + fakewarp.ServerIP + "/whoami"
	if _, err := socksClientAuth(t, p.conf().Pool.Socks, "", "").Get(url); err != nil {
		t.Fatalf("before reload: %v", err)
	}
	next := *p.conf()
	next.Auth.Username, next.Auth.Password = "alice", "s3cret"
	next.Count = 7
	next.Pool.Strategy = "least_conn"
	next.Health.Interval = 2 * time.Minute
	next.LogLevel = "debug"
	changed, restart, err := p.Reload(&next)
	if err != nil {
		t.Fatal(err)
	}
	if len(restart) != 1 || restart[0] != "count" {
		t.Fatalf("restart = %v", restart)
	}
	for _, want := range []string{"auth", "pool.strategy", "health", "log_level"} {
		if !contains(changed, want) {
			t.Fatalf("changed = %v, missing %s", changed, want)
		}
	}
	if contains(changed, "tunnel") {
		t.Fatal("tunnel settings did not change")
	}
	if c := p.conf(); c.Count != 2 || c.Pool.Strategy != "least_conn" || c.Auth.Username != "alice" {
		t.Fatalf("running config %+v", c)
	}
	if _, err := socksClientAuth(t, p.conf().Pool.Socks, "", "").Get(url); err == nil {
		t.Fatal("proxy still open after a password was set")
	}
	if _, err := socksClientAuth(t, p.conf().Pool.Socks, "alice", "s3cret").Get(url); err != nil {
		t.Fatalf("new credentials: %v", err)
	}
	if _, err := socksClientAuth(t, "127.0.0.1:"+strconv.Itoa(p.conf().SocksBasePort), "alice", "s3cret").Get(url); err != nil {
		t.Fatalf("per-tunnel port with new credentials: %v", err)
	}
}

// Fix #2 on reload: a config that would leave an exposed proxy without a
// password is refused and nothing changes.
func TestReloadRefusesOpenProxy(t *testing.T) {
	p, _ := startPool(t, 1, "round_robin", func(c *config.Config) {
		c.Pool.Socks = "0.0.0.0:" + strconv.Itoa(c.SocksBasePort+2)
		c.Auth.Username, c.Auth.Password = "u", "p"
	})
	next := *p.conf()
	next.Auth.Username, next.Auth.Password = "", ""
	if _, _, err := p.Reload(&next); err == nil {
		t.Fatal("reload to an open proxy accepted")
	}
	if p.conf().Auth.Username != "u" || p.Guard().Settings().Auth.Username != "u" {
		t.Fatal("refused reload changed the running settings")
	}
	next.AllowOpenProxy = true
	if _, _, err := p.Reload(&next); err != nil {
		t.Fatalf("allow_open_proxy: %v", err)
	}
}
