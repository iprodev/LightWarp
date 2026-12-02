package warp

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestLiveTLS checks that the Android TLS fingerprint is accepted by the real
// API using a read-only endpoint. Run with LIGHTWARP_LIVE=1.
func TestLiveTLS(t *testing.T) {
	if os.Getenv("LIGHTWARP_LIVE") == "" {
		t.Skip("set LIGHTWARP_LIVE=1 to talk to api.cloudflareclient.com")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var out map[string]any
	if err := NewClient(nil).do(ctx, "GET", "/client_config", "", nil, &out); err != nil {
		t.Fatal(err)
	}
	t.Logf("client_config keys: %d", len(out))
}
