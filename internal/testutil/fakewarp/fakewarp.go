// Package fakewarp runs a local stand-in for the Cloudflare WARP edge: one
// wireguard-go responder with many peers and an HTTP server inside the
// tunnel that answers /cdn-cgi/trace. It is used by tests and by the memory
// benchmark (tools/fakewarp); it is not part of the lightwarp binary.
package fakewarp

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/iprodev/LightWarp/third_party/wireguard-go/device"

	"github.com/iprodev/LightWarp/internal/warp"
	"github.com/iprodev/LightWarp/internal/wg"
)

// ServerIP is the address of the fake edge inside every tunnel.
const ServerIP = "10.99.0.1"

// Server is a running fake edge.
type Server struct {
	Port     uint16
	Key      warp.Key
	Accounts []*warp.Account
	dev      *device.Device
	vnet     *wg.VNet
	http     *http.Server
}

// Start creates n client accounts and a responder that accepts all of them.
func Start(n int) (*Server, error) {
	sk, err := warp.NewPrivateKey()
	if err != nil {
		return nil, err
	}
	s := &Server{Key: sk}
	vnet, err := wg.NewVNet([]netip.Addr{netip.MustParseAddr(ServerIP)}, wg.StackOptions{MTU: 1280})
	if err != nil {
		return nil, err
	}
	bind := wg.NewLightBind([3]byte{}, false, wg.NoiseConfig{})
	dev := device.NewDevice(vnet, bind, &device.Logger{Verbosef: device.DiscardLogf, Errorf: device.DiscardLogf})
	var cfg strings.Builder
	fmt.Fprintf(&cfg, "private_key=%s\nlisten_port=0\n", sk.Hex())
	for i := 0; i < n; i++ {
		ck, err := warp.NewPrivateKey()
		if err != nil {
			return nil, err
		}
		cid := make([]byte, 3)
		_, _ = rand.Read(cid)
		ip := fmt.Sprintf("10.99.%d.%d", 1+i/250, 2+i%250)
		a := &warp.Account{
			ID: fmt.Sprintf("fake-%04d", i+1), PrivateKey: ck, PeerKey: sk.Public(),
			ClientID: base64.StdEncoding.EncodeToString(cid), AddressV4: ip,
			Source: "imported", AccountType: "free", CreatedAt: time.Now().UTC(),
		}
		s.Accounts = append(s.Accounts, a)
		fmt.Fprintf(&cfg, "public_key=%s\nallowed_ip=%s/32\n", ck.Public().Hex(), ip)
	}
	if err := dev.IpcSet(cfg.String()); err != nil {
		return nil, err
	}
	if err := dev.Up(); err != nil {
		return nil, err
	}
	// Discover the port wireguard-go bound.
	raw, _ := dev.IpcGet()
	for _, line := range strings.Split(raw, "\n") {
		if strings.HasPrefix(line, "listen_port=") {
			fmt.Sscanf(line, "listen_port=%d", &s.Port)
		}
	}
	ln, err := vnet.ListenTCP(80, false)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/cdn-cgi/trace", func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		fmt.Fprintf(w, "fl=1\nh=fake\nip=%s\nts=%d\nvisit_scheme=http\ncolo=TST\nloc=SE\nwarp=on\n", host, time.Now().Unix())
	})
	mux.HandleFunc("/whoami", func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		io.WriteString(w, host)
	})
	mux.HandleFunc("/blob", func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 32<<10)
		for i := 0; i < 64; i++ { // 2 MiB
			if _, err := w.Write(buf); err != nil {
				return
			}
		}
	})
	s.http = &http.Server{Handler: mux}
	go s.http.Serve(ln)
	s.dev, s.vnet = dev, vnet
	return s, nil
}

// Endpoint is the UDP address clients connect to.
func (s *Server) Endpoint() string { return fmt.Sprintf("127.0.0.1:%d", s.Port) }

// TraceURL is a health-check URL served inside the tunnel.
func (s *Server) TraceURL() string { return "http://" + ServerIP + "/cdn-cgi/trace" }

// Close stops the server.
func (s *Server) Close() {
	s.http.Close()
	s.dev.Close()
}
