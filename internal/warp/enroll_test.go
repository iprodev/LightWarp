package warp_test

import (
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
	"github.com/iprodev/LightWarp/internal/warp"
)

func fakeAPI(t *testing.T) (*fakewarp.API, *fakewarp.Server, *fakewarp.MasqueServer) {
	t.Helper()
	edge, err := fakewarp.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(edge.Close)
	mq, err := fakewarp.StartMasque(0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mq.Close)
	api, err := fakewarp.StartAPI(edge, mq)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(api.Close)
	old := warp.BaseURL
	warp.BaseURL = api.URL
	t.Cleanup(func() { warp.BaseURL = old })
	return api, edge, mq
}

// A registered device switches to MASQUE (new ECDSA key, pinned endpoint
// key) and back to its WireGuard key.
func TestEnrollMASQUEAndBack(t *testing.T) {
	api, edge, mq := fakeAPI(t)
	ctx := context.Background()
	c := warp.NewClient(nil)
	a, err := c.Register(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if a.OnMASQUE() || a.PeerKey != edge.Key.Public() {
		t.Fatalf("fresh account: %+v", a)
	}
	wgPeer, wgEndpoint := a.PeerKey, a.Endpoint
	if err := c.EnrollMASQUE(ctx, a); err != nil {
		t.Fatal(err)
	}
	if !a.OnMASQUE() || !a.MasqueReady() || a.MasquePeerKey != mq.KeyPEM || a.MasqueEndpoint != "127.0.0.1" || a.MasqueEndpointV6 != "::1" {
		t.Fatalf("after MASQUE enrollment: %+v", a)
	}
	if a.PeerKey != wgPeer || a.Endpoint != wgEndpoint {
		t.Fatal("MASQUE enrollment overwrote the WireGuard fields")
	}
	if _, err := a.MasquePrivateKey(); err != nil {
		t.Fatal(err)
	}
	if pub, _ := a.MasquePeerPublicKey(); pub == nil || !pub.Equal(&mq.Key.PublicKey) {
		t.Fatal("peer key does not match the MASQUE edge")
	}
	// Refresh must understand a MASQUE device's config (PEM peer key).
	if err := c.Refresh(ctx, a); err != nil || !a.OnMASQUE() {
		t.Fatalf("refresh of a MASQUE device: %v", err)
	}
	if err := c.EnrollWireGuard(ctx, a); err != nil {
		t.Fatal(err)
	}
	if a.OnMASQUE() || a.PeerKey != edge.Key.Public() {
		t.Fatalf("after WireGuard enrollment: %+v", a)
	}
	if api.Enrollments.Load() != 2 {
		t.Fatalf("enrollments = %d", api.Enrollments.Load())
	}
	if err := a.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestEnrollNeedsCredentials(t *testing.T) {
	fakeAPI(t)
	k, _ := warp.NewPrivateKey()
	a := &warp.Account{PrivateKey: k, AddressV4: "172.16.0.2", Source: "imported"}
	if err := warp.NewClient(nil).EnrollMASQUE(context.Background(), a); err == nil {
		t.Fatal("enrolled an account without a token")
	}
}

// config.json of a MASQUE client imports as a ready MASQUE account.
func TestImportMasqueConfig(t *testing.T) {
	mq, err := fakewarp.StartMasque(1)
	if err != nil {
		t.Fatal(err)
	}
	defer mq.Close()
	src := mq.Accounts[0]
	block, _ := pem.Decode([]byte(mq.KeyPEM))
	if _, err := x509.ParsePKIXPublicKey(block.Bytes); err != nil {
		t.Fatal(err)
	}
	cfg := map[string]string{
		"private_key": src.MasqueKey, "endpoint_v4": "162.159.198.1", "endpoint_v6": "2606:4700:103::1",
		"endpoint_pub_key": mq.KeyPEM, "license": "L", "id": "dev-1", "access_token": "tok",
		"ipv4": src.AddressV4, "ipv6": "2606:4700:110:8a36::1",
	}
	b, _ := json.Marshal(cfg)
	p := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(p, b, 0o600)
	accs, err := warp.ImportFile(context.Background(), p, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := accs[0]
	if !a.MasqueReady() || a.MasqueEndpoint != "162.159.198.1" || a.MasqueEndpointV6 != "2606:4700:103::1" || a.ID != "dev-1" || a.PrivateKey.IsZero() {
		t.Fatalf("imported %+v", a)
	}
	// Broken key material is rejected.
	cfg["private_key"] = base64.StdEncoding.EncodeToString([]byte("junk"))
	b, _ = json.Marshal(cfg)
	os.WriteFile(p, b, 0o600)
	if _, err := warp.ImportFile(context.Background(), p, nil); err == nil {
		t.Fatal("broken MASQUE key accepted")
	}
}
