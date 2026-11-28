package oauth

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestValidRedirectURI(t *testing.T) {
	for uri, want := range map[string]bool{
		"https://claude.ai/api/mcp/auth_callback":  true,
		"https://claude.com/api/mcp/auth_callback": true,
		"http://localhost:33418/callback":          true,
		"http://127.0.0.1/cb":                      true,
		"http://[::1]:9000/cb":                     true,
		"https://example.com/cb?x=1":               true,
		"http://example.com/cb":                    false,
		"http://localhost.evil.com/cb":             false,
		"https://example.com/cb#frag":              false,
		"https://user:pw@example.com/cb":           false,
		"javascript:alert(1)":                      false,
		"myapp://cb":                               false,
		"/relative":                                false,
		"":                                         false,
		"https://" + strings.Repeat("a", 2000):     false,
	} {
		if got := validRedirectURI(uri); got != want {
			t.Errorf("validRedirectURI(%q) = %v, want %v", uri, got, want)
		}
	}
}

func TestRegisterValidate(t *testing.T) {
	ok := RegisterRequest{RedirectURIs: []string{"https://claude.ai/api/mcp/auth_callback"}}
	if e := ok.validate(); e != nil || ok.TokenEndpointAuthMethod != "none" || len(ok.GrantTypes) != 2 {
		t.Fatalf("defaults: %v %+v", e, ok)
	}
	bad := []RegisterRequest{
		{},
		{RedirectURIs: make([]string, 11)},
		{RedirectURIs: []string{"http://example.com/cb"}},
		{RedirectURIs: ok.RedirectURIs, GrantTypes: []string{"client_credentials"}},
		{RedirectURIs: ok.RedirectURIs, ResponseTypes: []string{"token"}},
		{RedirectURIs: ok.RedirectURIs, TokenEndpointAuthMethod: "private_key_jwt"},
		{RedirectURIs: ok.RedirectURIs, ClientName: strings.Repeat("x", 201)},
	}
	for i, q := range bad {
		if q.validate() == nil {
			t.Errorf("case %d accepted: %+v", i, q)
		}
	}
}

func challenge(v string) string {
	h := sha256.Sum256([]byte(v))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

func TestVerifyPKCE(t *testing.T) {
	v := strings.Repeat("abcdefghij", 5)
	// RFC 7636 appendix B test vector
	rfc := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	for _, c := range []struct {
		verifier, challenge string
		want                bool
	}{
		{rfc, "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", true},
		{v, challenge(v), true},
		{v + "x", challenge(v), false},
		{"short", challenge("short"), false},
		{v, v, false}, // plain method not accepted
	} {
		if got := verifyPKCE(c.verifier, c.challenge); got != c.want {
			t.Errorf("verifyPKCE(%q) = %v, want %v", c.verifier, got, c.want)
		}
	}
}

func TestCheckCode(t *testing.T) {
	now := time.Now()
	v := strings.Repeat("v", 50)
	good := codeRow{ClientID: "c1", RedirectURI: "https://a/cb", Challenge: challenge(v), ExpiresAt: now.Add(time.Minute)}
	res := "https://app/mcp"
	cases := map[string]struct {
		mod          func(*codeRow)
		client, ruri string
		verifier     string
		resource     string
		want         string
	}{
		"ok":            {nil, "c1", "https://a/cb", v, "", ""},
		"ok resource":   {nil, "c1", "https://a/cb", v, "HTTPS://app/mcp/", ""},
		"used":          {func(c *codeRow) { c.Used = true }, "c1", "https://a/cb", v, "", "invalid_grant"},
		"grant revoked": {func(c *codeRow) { c.GrantRevoked = true }, "c1", "https://a/cb", v, "", "invalid_grant"},
		"expired":       {func(c *codeRow) { c.ExpiresAt = now }, "c1", "https://a/cb", v, "", "invalid_grant"},
		"other client":  {nil, "c2", "https://a/cb", v, "", "invalid_grant"},
		"other ruri":    {nil, "c1", "https://a/cb2", v, "", "invalid_grant"},
		"bad verifier":  {nil, "c1", "https://a/cb", v + "x", "", "invalid_grant"},
		"bad resource":  {nil, "c1", "https://a/cb", v, "https://other/mcp", "invalid_target"},
	}
	for name, c := range cases {
		row := good
		if c.mod != nil {
			c.mod(&row)
		}
		e := checkCode(row, now, c.client, c.ruri, c.verifier, c.resource, res)
		if got := ""; e != nil {
			got = e.Code
			if got != c.want {
				t.Errorf("%s: got %q, want %q", name, got, c.want)
			}
		} else if c.want != "" {
			t.Errorf("%s: got ok, want %q", name, c.want)
		}
	}
}

func TestCheckRefresh(t *testing.T) {
	now := time.Now()
	good := refreshRow{ClientID: "c1", ExpiresAt: now.Add(time.Hour)}
	old, recent := now.Add(-time.Minute), now.Add(-time.Second)
	for name, c := range map[string]struct {
		mod       func(*refreshRow)
		client    string
		reuse, ok bool
	}{
		"ok":           {nil, "c1", false, true},
		"rotated":      {func(r *refreshRow) { r.UsedAt = &old }, "c1", true, false},
		"parallel":     {func(r *refreshRow) { r.UsedAt = &recent }, "c1", false, true},
		"revoked":      {func(r *refreshRow) { r.Revoked = true; r.UsedAt = &old }, "c1", false, false},
		"expired":      {func(r *refreshRow) { r.ExpiresAt = now.Add(-time.Second) }, "c1", false, false},
		"other client": {func(r *refreshRow) { r.UsedAt = &old }, "c2", false, false},
	} {
		row := good
		if c.mod != nil {
			c.mod(&row)
		}
		reuse, e := checkRefresh(row, now, c.client)
		if reuse != c.reuse || (e == nil) != c.ok {
			t.Errorf("%s: reuse=%v err=%v", name, reuse, e)
		}
	}
}

func TestCSRF(t *testing.T) {
	s := &Server{Secret: []byte("k")}
	ar := AuthRequest{ClientID: "c", RedirectURI: "https://a/cb", State: "s"}
	tok := s.CSRFToken("sub", ar, time.Now().Add(time.Minute))
	if !s.checkCSRF(tok, "sub", ar) {
		t.Fatal("valid token rejected")
	}
	other := ar
	other.RedirectURI = "https://evil/cb"
	if s.checkCSRF(tok, "sub2", ar) || s.checkCSRF(tok, "sub", other) || s.checkCSRF("x."+tok, "sub", ar) {
		t.Error("token accepted for other user/params")
	}
	if s.checkCSRF(s.CSRFToken("sub", ar, time.Now().Add(-time.Second)), "sub", ar) {
		t.Error("expired token accepted")
	}
}
