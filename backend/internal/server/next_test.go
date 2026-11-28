package server

import "testing"

func TestSafeNext(t *testing.T) {
	for in, want := range map[string]string{
		"":                                 "/create",
		"/create":                          "/create",
		"/oauth/authorize?client_id=x&a=b": "/oauth/authorize?client_id=x&a=b",
		"//evil.com":                       "/create",
		"/\\evil.com":                      "/create",
		"https://evil.com":                 "/create",
		"evil.com":                         "/create",
		"/ok\r\nSet-Cookie: x":             "/create",
		"/a\\b":                            "/create",
	} {
		if got := safeNext(in); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
}
