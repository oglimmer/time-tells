package server

import "testing"

func TestSafeNext(t *testing.T) {
	for in, want := range map[string]string{
		"":                                 "/admin",
		"/admin":                           "/admin",
		"/oauth/authorize?client_id=x&a=b": "/oauth/authorize?client_id=x&a=b",
		"//evil.com":                       "/admin",
		"/\\evil.com":                      "/admin",
		"https://evil.com":                 "/admin",
		"evil.com":                         "/admin",
		"/ok\r\nSet-Cookie: x":             "/admin",
		"/a\\b":                            "/admin",
	} {
		if got := safeNext(in); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
}
