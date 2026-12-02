package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func proxiedClient(t *testing.T, expectWait time.Duration) *http.Client {
	addr := listen(t, &HTTP{Pick: picker(), Log: testLog})
	pu, _ := url.Parse("http://" + addr)
	return &http.Client{
		Transport: &http.Transport{Proxy: http.ProxyURL(pu), ExpectContinueTimeout: expectWait},
		Timeout:   10 * time.Second,
	}
}

// Fix #5: "Expect: 100-continue" uploads through the plain HTTP proxy used
// to hang until the client timed out.
func TestHTTPExpectContinue(t *testing.T) {
	be := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		io.WriteString(w, "got "+strconv.Itoa(len(b)))
	}))
	defer be.Close()
	// The client waits up to 3 s for "100 Continue" before sending anyway;
	// a correct proxy relays it at once.
	hc := proxiedClient(t, 3*time.Second)
	for i := 0; i < 2; i++ { // second round reuses the kept-alive connection
		req, _ := http.NewRequest("POST", be.URL+"/upload", strings.NewReader(strings.Repeat("x", 200000)))
		req.Header.Set("Expect", "100-continue")
		start := time.Now()
		resp, err := hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(b) != "got 200000" {
			t.Fatalf("body %q", b)
		}
		if el := time.Since(start); el > 2*time.Second {
			t.Fatalf("100-continue not relayed, took %v", el)
		}
	}
}

// The upstream may refuse an Expect request without reading the body.
func TestHTTPExpectRejected(t *testing.T) {
	be := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer be.Close()
	hc := proxiedClient(t, 3*time.Second)
	req, _ := http.NewRequest("POST", be.URL+"/upload", strings.NewReader(strings.Repeat("x", 100000)))
	req.Header.Set("Expect", "100-continue")
	start := time.Now()
	resp, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || time.Since(start) > 2*time.Second {
		t.Fatalf("status %d after %v", resp.StatusCode, time.Since(start))
	}
	// The proxy must still serve the next request.
	resp, err = hc.Get(be.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func TestHTTPPostKeepAlive(t *testing.T) {
	be := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		io.WriteString(w, strconv.Itoa(len(b)))
	}))
	defer be.Close()
	hc := proxiedClient(t, 0)
	for i := 1; i <= 5; i++ {
		resp, err := hc.Post(be.URL, "text/plain", strings.NewReader(strings.Repeat("y", i*1000)))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(b) != strconv.Itoa(i*1000) {
			t.Fatalf("round %d: %q", i, b)
		}
	}
}
