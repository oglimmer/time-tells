// Package fetch downloads a user-given URL with SSRF guards: only public
// addresses (checked at dial time, so DNS rebinding cannot bypass it), a size
// cap, a timeout and a redirect limit.
package fetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

var (
	ErrBadURL   = errors.New("enter a full http:// or https:// address")
	ErrBlocked  = errors.New("that address is on a private or local network and is not allowed")
	ErrTooLarge = errors.New("too large")
	ErrUpstream = errors.New("the image could not be downloaded from that address")
)

const maxRedirects = 3

// Fetcher downloads at most Max bytes from public http(s) URLs.
type Fetcher struct {
	Max    int64
	client *http.Client
}

// New returns a Fetcher that always uses the public-address guard.
func New(max int64) *Fetcher { return newFetcher(max, guard) }

// newFetcher allows tests to pass a nil guard to reach httptest servers on loopback.
func newFetcher(max int64, control func(network, address string, c syscall.RawConn) error) *Fetcher {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: control}
	tr := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
	}
	return &Fetcher{Max: max, client: &http.Client{
		Transport: tr,
		Timeout:   15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return fmt.Errorf("%w: too many redirects", ErrUpstream)
			}
			_, err := CheckURL(req.URL.String())
			return err
		},
	}}
}

// CheckURL accepts only absolute http(s) URLs with a host and no userinfo.
func CheckURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, ErrBadURL
	}
	return u, nil
}

var extraBlocked = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),     // "this network"
	netip.MustParsePrefix("100.64.0.0/10"), // CGNAT
}

// Blocked reports whether ip is not a public unicast address.
func Blocked(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() ||
		ip.IsMulticast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() {
		return true
	}
	for _, p := range extraBlocked {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// guard runs for every connection, with the already-resolved IP:port.
func guard(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil || Blocked(ap.Addr()) {
		return ErrBlocked
	}
	return nil
}

// Get downloads raw and returns the body. Errors wrap ErrBadURL, ErrBlocked, ErrTooLarge or ErrUpstream.
func (f *Fetcher) Get(ctx context.Context, raw string) ([]byte, error) {
	u, err := CheckURL(raw)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, ErrBadURL
	}
	req.Header.Set("User-Agent", "time-tells")
	req.Header.Set("Accept", "image/*")
	resp, err := f.client.Do(req)
	if err != nil {
		if errors.Is(err, ErrBlocked) || errors.Is(err, ErrBadURL) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("%w: status %d", ErrUpstream, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, f.Max+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	if int64(len(data)) > f.Max {
		return nil, ErrTooLarge
	}
	return data, nil
}
