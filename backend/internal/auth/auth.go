package auth

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/oauth2"
)

type User struct {
	Sub   string `json:"sub"`
	Name  string `json:"name"`
	Email string `json:"email"`
	// EmailVerified is only set right after the OIDC exchange, not stored in the session.
	EmailVerified bool `json:"-"`
	// IDToken is the raw ID token, kept only as id_token_hint for the provider logout.
	IDToken string `json:"-"`
}

const SessionTTL = 7 * 24 * time.Hour

type sessionClaims struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	jwt.RegisteredClaims
}

// Sessions signs and verifies stateless HS256 session tokens.
type Sessions struct{ Secret []byte }

func (s Sessions) Sign(u User) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, sessionClaims{
		Name: u.Name, Email: u.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   u.Sub,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(SessionTTL)),
		},
	}).SignedString(s.Secret)
}

func (s Sessions) Verify(token string) (User, error) {
	var c sessionClaims
	_, err := jwt.ParseWithClaims(token, &c, func(*jwt.Token) (any, error) { return s.Secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil {
		return User{}, err
	}
	if c.Subject == "" {
		return User{}, errors.New("session without subject")
	}
	return User{Sub: c.Subject, Name: c.Name, Email: c.Email}, nil
}

// OIDC wraps the provider; discovery is lazy so the server starts even if the IdP is down.
type OIDC struct {
	Issuer, ClientID, ClientSecret, RedirectURL string

	mu         sync.Mutex
	oauth      *oauth2.Config
	verifier   *oidc.IDTokenVerifier
	endSession string // empty when the provider has no RP-initiated logout
}

func (o *OIDC) init(ctx context.Context) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.oauth != nil {
		return nil
	}
	p, err := oidc.NewProvider(ctx, o.Issuer)
	if err != nil {
		return fmt.Errorf("oidc discovery: %w", err)
	}
	var meta struct {
		EndSession string `json:"end_session_endpoint"`
	}
	_ = p.Claims(&meta)
	o.endSession = meta.EndSession
	o.verifier = p.Verifier(&oidc.Config{ClientID: o.ClientID})
	o.oauth = &oauth2.Config{
		ClientID: o.ClientID, ClientSecret: o.ClientSecret, RedirectURL: o.RedirectURL,
		Endpoint: p.Endpoint(), Scopes: []string{oidc.ScopeOpenID, "profile", "email"},
	}
	return nil
}

func (o *OIDC) AuthURL(ctx context.Context, state, nonce string) (string, error) {
	if err := o.init(ctx); err != nil {
		return "", err
	}
	return o.oauth.AuthCodeURL(state, oidc.Nonce(nonce)), nil
}

// Exchange trades the code for an ID token, verifies it and its nonce.
func (o *OIDC) Exchange(ctx context.Context, code, nonce string) (User, error) {
	if err := o.init(ctx); err != nil {
		return User{}, err
	}
	tok, err := o.oauth.Exchange(ctx, code)
	if err != nil {
		return User{}, fmt.Errorf("code exchange: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok {
		return User{}, errors.New("no id_token in token response")
	}
	idt, err := o.verifier.Verify(ctx, raw)
	if err != nil {
		return User{}, fmt.Errorf("verify id_token: %w", err)
	}
	if idt.Nonce != nonce {
		return User{}, errors.New("nonce mismatch")
	}
	var c struct {
		Name          string `json:"name"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
	}
	if err := idt.Claims(&c); err != nil {
		return User{}, err
	}
	return User{Sub: idt.Subject, Name: c.Name, Email: c.Email, EmailVerified: c.EmailVerified, IDToken: raw}, nil
}

// LogoutURL is the provider's end-session URL that comes back to redirectTo, or "" when the
// provider has none (or is down): then only the local session ends.
func (o *OIDC) LogoutURL(ctx context.Context, idToken, redirectTo string) string {
	if o.init(ctx) != nil || o.endSession == "" {
		return ""
	}
	u, err := url.Parse(o.endSession)
	if err != nil {
		return ""
	}
	q := u.Query()
	q.Set("client_id", o.ClientID)
	q.Set("post_logout_redirect_uri", redirectTo)
	if idToken != "" {
		q.Set("id_token_hint", idToken)
	}
	u.RawQuery = q.Encode()
	return u.String()
}
