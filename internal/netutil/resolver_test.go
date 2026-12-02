package netutil

import (
	"net/netip"
	"testing"
)

func TestSortByPreference(t *testing.T) {
	in := []netip.Addr{netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("1.2.3.4"), netip.MustParseAddr("5.6.7.8")}
	got := SortByPreference(in, false)
	if len(got) != 3 || got[0].String() != "1.2.3.4" || got[2].String() != "2001:db8::1" {
		t.Fatalf("v4 first: %v", got)
	}
	got = SortByPreference(in, true)
	if len(got) != 3 || got[0].String() != "2001:db8::1" {
		t.Fatalf("v6 first: %v", got)
	}
}
