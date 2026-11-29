package oauth

import (
	"context"
	"os"
	"strings"
	"testing"

	"time-tells/backend/internal/auth"
	"time-tells/backend/internal/db"
)

// TestFlowDB runs the grant lifecycle against Postgres; set TT_TEST_DATABASE_URL to enable.
func TestFlowDB(t *testing.T) {
	dsn := os.Getenv("TT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TT_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := &Server{DB: pool, Issuer: "http://localhost:8087"}

	reg, err := s.Register(ctx, RegisterRequest{ClientName: "db test", RedirectURIs: []string{"http://localhost:9/cb"}})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM oauth_clients WHERE id = $1`, reg.ClientID)
	cl, err := s.client(ctx, reg.ClientID)
	if err != nil {
		t.Fatal(err)
	}
	v := strings.Repeat("q", 43)
	u := auth.User{Sub: "db-test-sub", Name: "DB Test", Email: "db@example.com"}
	code, err := s.IssueCode(ctx, AuthRequest{ClientID: cl.ID, RedirectURI: "http://localhost:9/cb", CodeChallenge: challenge(v)}, u)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := s.ExchangeCode(ctx, cl, code, "http://localhost:9/cb", v, s.Resource())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.VerifyAccessToken(ctx, tok.AccessToken); err != nil || got != u {
		t.Fatalf("VerifyAccessToken = %+v, %v", got, err)
	}
	s.Allowed = func(string) bool { return false } // email removed from ALLOWED_EMAILS
	if _, err := s.VerifyAccessToken(ctx, tok.AccessToken); err != ErrInvalidToken {
		t.Errorf("token of a no longer allowed email: %v", err)
	}
	s.Allowed = nil
	if _, err := s.VerifyAccessToken(ctx, tok.RefreshToken); err == nil {
		t.Error("refresh token accepted as access token")
	}
	conns, err := s.Connections(ctx, u.Sub)
	if err != nil || len(conns) != 1 || conns[0].LastUsedAt == nil {
		t.Fatalf("Connections = %+v, %v", conns, err)
	}
	if err := s.DeleteConnection(ctx, "someone-else", conns[0].ID); err != ErrNotFound {
		t.Errorf("foreign delete: %v", err)
	}
	if err := s.DeleteConnection(ctx, u.Sub, conns[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.VerifyAccessToken(ctx, tok.AccessToken); err != ErrInvalidToken {
		t.Errorf("revoked token: %v", err)
	}

	// account deletion drops every grant, so a fresh token dies too
	code, err = s.IssueCode(ctx, AuthRequest{ClientID: cl.ID, RedirectURI: "http://localhost:9/cb", CodeChallenge: challenge(v)}, u)
	if err != nil {
		t.Fatal(err)
	}
	if tok, err = s.ExchangeCode(ctx, cl, code, "http://localhost:9/cb", v, s.Resource()); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUser(ctx, u.Sub); err != nil {
		t.Fatal(err)
	}
	if _, err := s.VerifyAccessToken(ctx, tok.AccessToken); err != ErrInvalidToken {
		t.Errorf("token after DeleteUser: %v", err)
	}
}
