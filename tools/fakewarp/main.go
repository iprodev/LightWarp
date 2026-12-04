// Command fakewarp starts a local fake WARP edge with N accounts and writes a
// matching LightWarp data dir + config, so the real binary can be exercised
// and measured without Cloudflare:
//
//	go run ./tools/fakewarp -n 20 -dir /tmp/lw-bench [-masque]
//	lightwarp run -c /tmp/lw-bench/config.yaml
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
	"github.com/iprodev/LightWarp/internal/warp"
)

func main() {
	n := flag.Int("n", 12, "number of accounts/tunnels")
	dir := flag.String("dir", "./fakewarp-bench", "output directory")
	base := flag.Int("port", 40001, "socks_base_port for the generated config")
	useMasque := flag.Bool("masque", false, "fake the MASQUE (HTTP/3) edge instead of WireGuard")
	flag.Parse()

	var (
		accounts []*warp.Account
		endpoint string
		trace    string
		tunnel   string
	)
	if *useMasque {
		mq, err := fakewarp.StartMasque(*n)
		if err != nil {
			log.Fatal(err)
		}
		defer mq.Close()
		accounts, endpoint, trace = mq.Accounts, mq.Endpoint(), mq.TraceURL()
		tunnel = fmt.Sprintf("  transport: masque\n  masque:\n    endpoints: [%q]\n", endpoint)
	} else {
		srv, err := fakewarp.Start(*n)
		if err != nil {
			log.Fatal(err)
		}
		defer srv.Close()
		accounts, endpoint, trace = srv.Accounts, srv.Endpoint(), srv.TraceURL()
		tunnel = fmt.Sprintf("  endpoints: [%q]\n", endpoint)
	}
	data := filepath.Join(*dir, "data")
	_ = os.RemoveAll(data)
	store, err := warp.OpenStore(data)
	if err != nil {
		log.Fatal(err)
	}
	if err := store.Add(accounts...); err != nil {
		log.Fatal(err)
	}
	cfg := fmt.Sprintf(`data_dir: %s
count: %d
socks_base_port: %d
pool:
  socks: 127.0.0.1:%d
  http: 127.0.0.1:%d
warp:
  auto_register: false
tunnel:
%shealth:
  url: %s
  interval: 30s
`, data, *n, *base, *base-1, *base+*n+100, tunnel, trace)
	path := filepath.Join(*dir, "config.yaml")
	if err := os.WriteFile(path, []byte(cfg), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("fake WARP edge on %s with %d accounts\nconfig: %s\nhttp://%s/whoami and /blob (2 MiB) are served inside the tunnels\n",
		endpoint, *n, path, fakewarp.ServerIP)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	<-sig
}
