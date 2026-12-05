// Package sysvpn is the desktop counterpart of Android's VpnService: it
// creates a TUN device, points the default routes (and DNS) of the whole
// computer at it and pins the engine's own sockets to the real network
// interface, so the WARP tunnels do not route into themselves. The local
// network keeps its more specific routes and stays reachable directly.
//
// Changes that outlive the process (DNS settings on macOS and Windows) are
// recorded in a file first, so a crash is undone on the next start.
package sysvpn

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/internal/tun"
	wgtun "github.com/iprodev/LightWarp/third_party/wireguard-go/tun"
)

// The device's addresses (a /30 and a /126, like Android's VPN) and the DNS
// servers queries are sent to, through the tunnels.
var (
	Addr4 = netip.MustParsePrefix("172.19.0.1/30")
	Peer4 = netip.MustParseAddr("172.19.0.2")
	Addr6 = netip.MustParsePrefix("fdfe:dcba:9876::1/126")
	DNS   = []netip.Addr{
		netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("1.0.0.1"),
		netip.MustParseAddr("2606:4700:4700::1111"),
	}
	// Half-default routes win over the real default route without
	// replacing it.
	Routes = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/1"), netip.MustParsePrefix("128.0.0.0/1"),
		netip.MustParsePrefix("::/1"), netip.MustParsePrefix("8000::/1"),
	}
)

// Options configures Up.
type Options struct {
	MTU int
	// StateDir keeps the record of changes to undo (the data directory).
	StateDir string
	Log      *slog.Logger
	// Routes sent into the device (default: Routes, i.e. everything).
	Routes []netip.Prefix
	// KeepDNS leaves the system's DNS settings alone.
	KeepDNS bool
}

// VPN is a configured TUN device.
type VPN struct {
	// Device carries the packets, for tun.Start.
	Device io.ReadWriteCloser
	Name   string

	dev   wgtun.Device
	log   *slog.Logger
	state string
	stop  chan struct{}
	once  sync.Once
}

// Pin finds the interface of the default route and pins the engine's
// sockets to it. Call it before any tunnel opens its socket.
func Pin(log *slog.Logger, skip ...string) (*netutil.Iface, error) {
	iface, err := netutil.DefaultInterface(skip...)
	if err != nil {
		return nil, fmt.Errorf("finding the network interface: %w", err)
	}
	netutil.SetOutbound(iface)
	log.Info("engine traffic pinned to the network interface", "interface", iface.Name)
	return iface, nil
}

// Up creates and configures the device. Pin must have run.
func Up(o Options) (*VPN, error) {
	if o.MTU <= 0 {
		o.MTU = 1500
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Routes == nil {
		if netutil.Outbound() == nil {
			return nil, errors.New("sysvpn: Pin must run before the default routes are taken")
		}
		o.Routes = Routes
	}
	v := &VPN{log: o.Log, stop: make(chan struct{}), state: filepath.Join(o.StateDir, "vpn-undo.json")}
	v.undoLeftovers()

	dev, err := wgtun.CreateTUN(deviceName, o.MTU)
	if err != nil {
		return nil, fmt.Errorf("creating the TUN device: %w%s", err, createHint)
	}
	name, err := dev.Name()
	if err != nil {
		dev.Close()
		return nil, err
	}
	v.dev, v.Name = dev, name
	ifi, err := net.InterfaceByName(name)
	if err != nil {
		dev.Close()
		return nil, err
	}
	undo, err := configure(name, ifi.Index, o)
	if len(undo) > 0 {
		v.saveUndo(undo)
	}
	if err != nil {
		v.Close()
		return nil, err
	}
	v.Device = tun.FromDevice(dev, o.MTU)
	go v.follow()
	o.Log.Info("VPN device up", "device", name, "mtu", o.MTU)
	return v, nil
}

// Close removes the device and its routes and undoes the DNS changes.
func (v *VPN) Close() error {
	v.once.Do(func() {
		close(v.stop)
		if v.dev != nil {
			_ = v.dev.Close()
		}
		v.undoLeftovers()
		netutil.SetOutbound(nil)
	})
	return nil
}

// follow re-pins the engine's sockets when the default route moves to
// another interface (Wi-Fi to Ethernet, ...).
func (v *VPN) follow() {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-v.stop:
			return
		case <-t.C:
		}
		cur := netutil.Outbound()
		iface, err := netutil.DefaultInterface(v.Name)
		if err != nil || cur == nil || (iface.Name == cur.Name && iface.Index == cur.Index) {
			continue
		}
		netutil.SetOutbound(iface)
		v.log.Info("network changed; engine traffic now uses", "interface", iface.Name)
	}
}

// --- undo record -----------------------------------------------------------

func (v *VPN) saveUndo(cmds [][]string) {
	if v.state == "" {
		return
	}
	data, _ := json.Marshal(cmds)
	if err := os.WriteFile(v.state, data, 0o600); err != nil {
		v.log.Warn("could not record the changes to undo", "err", err)
	}
}

// undoLeftovers runs the recorded undo commands, from this run or one that
// crashed, and forgets them.
func (v *VPN) undoLeftovers() {
	if v.state == "" {
		return
	}
	data, err := os.ReadFile(v.state)
	if err != nil {
		return
	}
	var cmds [][]string
	if json.Unmarshal(data, &cmds) == nil {
		for _, c := range cmds {
			if len(c) == 0 {
				continue
			}
			if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
				v.log.Warn("undo failed", "cmd", strings.Join(c, " "), "err", err, "out", strings.TrimSpace(string(out)))
			}
		}
	}
	_ = os.Remove(v.state)
}

// run executes a configuration command.
func run(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func dnsStrings(v6 bool) []string {
	var out []string
	for _, a := range DNS {
		if a.Is6() == v6 {
			out = append(out, a.String())
		}
	}
	return out
}
