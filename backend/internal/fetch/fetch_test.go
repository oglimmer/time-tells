package fetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestBlocked(t *testing.T) {
	for _, tc := range []struct {
		ip      string
		blocked bool
	}{
		{"93.184.215.14", false},
		{"8.8.8.8", false},
		{"2606:4700:4700::1111", false},
		{"127.0.0.1", true},
		{"10.1.2.3", true},
		{"172.16.0.1", true},
		{"192.168.1.1", true},
		{"169.254.169.254", true},
		{"100.64.0.1", true},
		{"0.0.0.0", true},
		{"::", true},
		{"::1", true},
		{"fc00::1", true},
		{"fe80::1", true},
		{"ff02::1", true},
		{"224.0.0.1", true},
		{"::ffff:127.0.0.1", true},
		{"::ffff:10.0.0.1", true},
	} {
		if got := Blocked(netip.MustParseAddr(tc.ip)); got != tc.blocked {
			t.Errorf("Blocked(%s) = %v, want %v", tc.ip, got, tc.blocked)
		}
	}
}

func TestCheckURL(t *testing.T) {
	for _, tc := range []struct {
		url string
		ok  bool
	}{
		{"https://example.com/a.png", true},
		{"http://example.com:8080/a.png?x=1", true},
		{"", false},
		{"ftp://example.com/a.png", false},
		{"file:///etc/passwd", false},
		{"https://user:pass@example.com/a.png", false},
		{"https://user@example.com/a.png", false},
		{"https:///a.png", false},
		{"example.com/a.png", false},
	} {
		if _, err := CheckURL(tc.url); (err == nil) != tc.ok {
			t.Errorf("CheckURL(%q) err = %v, want ok=%v", tc.url, err, tc.ok)
		}
	}
}

var png = []byte("\x89PNG\r\n\x1a\n0000IHDR")

func testServer(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/img.png", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "time-tells" || r.Header.Get("Cookie") != "" {
			http.Error(w, "bad headers", http.StatusBadRequest)
			return
		}
		_, _ = w.Write(png)
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(make([]byte, 101)) })
	mux.HandleFunc("/missing", http.NotFound)
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) })
	mux.HandleFunc("/to-ftp", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "ftp://example.com/x", http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestGet(t *testing.T) {
	srv := testServer(t)
	f := newFetcher(100, nil) // no guard: httptest listens on loopback
	ctx := context.Background()

	data, err := f.Get(ctx, srv.URL+"/img.png")
	if err != nil || string(data) != string(png) {
		t.Fatalf("happy path: %q, %v", data, err)
	}
	for path, want := range map[string]error{
		"/big":     ErrTooLarge,
		"/missing": ErrUpstream,
		"/loop":    ErrUpstream,
		"/to-ftp":  ErrBadURL,
	} {
		if _, err := f.Get(ctx, srv.URL+path); !errors.Is(err, want) {
			t.Errorf("%s: err = %v, want %v", path, err, want)
		}
	}
}

func TestGetGuardBlocksLoopback(t *testing.T) {
	srv := testServer(t)
	_, err := New(100).Get(context.Background(), srv.URL+"/img.png")
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v, want ErrBlocked", err)
	}
	// "localhost" resolves to loopback; the dial-time check catches it too.
	_, err = New(100).Get(context.Background(), strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)+"/img.png")
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("localhost: err = %v, want ErrBlocked", err)
	}
}
