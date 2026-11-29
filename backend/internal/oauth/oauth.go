// Package oauth is the app's own OAuth 2.1 authorization server (with dynamic client
// registration) so MCP clients such as claude.ai can act on a user's timelines.
package oauth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"time-tells/backend/internal/auth"
)

const (
	Scope      = "timelines"
	CodeTTL    = 10 * time.Minute
	AccessTTL  = time.Hour
	RefreshTTL = 30 * 24 * time.Hour
	consentTTL = 30 * time.Minute
	// refreshGrace lets a client's parallel requests refresh with the same token without tripping reuse detection.
	refreshGrace = 30 * time.Second
)

type Server struct {
	DB     *pgxpool.Pool
	Issuer string // APP_URL, no trailing slash
	Secret []byte // HMAC key for consent CSRF tokens
	// CurrentUser returns the browser user from the session cookie, if logged in.
	CurrentUser func(*http.Request) (auth.User, bool)
	// Allowed reports whether the grant's email may still use the app (ALLOWED_EMAILS); nil allows all.
	Allowed func(email string) bool
}

// Resource is the canonical URI of the MCP server (RFC 8707 audience).
func (s *Server) Resource() string { return s.Issuer + "/mcp" }

var (
	ErrNotFound     = errors.New("not found")
	ErrInvalidToken = errors.New("invalid or expired access token")
)

// Error is an RFC 6749 error response.
type Error struct{ Code, Description string }

func (e *Error) Error() string { return e.Code + ": " + e.Description }

func oerr(code, desc string) *Error { return &Error{code, desc} }

// newToken returns 32 random bytes base64url-encoded and its storage hash.
func newToken() (raw, hash string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, hashToken(raw)
}

func hashToken(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

// --- clients (RFC 7591) ---

type Client struct {
	ID, Name, AuthMethod     string
	RedirectURIs, GrantTypes []string
	SecretHash               *string
}

type RegisterRequest struct {
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

type RegisterResponse struct {
	ClientID                string   `json:"client_id"`
	ClientIDIssuedAt        int64    `json:"client_id_issued_at"`
	ClientSecret            string   `json:"client_secret,omitempty"`
	ClientSecretExpiresAt   *int64   `json:"client_secret_expires_at,omitempty"`
	ClientName              string   `json:"client_name,omitempty"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	Scope                   string   `json:"scope"`
}

// validRedirectURI allows https URLs and http loopback URLs (any port), never fragments.
func validRedirectURI(s string) bool {
	if len(s) > 2000 || strings.Contains(s, "#") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil || u.Host == "" || u.Opaque != "" {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		h := u.Hostname()
		return h == "localhost" || h == "127.0.0.1" || h == "::1"
	}
	return false
}

func onlyFrom(vals, allowed []string) bool {
	for _, v := range vals {
		if !slices.Contains(allowed, v) {
			return false
		}
	}
	return true
}

// validate checks the metadata and fills defaults.
func (q *RegisterRequest) validate() *Error {
	if len(q.ClientName) > 200 {
		return oerr("invalid_client_metadata", "client_name too long (max 200)")
	}
	if len(q.RedirectURIs) == 0 || len(q.RedirectURIs) > 10 {
		return oerr("invalid_redirect_uri", "1 to 10 redirect_uris are required")
	}
	for _, u := range q.RedirectURIs {
		if !validRedirectURI(u) {
			return oerr("invalid_redirect_uri", "redirect_uris must be https or http loopback URLs without fragment: "+u)
		}
	}
	if len(q.GrantTypes) == 0 {
		q.GrantTypes = []string{"authorization_code", "refresh_token"}
	}
	if len(q.GrantTypes) > 2 || !onlyFrom(q.GrantTypes, []string{"authorization_code", "refresh_token"}) {
		return oerr("invalid_client_metadata", "grant_types may only contain authorization_code and refresh_token")
	}
	if len(q.ResponseTypes) == 0 {
		q.ResponseTypes = []string{"code"}
	}
	if len(q.ResponseTypes) > 1 || !onlyFrom(q.ResponseTypes, []string{"code"}) {
		return oerr("invalid_client_metadata", "response_types may only contain code")
	}
	if q.TokenEndpointAuthMethod == "" {
		q.TokenEndpointAuthMethod = "none"
	}
	if !slices.Contains([]string{"none", "client_secret_post", "client_secret_basic"}, q.TokenEndpointAuthMethod) {
		return oerr("invalid_client_metadata", "unsupported token_endpoint_auth_method")
	}
	return nil
}

func (s *Server) Register(ctx context.Context, q RegisterRequest) (RegisterResponse, error) {
	if e := q.validate(); e != nil {
		return RegisterResponse{}, e
	}
	id, _ := newToken()
	id = id[:22] // 16 bytes of entropy are plenty for a public identifier
	res := RegisterResponse{ClientID: id, ClientIDIssuedAt: time.Now().Unix(), ClientName: q.ClientName,
		RedirectURIs: q.RedirectURIs, GrantTypes: q.GrantTypes, ResponseTypes: q.ResponseTypes,
		TokenEndpointAuthMethod: q.TokenEndpointAuthMethod, Scope: Scope}
	var secretHash *string
	if q.TokenEndpointAuthMethod != "none" {
		raw, h := newToken()
		res.ClientSecret, secretHash = raw, &h
		res.ClientSecretExpiresAt = new(int64) // 0 = never
	}
	_, err := s.DB.Exec(ctx, `INSERT INTO oauth_clients (id, secret_hash, client_name, redirect_uris, grant_types, auth_method)
		VALUES ($1, $2, $3, $4, $5, $6)`, id, secretHash, q.ClientName, q.RedirectURIs, q.GrantTypes, q.TokenEndpointAuthMethod)
	return res, err
}

func (s *Server) client(ctx context.Context, id string) (Client, error) {
	var c Client
	err := s.DB.QueryRow(ctx, `SELECT id, client_name, auth_method, redirect_uris, grant_types, secret_hash
		FROM oauth_clients WHERE id = $1`, id).Scan(&c.ID, &c.Name, &c.AuthMethod, &c.RedirectURIs, &c.GrantTypes, &c.SecretHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// authenticate checks the client secret; public clients (no secret) always pass.
func (c Client) authenticate(secret string) bool {
	if c.SecretHash == nil {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(hashToken(secret)), []byte(*c.SecretHash)) == 1
}

// --- authorization ---

// AuthRequest holds the authorize parameters that must survive the consent round-trip.
type AuthRequest struct {
	ResponseType, ClientID, RedirectURI, State, CodeChallenge, CodeChallengeMethod, Scope, Resource string
}

func authRequestFrom(v url.Values) AuthRequest {
	return AuthRequest{ResponseType: v.Get("response_type"), ClientID: v.Get("client_id"), RedirectURI: v.Get("redirect_uri"),
		State: v.Get("state"), CodeChallenge: v.Get("code_challenge"), CodeChallengeMethod: v.Get("code_challenge_method"),
		Scope: v.Get("scope"), Resource: v.Get("resource")}
}

// validate checks everything except client and redirect_uri (those must be checked before any redirect).
func (ar AuthRequest) validate(resource string) *Error {
	switch {
	case ar.ResponseType != "code":
		return oerr("unsupported_response_type", "response_type must be code")
	case ar.CodeChallengeMethod != "S256":
		return oerr("invalid_request", "PKCE with code_challenge_method=S256 is required")
	case len(ar.CodeChallenge) < 43 || len(ar.CodeChallenge) > 128:
		return oerr("invalid_request", "invalid code_challenge")
	case ar.Resource != "" && !sameResource(ar.Resource, resource):
		return oerr("invalid_target", "resource must be "+resource)
	case len(ar.State) > 1000:
		return oerr("invalid_request", "state too long")
	}
	return nil
}

// sameResource tolerates scheme/host case and a trailing slash (MCP spec guidance).
func sameResource(got, want string) bool {
	return strings.EqualFold(strings.TrimSuffix(got, "/"), want)
}

// CSRFToken binds the consent form to the user and the exact request parameters.
func (s *Server) CSRFToken(sub string, ar AuthRequest, exp time.Time) string {
	e := strconv.FormatInt(exp.Unix(), 10)
	m := hmac.New(sha256.New, s.Secret)
	fmt.Fprintf(m, "oauth-consent\x00%s\x00%q\x00%s", sub, ar, e)
	return e + "." + hex.EncodeToString(m.Sum(nil))
}

func (s *Server) checkCSRF(tok, sub string, ar AuthRequest) bool {
	e, _, _ := strings.Cut(tok, ".")
	n, err := strconv.ParseInt(e, 10, 64)
	if err != nil || time.Now().Unix() > n {
		return false
	}
	return hmac.Equal([]byte(tok), []byte(s.CSRFToken(sub, ar, time.Unix(n, 0))))
}

// IssueCode records the user's consent as a grant and returns a single-use authorization code.
func (s *Server) IssueCode(ctx context.Context, ar AuthRequest, u auth.User) (string, error) {
	raw, hash := newToken()
	_, err := s.DB.Exec(ctx, `WITH g AS (
			INSERT INTO oauth_grants (client_id, user_sub, user_name, user_email, scope, resource)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id)
		INSERT INTO oauth_codes (hash, grant_id, redirect_uri, code_challenge, expires_at)
		SELECT $7, id, $8, $9, $10 FROM g`,
		ar.ClientID, u.Sub, u.Name, u.Email, Scope, s.Resource(), hash, ar.RedirectURI, ar.CodeChallenge, time.Now().Add(CodeTTL))
	return raw, err
}

// --- tokens ---

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope"`
}

func verifyPKCE(verifier, challenge string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	h := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(h[:])), []byte(challenge)) == 1
}

type codeRow struct {
	GrantID, ClientID, RedirectURI, Challenge string
	ExpiresAt                                 time.Time
	Used, GrantRevoked                        bool
}

func checkCode(c codeRow, now time.Time, clientID, redirectURI, verifier, resource, want string) *Error {
	switch {
	case c.Used, c.GrantRevoked:
		return oerr("invalid_grant", "authorization code already used")
	case !now.Before(c.ExpiresAt):
		return oerr("invalid_grant", "authorization code expired")
	case c.ClientID != clientID:
		return oerr("invalid_grant", "authorization code was issued to another client")
	case c.RedirectURI != redirectURI:
		return oerr("invalid_grant", "redirect_uri does not match")
	case !verifyPKCE(verifier, c.Challenge):
		return oerr("invalid_grant", "PKCE verification failed")
	case resource != "" && !sameResource(resource, want):
		return oerr("invalid_target", "resource must be "+want)
	}
	return nil
}

func (s *Server) ExchangeCode(ctx context.Context, cl Client, code, redirectURI, verifier, resource string) (TokenResponse, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return TokenResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var c codeRow
	err = tx.QueryRow(ctx, `SELECT c.grant_id::text, g.client_id, c.redirect_uri, c.code_challenge, c.expires_at,
			c.used_at IS NOT NULL, g.revoked_at IS NOT NULL
		FROM oauth_codes c JOIN oauth_grants g ON g.id = c.grant_id WHERE c.hash = $1 FOR UPDATE OF c`, hashToken(code)).
		Scan(&c.GrantID, &c.ClientID, &c.RedirectURI, &c.Challenge, &c.ExpiresAt, &c.Used, &c.GrantRevoked)
	if errors.Is(err, pgx.ErrNoRows) {
		return TokenResponse{}, oerr("invalid_grant", "unknown authorization code")
	} else if err != nil {
		return TokenResponse{}, err
	}
	if c.Used && c.ClientID == cl.ID {
		// replayed code: someone else may have it, so kill everything issued from it (RFC 9700 4.4.1)
		if _, err := revokeGrant(ctx, tx, c.GrantID, ""); err != nil {
			return TokenResponse{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return TokenResponse{}, err
		}
		log.Printf("WARN oauth: authorization code reuse, grant %s revoked", c.GrantID)
	}
	if e := checkCode(c, time.Now(), cl.ID, redirectURI, verifier, resource, s.Resource()); e != nil {
		return TokenResponse{}, e
	}
	if _, err := tx.Exec(ctx, `UPDATE oauth_codes SET used_at = now() WHERE hash = $1`, hashToken(code)); err != nil {
		return TokenResponse{}, err
	}
	res, err := issueTokens(ctx, tx, cl, c.GrantID)
	if err != nil {
		return res, err
	}
	return res, tx.Commit(ctx)
}

type refreshRow struct {
	GrantID, ClientID string
	ExpiresAt         time.Time
	UsedAt            *time.Time
	Revoked           bool
}

// checkRefresh reports reuse=true when an already rotated refresh token comes back.
func checkRefresh(t refreshRow, now time.Time, clientID string) (reuse bool, e *Error) {
	switch {
	case t.ClientID != clientID:
		return false, oerr("invalid_grant", "refresh token was issued to another client")
	case t.Revoked:
		return false, oerr("invalid_grant", "refresh token revoked")
	case t.UsedAt != nil && now.Sub(*t.UsedAt) > refreshGrace:
		return true, oerr("invalid_grant", "refresh token already used")
	case !now.Before(t.ExpiresAt):
		return false, oerr("invalid_grant", "refresh token expired")
	}
	return false, nil
}

// Refresh rotates the refresh token; replaying an old one revokes the whole grant.
func (s *Server) Refresh(ctx context.Context, cl Client, raw string) (TokenResponse, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return TokenResponse{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var t refreshRow
	err = tx.QueryRow(ctx, `SELECT t.grant_id::text, g.client_id, t.expires_at, t.used_at,
			t.revoked_at IS NOT NULL OR g.revoked_at IS NOT NULL
		FROM oauth_tokens t JOIN oauth_grants g ON g.id = t.grant_id
		WHERE t.hash = $1 AND t.kind = 'refresh' FOR UPDATE OF t`, hashToken(raw)).
		Scan(&t.GrantID, &t.ClientID, &t.ExpiresAt, &t.UsedAt, &t.Revoked)
	if errors.Is(err, pgx.ErrNoRows) {
		return TokenResponse{}, oerr("invalid_grant", "unknown refresh token")
	} else if err != nil {
		return TokenResponse{}, err
	}
	reuse, e := checkRefresh(t, time.Now(), cl.ID)
	if reuse {
		if _, err := revokeGrant(ctx, tx, t.GrantID, ""); err != nil {
			return TokenResponse{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return TokenResponse{}, err
		}
		log.Printf("WARN oauth: refresh token reuse, grant %s revoked", t.GrantID)
	}
	if e != nil {
		return TokenResponse{}, e
	}
	if _, err := tx.Exec(ctx, `UPDATE oauth_tokens SET used_at = COALESCE(used_at, now()) WHERE hash = $1`, hashToken(raw)); err != nil {
		return TokenResponse{}, err
	}
	res, err := issueTokens(ctx, tx, cl, t.GrantID)
	if err != nil {
		return res, err
	}
	return res, tx.Commit(ctx)
}

func issueTokens(ctx context.Context, tx pgx.Tx, cl Client, grantID string) (TokenResponse, error) {
	res := TokenResponse{TokenType: "Bearer", ExpiresIn: int(AccessTTL.Seconds()), Scope: Scope}
	access, ah := newToken()
	res.AccessToken = access
	if _, err := tx.Exec(ctx, `INSERT INTO oauth_tokens (hash, kind, grant_id, expires_at) VALUES ($1, 'access', $2, $3)`,
		ah, grantID, time.Now().Add(AccessTTL)); err != nil {
		return res, err
	}
	if slices.Contains(cl.GrantTypes, "refresh_token") {
		refresh, rh := newToken()
		res.RefreshToken = refresh
		if _, err := tx.Exec(ctx, `INSERT INTO oauth_tokens (hash, kind, grant_id, expires_at) VALUES ($1, 'refresh', $2, $3)`,
			rh, grantID, time.Now().Add(RefreshTTL)); err != nil {
			return res, err
		}
	}
	return res, nil
}

type execer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// revokeGrant revokes a grant and all its tokens; sub != "" restricts it to that owner.
func revokeGrant(ctx context.Context, q execer, grantID, sub string) (bool, error) {
	var n int
	err := q.QueryRow(ctx, `WITH g AS (
			UPDATE oauth_grants SET revoked_at = now()
			WHERE id::text = $1 AND ($2 = '' OR user_sub = $2) AND revoked_at IS NULL RETURNING id),
		t AS (UPDATE oauth_tokens SET revoked_at = now() WHERE grant_id IN (SELECT id FROM g) AND revoked_at IS NULL)
		SELECT count(*) FROM g`, grantID, sub).Scan(&n)
	return n > 0, err
}

// RevokeToken implements RFC 7009: unknown or foreign tokens are silently ignored.
func (s *Server) RevokeToken(ctx context.Context, cl Client, raw string) error {
	var grantID, kind, clientID string
	err := s.DB.QueryRow(ctx, `SELECT t.grant_id::text, t.kind, g.client_id FROM oauth_tokens t
		JOIN oauth_grants g ON g.id = t.grant_id WHERE t.hash = $1`, hashToken(raw)).Scan(&grantID, &kind, &clientID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && clientID != cl.ID) {
		return nil
	} else if err != nil {
		return err
	}
	if kind == "refresh" {
		_, err = revokeGrant(ctx, s.DB, grantID, "")
		return err
	}
	_, err = s.DB.Exec(ctx, `UPDATE oauth_tokens SET revoked_at = now() WHERE hash = $1 AND revoked_at IS NULL`, hashToken(raw))
	return err
}

// VerifyAccessToken returns the user a valid, unexpired, unrevoked access token belongs to.
func (s *Server) VerifyAccessToken(ctx context.Context, token string) (auth.User, error) {
	var u auth.User
	var grantID, resource string
	var lastUsed *time.Time
	err := s.DB.QueryRow(ctx, `SELECT g.id::text, g.user_sub, g.user_name, g.user_email, g.resource, g.last_used_at
		FROM oauth_tokens t JOIN oauth_grants g ON g.id = t.grant_id
		WHERE t.hash = $1 AND t.kind = 'access' AND t.revoked_at IS NULL AND g.revoked_at IS NULL AND t.expires_at > now()`,
		hashToken(token)).Scan(&grantID, &u.Sub, &u.Name, &u.Email, &resource, &lastUsed)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, ErrInvalidToken
	} else if err != nil {
		return auth.User{}, err
	}
	if resource != s.Resource() { // audience check (RFC 8707)
		return auth.User{}, ErrInvalidToken
	}
	if s.Allowed != nil && !s.Allowed(u.Email) {
		return auth.User{}, ErrInvalidToken
	}
	if lastUsed == nil || time.Since(*lastUsed) > time.Minute {
		if _, err := s.DB.Exec(ctx, `UPDATE oauth_grants SET last_used_at = now() WHERE id::text = $1`, grantID); err != nil {
			log.Printf("WARN oauth: update last_used_at: %v", err)
		}
	}
	return u, nil
}

// --- connections (admin UI) ---

type Connection struct {
	ID         string     `json:"id"`
	ClientName string     `json:"clientName"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

// Connections lists the user's live grants (ones with at least one usable token).
func (s *Server) Connections(ctx context.Context, sub string) ([]Connection, error) {
	rows, err := s.DB.Query(ctx, `SELECT g.id::text, c.client_name, g.created_at, g.last_used_at
		FROM oauth_grants g JOIN oauth_clients c ON c.id = g.client_id
		WHERE g.user_sub = $1 AND g.revoked_at IS NULL AND EXISTS (
			SELECT 1 FROM oauth_tokens t WHERE t.grant_id = g.id AND t.revoked_at IS NULL AND t.expires_at > now())
		ORDER BY g.created_at DESC`, sub)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Connection, error) {
		var c Connection
		return c, r.Scan(&c.ID, &c.ClientName, &c.CreatedAt, &c.LastUsedAt)
	})
	if list == nil {
		list = []Connection{}
	}
	return list, err
}

func (s *Server) DeleteConnection(ctx context.Context, sub, id string) error {
	ok, err := revokeGrant(ctx, s.DB, id, sub)
	if err == nil && !ok {
		return ErrNotFound
	}
	return err
}

// DeleteUser removes every grant of sub (codes and tokens cascade), so all MCP access ends at once.
func (s *Server) DeleteUser(ctx context.Context, sub string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM oauth_grants WHERE user_sub = $1`, sub)
	return err
}

// Cleanup drops codes and tokens expired for more than a day, and grants left without any.
func (s *Server) Cleanup(ctx context.Context) error {
	_, err := s.DB.Exec(ctx, `
		DELETE FROM oauth_codes WHERE expires_at < now() - interval '1 day';
		DELETE FROM oauth_tokens WHERE expires_at < now() - interval '1 day';
		DELETE FROM oauth_grants g WHERE g.created_at < now() - interval '1 day'
			AND NOT EXISTS (SELECT 1 FROM oauth_codes c WHERE c.grant_id = g.id)
			AND NOT EXISTS (SELECT 1 FROM oauth_tokens t WHERE t.grant_id = g.id);`)
	return err
}

// RunCleanup runs Cleanup now and then hourly until ctx ends.
// shortcut: registered clients are never deleted (open DCR can accumulate rows); prune unused ones if that grows.
func (s *Server) RunCleanup(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := s.Cleanup(ctx); err != nil && ctx.Err() == nil {
			log.Printf("WARN oauth cleanup: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
