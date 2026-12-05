package main

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/iprodev/LightWarp/internal/api"
	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/netutil"
)

// cmdLink prints the lightwarp:// link that adds this server to the app.
func cmdLink(args []string) error {
	fs, cfgPath := flagSet("link")
	host := fs.String("host", "", "address the app should connect to (default: public_host, then this host's outbound IP)")
	parse(fs, args)
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	link, local, err := appLink(cfg, *host)
	if err != nil {
		return err
	}
	fmt.Println(link)
	fmt.Fprintln(os.Stderr)
	switch {
	case local:
		fmt.Fprintln(os.Stderr, "The API only listens on this host, so the link works for an app on this device only.")
		fmt.Fprintln(os.Stderr, "To manage this server from your phone, run:")
		fmt.Fprintln(os.Stderr, "  sudo lightwarp config set api.listen=0.0.0.0:9090 api.tls=true api.token=$(head -c 16 /dev/urandom | od -An -tx1 | tr -d ' \\n')")
		fmt.Fprintln(os.Stderr, "  sudo systemctl restart lightwarp && sudo lightwarp link")
	case !cfg.API.TLS:
		fmt.Fprintln(os.Stderr, "warning: the API uses plain HTTP, so the token crosses the network readable;")
		fmt.Fprintln(os.Stderr, "  set api.tls=true (lightwarp config set api.tls=true) and restart LightWarp.")
	default:
		_, port, _ := net.SplitHostPort(cfg.API.Listen)
		fmt.Fprintf(os.Stderr, "In the LightWarp app: Servers > Add > paste this link. TCP port %s must be open in the firewall.\n", port)
		fmt.Fprintln(os.Stderr, "Keep the link private: it gives full control over this server.")
	}
	return nil
}

// appLink builds lightwarp://HOST:PORT?token=..&tls=1&fp=..&name=.. for cfg.
// local reports that the API only listens on loopback.
func appLink(cfg *config.Config, host string) (link string, local bool, err error) {
	if cfg.API.Listen == "" {
		return "", false, errors.New("api.listen is empty; the app needs the API")
	}
	h, port, err := net.SplitHostPort(cfg.API.Listen)
	if err != nil {
		return "", false, fmt.Errorf("api.listen: %w", err)
	}
	ip := net.ParseIP(h)
	local = h == "localhost" || ip != nil && ip.IsLoopback()
	if host == "" {
		switch {
		case local:
			host = h
		case cfg.PublicHost != "":
			host = cfg.PublicHost
		case h != "" && (ip == nil || !ip.IsUnspecified()):
			host = h
		default:
			out, err := netutil.OutboundIP()
			if err != nil {
				return "", local, fmt.Errorf("cannot find this host's address (use --host): %w", err)
			}
			host = out.String()
		}
	}
	q := url.Values{}
	if cfg.API.Token != "" {
		q.Set("token", cfg.API.Token)
	}
	if cfg.API.TLS {
		fp, err := api.CertFingerprint(cfg.DataDir)
		if err != nil {
			if fp, err = liveFingerprint(cfg.API.Listen); err != nil {
				return "", local, fmt.Errorf("cannot read the API certificate (is LightWarp running? use sudo): %w", err)
			}
		}
		q.Set("tls", "1")
		q.Set("fp", fp)
	}
	if name, err := os.Hostname(); err == nil && name != "" {
		q.Set("name", name)
	}
	return "lightwarp://" + net.JoinHostPort(host, port) + "?" + q.Encode(), local, nil
}

// liveFingerprint asks the running API for its certificate.
func liveFingerprint(listen string) (string, error) {
	addr := strings.TrimPrefix(apiURL(listen), "http://")
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", addr,
		&tls.Config{InsecureSkipVerify: true}) // only reads the certificate
	if err != nil {
		return "", err
	}
	defer conn.Close()
	certs := conn.ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return "", errors.New("no certificate")
	}
	return api.Fingerprint(certs[0].Raw), nil
}
