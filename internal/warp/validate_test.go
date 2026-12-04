package warp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Fix #3: a "null" entry in accounts.json used to crash the service at
// start-up (and every restart after it). Now it is dropped, broken entries
// are kept in the file but not used, and good ones still work.
func TestStoreSurvivesNullAndBrokenEntries(t *testing.T) {
	dir := t.TempDir()
	good := newAcc(t, 1)
	raw := `{"version":1,"accounts":[null,
	  {"id":"broken-no-key","address_v4":"172.16.0.9","source":"imported"},
	  {"id":"` + good.ID + `","private_key":"` + good.PrivateKey.String() + `","address_v4":"172.16.0.2","source":"imported"}]}`
	if err := os.WriteFile(filepath.Join(dir, "accounts.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(s.All()); n != 2 {
		t.Fatalf("All() = %d entries, want 2 (null dropped)", n)
	}
	act := s.Active()
	if len(act) != 1 || act[0].ID != good.ID {
		t.Fatalf("Active() = %v", act)
	}
	bad := s.Invalid()
	if len(bad) != 1 || bad[0].Index != 1 || !strings.Contains(bad[0].Err.Error(), "private_key") {
		t.Fatalf("Invalid() = %+v", bad)
	}
	// A write keeps the broken entry for the user to fix.
	if err := s.Add(newAcc(t, 2)); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "accounts.json"))
	if !strings.Contains(string(b), "broken-no-key") || strings.Contains(string(b), "null") {
		t.Fatalf("file after write:\n%s", b)
	}
	if err := s.Add(nil); err == nil {
		t.Fatal("Add(nil) accepted")
	}
	if err := s.Replace(good, nil); err == nil {
		t.Fatal("Replace with nil accepted")
	}
}

// Fix #3: importing JSON validates every entry instead of panicking on
// null and accepting accounts without keys.
func TestImportJSONValidates(t *testing.T) {
	dir := t.TempDir()
	good := newAcc(t, 1)
	write := func(s string) string {
		p := filepath.Join(dir, "in.json")
		os.WriteFile(p, []byte(s), 0o600)
		return p
	}
	ctx := context.Background()
	if _, err := ImportFile(ctx, write(`{"accounts":[null]}`), nil); err == nil || !strings.Contains(err.Error(), "no usable") {
		t.Fatalf("only null: %v", err)
	}
	if _, err := ImportFile(ctx, write(`{"accounts":[{"id":"x","address_v4":"1.2.3.4"}]}`), nil); err == nil {
		t.Fatal("account without keys accepted")
	}
	accs, err := ImportFile(ctx, write(`{"accounts":[null,{"id":"nokey","address_v4":"172.16.0.3"},
	  {"id":"`+good.ID+`","private_key":"`+good.PrivateKey.String()+`","address_v4":"172.16.0.2","account_type":"free","warp_plus":true}]}`), nil)
	var skipped *SkippedError
	if !errors.As(err, &skipped) || len(skipped.Entries) != 2 {
		t.Fatalf("want 2 skipped entries, got %v", err)
	}
	if len(accs) != 1 || accs[0].ID != good.ID || accs[0].WarpPlus {
		t.Fatalf("imported %+v", accs)
	}
}

func TestAccountValidate(t *testing.T) {
	a := newAcc(t, 1)
	if err := a.Validate(); err != nil {
		t.Fatal(err)
	}
	b := *a
	b.AddressV4, b.AddressV6 = "", ""
	if b.Validate() == nil {
		t.Fatal("no address accepted")
	}
	c := *a
	c.AddressV4 = "not-an-ip"
	if c.Validate() == nil {
		t.Fatal("bad address accepted")
	}
	d := *a
	d.Tunnel, d.Token = TunnelMASQUE, ""
	if d.Validate() == nil {
		t.Fatal("MASQUE account without MASQUE keys or token accepted")
	}
	d.Token, d.ID = "tok", "id"
	if err := d.Validate(); err != nil {
		t.Fatalf("MASQUE account that can be re-enrolled rejected: %v", err)
	}
	var nilAcc *Account
	if nilAcc.Validate() == nil || nilAcc.Short() != "-" {
		t.Fatal("nil account")
	}
}
