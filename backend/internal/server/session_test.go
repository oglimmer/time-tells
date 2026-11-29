package server

import (
	"net/http/httptest"
	"testing"

	"time-tells/backend/internal/auth"
	"time-tells/backend/internal/config"
)

// A valid session stops working once its email is removed from ALLOWED_EMAILS.
func TestSessionUserAllowList(t *testing.T) {
	a := &App{Sessions: auth.Sessions{Secret: []byte("k")}}
	tok, err := a.Sessions.Sign(auth.User{Sub: "s1", Email: "Ann@Example.com"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		allowed []string
		want    bool
	}{{nil, true}, {[]string{"ann@example.com"}, true}, {[]string{"bob@example.com"}, false}} {
		a.Cfg = config.Config{AllowedEmails: tc.allowed}
		r := httptest.NewRequest("GET", "/api/me", nil)
		r.Header.Set("Cookie", sessionCookie+"="+tok)
		if _, ok := a.SessionUser(r); ok != tc.want {
			t.Errorf("allowed=%v: ok=%v, want %v", tc.allowed, ok, tc.want)
		}
	}
}
