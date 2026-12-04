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
	"strconv"
	"strings"
	"sync"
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

	exitMu  sync.RWMutex
	exitIPs map[string]string // tunnel IP -> exit IP reported by /cdn-cgi/trace
	nextIP  int               // addresses handed out by AddPeer
}

// SetExitIP makes /cdn-cgi/trace report exitIP for the client whose tunnel
// address is tunnelIP (default: the tunnel address itself).
func (s *Server) SetExitIP(tunnelIP, exitIP string) {
	s.exitMu.Lock()
	defer s.exitMu.Unlock()
	if s.exitIPs == nil {
		s.exitIPs = map[string]string{}
	}
	s.exitIPs[tunnelIP] = exitIP
}

func (s *Server) exitIPFor(tunnelIP string) string {
	s.exitMu.RLock()
	defer s.exitMu.RUnlock()
	if ip, ok := s.exitIPs[tunnelIP]; ok {
		return ip
	}
	return tunnelIP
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
	srvHTTP, err := serveInside(vnet, s.exitIPFor)
	if err != nil {
		return nil, err
	}
	s.http = srvHTTP
	s.dev, s.vnet = dev, vnet
	return s, nil
}

// serveInside runs the pages the tests and benchmarks use on port 80 of a
// fake edge's TCP/IP stack.
func serveInside(vnet *wg.VNet, exitIPFor func(string) string) (*http.Server, error) {
	ln, err := vnet.ListenTCP(80, false)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/cdn-cgi/trace", func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		fmt.Fprintf(w, "fl=1\nh=fake\nip=%s\nts=%d\nvisit_scheme=http\ncolo=TST\nloc=SE\nwarp=on\n", exitIPFor(host), time.Now().Unix())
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
	mux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.ParseInt(r.URL.Query().Get("bytes"), 10, 64)
		if n <= 0 || n > 64<<30 {
			n = 64 << 20
		}
		w.Header().Set("Content-Length", strconv.FormatInt(n, 10))
		buf := make([]byte, 64<<10)
		for n > 0 {
			k := min(int64(len(buf)), n)
			if _, err := w.Write(buf[:k]); err != nil {
				return
			}
			n -= k
		}
	})
	mux.HandleFunc("/sink", func(w http.ResponseWriter, r *http.Request) {
		n, _ := io.Copy(io.Discard, r.Body)
		fmt.Fprint(w, n)
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	return srv, nil
}

// AddPeer lets a new client key in (used by the fake API) and returns the
// tunnel address assigned to it.
func (s *Server) AddPeer(pub warp.Key) (string, error) {
	s.exitMu.Lock()
	s.nextIP++
	n := len(s.Accounts) + s.nextIP - 1
	s.exitMu.Unlock()
	ip := fmt.Sprintf("10.99.%d.%d", 1+n/250, 2+n%250)
	err := s.dev.IpcSet(fmt.Sprintf("public_key=%s\nallowed_ip=%s/32\n", pub.Hex(), ip))
	return ip, err
}

// SetPeer (re)adds a client key with a known tunnel address.
func (s *Server) SetPeer(pub warp.Key, ip string) error {
	return s.dev.IpcSet(fmt.Sprintf("public_key=%s\nreplace_allowed_ips=true\nallowed_ip=%s/32\n", pub.Hex(), ip))
}

// RemovePeer stops accepting a client key.
func (s *Server) RemovePeer(pub warp.Key) error {
	return s.dev.IpcSet(fmt.Sprintf("public_key=%s\nremove=true\n", pub.Hex()))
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
