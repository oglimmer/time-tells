package auth

import (
	"context"
	"net/url"
	"testing"

	"golang.org/x/oauth2"
)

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

func TestLogoutURL(t *testing.T) {
	o := &OIDC{ClientID: "c", oauth: &oauth2.Config{}, endSession: "https://idp/logout?x=1"}
	got, _ := url.Parse(o.LogoutURL(context.Background(), "tok", "https://app/"))
	q := got.Query()
	if got.Host != "idp" || q.Get("x") != "1" || q.Get("client_id") != "c" ||
		q.Get("id_token_hint") != "tok" || q.Get("post_logout_redirect_uri") != "https://app/" {
		t.Errorf("bad logout URL %s", got)
	}
	o.endSession = ""
	if u := o.LogoutURL(context.Background(), "tok", "https://app/"); u != "" {
		t.Errorf("want empty without end_session_endpoint, got %s", u)
	}
}
