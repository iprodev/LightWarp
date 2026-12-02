package warp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Fix #2: Cloudflare reports warp_plus=true for new free accounts; they must
// still count as free (replaceable).
func TestFreeAccountIsNotWarpPlus(t *testing.T) {
	c, _ := mockAPI(t)
	a, err := c.Register(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if a.WarpPlus || a.AccountType != "free" || !a.CanReplace() {
		t.Fatalf("free account misdetected: plus=%v type=%s replace=%v", a.WarpPlus, a.AccountType, a.CanReplace())
	}
	// Fix #10: the IPv6 endpoint is kept for IPv6-only hosts.
	if a.EndpointV6 != "[2606:4700:d0::a29f:c007]:2408" {
		t.Fatalf("EndpointV6 = %q", a.EndpointV6)
	}
	for _, tc := range []struct {
		typ     string
		premium int64
		want    bool
	}{{"free", 0, false}, {"limited", 0, true}, {"unlimited", 0, true}, {"free", 10 << 30, true}, {"team", 0, false}} {
		if got := IsPlus(tc.typ, tc.premium); got != tc.want {
			t.Errorf("IsPlus(%s,%d)=%v", tc.typ, tc.premium, got)
		}
	}
	team := &Account{Source: "registered", AccountType: "team"}
	if team.CanReplace() {
		t.Error("team accounts must not be replaced")
	}
}

// Fix #2: files written by v0.1.0 carry warp_plus=true on free accounts.
func TestStoreRepairsOldWarpPlusFlag(t *testing.T) {
	dir := t.TempDir()
	k, _ := NewPrivateKey()
	old := fmt.Sprintf(`{"version":1,"accounts":[{"id":"x","private_key":%q,"peer_public_key":%q,
	  "address_v4":"172.16.0.2","account_type":"free","warp_plus":true,"source":"registered"}]}`, k.String(), DefaultPeerPublicKey)
	os.WriteFile(filepath.Join(dir, "accounts.json"), []byte(old), 0o600)
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if a := s.All()[0]; a.WarpPlus || !a.CanReplace() {
		t.Fatalf("not repaired: %+v", a)
	}
}

func newAcc(t *testing.T, n int) *Account {
	k, err := NewPrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	return &Account{ID: fmt.Sprintf("acc-%03d", n), PrivateKey: k, AddressV4: "172.16.0.2", Source: "registered"}
}

// Fix #3: the service and CLI commands are separate processes with their own
// Store; neither may wipe out the other's changes.
func TestStoreNoLostUpdates(t *testing.T) {
	dir := t.TempDir()
	service, _ := OpenStore(dir)
	cli, _ := OpenStore(dir)
	a, b := newAcc(t, 1), newAcc(t, 2)
	if err := service.Add(a); err != nil {
		t.Fatal(err)
	}
	if err := cli.Add(b); err != nil { // cli loaded before a existed
		t.Fatal(err)
	}
	if got := len(service.All()); got != 2 { // service sees the CLI's account
		t.Fatalf("service sees %d accounts", got)
	}
	repl := newAcc(t, 3)
	if err := service.Replace(a, repl); err != nil {
		t.Fatal(err)
	}
	if err := cli.Remove(b); err != nil {
		t.Fatal(err)
	}
	final, _ := OpenStore(dir)
	all := final.All()
	if len(all) != 1 || all[0].PrivateKey != repl.PrivateKey {
		t.Fatalf("final state wrong: %d accounts", len(all))
	}

	// Many writers in parallel, each with its own Store, like many processes.
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			s, _ := OpenStore(dir)
			for i := 0; i < 10; i++ {
				if err := s.Add(newAcc(t, 100+w*10+i)); err != nil {
					t.Error(err)
				}
			}
		}(w)
	}
	wg.Wait()
	if got := len(final.All()); got != 81 {
		t.Fatalf("expected 81 accounts after parallel writers, got %d", got)
	}
}
