package auth

import "testing"

func TestSessionRoundTrip(t *testing.T) {
	s := Sessions{Secret: []byte("test-secret-test-secret-test-secret")}
	want := User{Sub: "abc", Name: "Ada", Email: "ada@example.com"}
	tok, err := s.Sign(want)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Verify(tok); err != nil || got != want {
		t.Fatalf("Verify = %+v, %v", got, err)
	}

	tampered := tok[:len(tok)-2] + "xx"
	if _, err := s.Verify(tampered); err == nil {
		t.Error("tampered token accepted")
	}
	if _, err := (Sessions{Secret: []byte("other-secret-other-secret-other")}).Verify(tok); err == nil {
		t.Error("token signed with another secret accepted")
	}
}
