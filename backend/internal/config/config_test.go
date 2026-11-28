package config

import "testing"

func TestLoginAllowed(t *testing.T) {
	t.Setenv("ALLOWED_EMAILS", " Me@Example.com , ,other@example.com")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		email    string
		verified bool
		want     bool
	}{
		{"me@example.com", true, true},
		{"ME@EXAMPLE.COM ", true, true},
		{"other@example.com", true, true},
		{"me@example.com", false, false},
		{"stranger@example.com", true, false},
		{"", true, false},
	}
	for _, tc := range cases {
		if got := c.LoginAllowed(tc.email, tc.verified); got != tc.want {
			t.Errorf("LoginAllowed(%q, %v) = %v, want %v", tc.email, tc.verified, got, tc.want)
		}
	}

	if !(Config{}).LoginAllowed("anyone@example.com", false) {
		t.Error("empty list must allow everyone")
	}
}
