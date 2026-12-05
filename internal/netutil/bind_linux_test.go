package netutil

import (
	"golang.org/x/sys/unix"
	"net"
	"os"
	"testing"
)

func TestPinnedSockets(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("SO_BINDTODEVICE needs root")
	}
	def, err := DefaultInterface()
	if err != nil {
		t.Skip("no default route:", err)
	}
	if c, err := Dialer().Dial("udp4", "192.0.2.1:9"); err != nil {
		t.Skipf("no IPv4 route to the test address: %v", err)
	} else {
		c.Close()
	}
	lo, err := net.InterfaceByName("lo")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { SetOutbound(nil) })

	// Pinned to the default interface, the Internet is still reachable.
	SetOutbound(def)
	c, err := Dialer().Dial("udp4", "192.0.2.1:9")
	if err != nil {
		t.Fatalf("pinned to %s: %v", def.Name, err)
	}
	c.Close()
	u, err := ListenUDP("udp", nil)
	if err != nil {
		t.Fatal(err)
	}
	u.Close()

	// The socket really carries the pin.
	c, err = Dialer().Dial("udp4", "192.0.2.1:9")
	if err != nil {
		t.Fatal(err)
	}
	if got := boundDevice(t, c.(*net.UDPConn)); got != def.Name {
		t.Fatalf("SO_BINDTODEVICE = %q, want %q", got, def.Name)
	}
	c.Close()
	// Loopback targets are never pinned.
	SetOutbound(def)
	ln, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	c, err = Dialer().Dial("udp4", ln.LocalAddr().String())
	if err != nil {
		t.Fatalf("loopback with a pin: %v", err)
	}
	if got := boundDevice(t, c.(*net.UDPConn)); got != "" {
		t.Fatalf("a loopback socket was pinned to %q", got)
	}
	c.Close()
	_ = lo
}

func boundDevice(t *testing.T, c *net.UDPConn) string {
	t.Helper()
	rc, err := c.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var name string
	var gerr error
	_ = rc.Control(func(fd uintptr) {
		name, gerr = unix.GetsockoptString(int(fd), unix.SOL_SOCKET, unix.SO_BINDTODEVICE)
	})
	if gerr != nil {
		t.Fatal(gerr)
	}
	return name
}

func TestDefaultRouteParsing(t *testing.T) {
	dir := t.TempDir()
	v4 := dir + "/route"
	os.WriteFile(v4, []byte(`Iface	Destination	Gateway 	Flags	RefCnt	Use	Metric	Mask		MTU	Window	IRTT
lightwarp0	00000000	00000000	0001	0	0	0	00000080	0	0	0
wlan0	00000000	0101A8C0	0003	0	0	600	00000000	0	0	0
eth0	00000000	0101A8C0	0003	0	0	100	00000000	0	0	0
eth0	0001A8C0	00000000	0001	0	0	100	00FFFFFF	0	0	0
`), 0o600)
	if got := defaultRoute(v4, 0, 1, 7, 6, nil); got != "eth0" {
		t.Fatalf("default = %q, want eth0", got)
	}
	if got := defaultRoute(v4, 0, 1, 7, 6, []string{"eth0"}); got != "wlan0" {
		t.Fatalf("default skipping eth0 = %q", got)
	}
	v6 := dir + "/ipv6_route"
	os.WriteFile(v6, []byte(`00000000000000000000000000000000 01 00000000000000000000000000000000 00 00000000000000000000000000000000 00000000 00000001 00000000 00000001 lightwarp0
00000000000000000000000000000000 00 00000000000000000000000000000000 00 fe800000000000000000000000000001 00000400 00000001 00000000 00450003 wlan0
00000000000000000000000000000000 00 00000000000000000000000000000000 00 00000000000000000000000000000000 ffffffff 00000001 00000000 00200200 lo
`), 0o600)
	if got := defaultRoute6(v6, nil); got != "wlan0" {
		t.Fatalf("v6 default = %q, want wlan0", got)
	}
}
