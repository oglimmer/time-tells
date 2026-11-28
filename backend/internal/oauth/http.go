package oauth

import (
	"encoding/json"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
)

const maxForm = 64 << 10

// Routes mounts metadata, registration, authorize, token and revoke endpoints.
func (s *Server) Routes(r chi.Router) {
	// public endpoints MCP clients may call from a browser: CORS for any origin, no credentials
	open := func(method, path string, h http.HandlerFunc) {
		r.Method(method, path, cors(h))
		r.Method(http.MethodOptions, path, cors(h))
	}
	open(http.MethodGet, "/.well-known/oauth-authorization-server", s.asMetadata)
	open(http.MethodGet, "/.well-known/openid-configuration", s.asMetadata)
	open(http.MethodGet, "/.well-known/oauth-protected-resource", s.resourceMetadata)
	open(http.MethodGet, "/.well-known/oauth-protected-resource/mcp", s.resourceMetadata)
	open(http.MethodPost, "/oauth/register", s.register)
	open(http.MethodPost, "/oauth/token", s.token)
	open(http.MethodPost, "/oauth/revoke", s.revoke)
	r.Get("/oauth/authorize", s.authorize)
	r.Post("/oauth/authorize", s.authorize)
}

func cors(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, MCP-Protocol-Version")
			w.Header().Set("Access-Control-Max-Age", "86400")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h(w, r)
	}
}

func (s *Server) asMetadata(w http.ResponseWriter, _ *http.Request) {
	auth := []string{"none", "client_secret_post", "client_secret_basic"}
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         s.Issuer,
		"authorization_endpoint":                         s.Issuer + "/oauth/authorize",
		"token_endpoint":                                 s.Issuer + "/oauth/token",
		"registration_endpoint":                          s.Issuer + "/oauth/register",
		"revocation_endpoint":                            s.Issuer + "/oauth/revoke",
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          auth,
		"revocation_endpoint_auth_methods_supported":     auth,
		"scopes_supported":                               []string{Scope},
		"authorization_response_iss_parameter_supported": true,
	})
}

func (s *Server) resourceMetadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"resource":                 s.Resource(),
		"authorization_servers":    []string{s.Issuer},
		"scopes_supported":         []string{Scope},
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "Time Tells",
	})
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	// shortcut: open registration has no per-IP rate limit; add one if registrations get abused.
	w.Header().Set("Cache-Control", "no-store")
	var q RegisterRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxForm)).Decode(&q); err != nil {
		writeOAuthErr(w, oerr("invalid_client_metadata", "body must be a JSON client metadata document"))
		return
	}
	res, err := s.Register(r.Context(), q)
	if s.fail(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

// authClient identifies and authenticates the client via HTTP Basic or form fields.
func (s *Server) authClient(r *http.Request) (Client, error) {
	id, secret, basic := r.BasicAuth()
	if basic {
		id, _ = url.QueryUnescape(id) // RFC 6749 2.3.1: form-encoded before Basic
		secret, _ = url.QueryUnescape(secret)
	} else {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	c, err := s.client(r.Context(), id)
	if errors.Is(err, ErrNotFound) || (err == nil && !c.authenticate(secret)) {
		return c, oerr("invalid_client", "unknown client or bad credentials")
	}
	return c, err
}

func parseForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)
	if err := r.ParseForm(); err != nil {
		writeOAuthErr(w, oerr("invalid_request", "form-encoded body required"))
		return false
	}
	return true
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	if !parseForm(w, r) {
		return
	}
	cl, err := s.authClient(r)
	if s.fail(w, r, err) {
		return
	}
	f := r.PostForm
	gt := f.Get("grant_type")
	if gt != "authorization_code" && gt != "refresh_token" {
		writeOAuthErr(w, oerr("unsupported_grant_type", "grant_type must be authorization_code or refresh_token"))
		return
	}
	if !slices.Contains(cl.GrantTypes, gt) {
		writeOAuthErr(w, oerr("unauthorized_client", "client is not registered for "+gt))
		return
	}
	var res TokenResponse
	if gt == "authorization_code" {
		res, err = s.ExchangeCode(r.Context(), cl, f.Get("code"), f.Get("redirect_uri"), f.Get("code_verifier"), f.Get("resource"))
	} else {
		res, err = s.Refresh(r.Context(), cl, f.Get("refresh_token"))
	}
	if s.fail(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) revoke(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	cl, err := s.authClient(r)
	if err == nil {
		err = s.RevokeToken(r.Context(), cl, r.PostForm.Get("token"))
	}
	if s.fail(w, r, err) {
		return
	}
	w.WriteHeader(http.StatusOK)
}

// fail writes err as an OAuth error (or 500) and reports whether there was one.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) bool {
	var oe *Error
	switch {
	case err == nil:
		return false
	case errors.As(err, &oe):
		writeOAuthErr(w, oe)
	default:
		log.Printf("ERROR oauth %s %s: %v", r.Method, r.URL.Path, err)
		writeOAuthErr(w, oerr("server_error", "internal error"))
	}
	return true
}

func writeOAuthErr(w http.ResponseWriter, e *Error) {
	status := http.StatusBadRequest
	switch e.Code {
	case "invalid_client":
		status = http.StatusUnauthorized
	case "server_error":
		status = http.StatusInternalServerError
	}
	writeJSON(w, status, map[string]string{"error": e.Code, "error_description": e.Description})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// --- authorize + consent ---

func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	q := r.URL.Query()
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, maxForm)
		if err := r.ParseForm(); err != nil {
			page(w, http.StatusBadRequest, pageData{Error: "Invalid form."})
			return
		}
		q = r.PostForm
	}
	ar := authRequestFrom(q)
	// until client and redirect_uri are known good, errors are shown here and never redirected
	cl, err := s.client(r.Context(), ar.ClientID)
	if errors.Is(err, ErrNotFound) {
		page(w, http.StatusBadRequest, pageData{Error: "Unknown application (client_id)."})
		return
	} else if err != nil {
		log.Printf("ERROR oauth authorize: %v", err)
		page(w, http.StatusInternalServerError, pageData{Error: "Something went wrong, please try again."})
		return
	}
	if !slices.Contains(cl.RedirectURIs, ar.RedirectURI) {
		page(w, http.StatusBadRequest, pageData{Error: "The redirect_uri is not registered for this application."})
		return
	}
	if e := ar.validate(s.Resource()); e != nil {
		s.redirect(w, r, ar, url.Values{"error": {e.Code}, "error_description": {e.Description}})
		return
	}
	u, ok := s.CurrentUser(r)
	if !ok {
		if r.Method == http.MethodPost {
			page(w, http.StatusUnauthorized, pageData{Error: "Your session expired. Please start connecting again."})
			return
		}
		http.Redirect(w, r, s.Issuer+"/auth/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
		return
	}
	if r.Method == http.MethodGet {
		ru, _ := url.Parse(ar.RedirectURI)
		page(w, http.StatusOK, pageData{Client: cl.Name, Email: u.Email, Host: ru.Host, Req: ar,
			CSRF: s.CSRFToken(u.Sub, ar, time.Now().Add(consentTTL))})
		return
	}
	if !s.checkCSRF(q.Get("csrf"), u.Sub, ar) {
		page(w, http.StatusForbidden, pageData{Error: "This consent form expired. Please start connecting again."})
		return
	}
	if q.Get("action") != "allow" {
		s.redirect(w, r, ar, url.Values{"error": {"access_denied"}, "error_description": {"the user declined"}})
		return
	}
	code, err := s.IssueCode(r.Context(), ar, u)
	if err != nil {
		log.Printf("ERROR oauth issue code: %v", err)
		s.redirect(w, r, ar, url.Values{"error": {"server_error"}})
		return
	}
	s.redirect(w, r, ar, url.Values{"code": {code}})
}

// redirect sends the authorization response to the (already validated) redirect_uri, with state and iss (RFC 9207).
func (s *Server) redirect(w http.ResponseWriter, r *http.Request, ar AuthRequest, v url.Values) {
	u, _ := url.Parse(ar.RedirectURI)
	q := u.Query()
	for k, vals := range v {
		q[k] = vals
	}
	if ar.State != "" {
		q.Set("state", ar.State)
	}
	q.Set("iss", s.Issuer)
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

type pageData struct {
	Error, Client, Email, Host, CSRF string
	Req                              AuthRequest
}

func page(w http.ResponseWriter, status int, d pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := consentTmpl.Execute(w, d); err != nil {
		log.Printf("ERROR oauth consent template: %v", err)
	}
}

var consentTmpl = template.Must(template.New("consent").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Connect to Time Tells</title>
<style>
:root{--bg:#f7f4ee;--card:#fffdf9;--ink:#2b2a27;--muted:#6f6a61;--line:#e4ddd0;--accent:#2f5d46;--on-accent:#fff}
@media (prefers-color-scheme:dark){:root{--bg:#1b1a18;--card:#242320;--ink:#ece7dc;--muted:#a39d91;--line:#3a3833;--accent:#6fae8c;--on-accent:#10241a}}
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:grid;place-items:center;background:var(--bg);color:var(--ink);font:16px/1.5 system-ui,-apple-system,"Segoe UI",sans-serif;padding:16px}
main{max-width:440px;width:100%;background:var(--card);border:1px solid var(--line);border-radius:12px;padding:28px}
h1{font-family:Georgia,"Times New Roman",serif;font-weight:normal;font-size:1.6rem;margin:0 0 16px}
p{margin:0 0 12px}.muted{color:var(--muted);font-size:.92rem}
.actions{display:flex;gap:12px;margin-top:24px}
button{flex:1;font:inherit;padding:10px 14px;border-radius:8px;cursor:pointer;border:1px solid var(--line);background:transparent;color:var(--ink)}
button.allow{background:var(--accent);border-color:var(--accent);color:var(--on-accent)}
button:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
</style></head><body><main>
{{if .Error}}<h1>Can't connect</h1><p>{{.Error}}</p>
{{else}}<h1>Connect to Time Tells</h1>
<p><strong>{{if .Client}}{{.Client}}{{else}}An unnamed application{{end}}</strong> wants to read and change your timelines on Time Tells.</p>
<p class="muted">Signed in as {{.Email}}</p>
<p class="muted">After you allow it, you will be sent to <strong>{{.Host}}</strong>.</p>
<form method="post" action="/oauth/authorize">
{{with .Req}}<input type="hidden" name="response_type" value="{{.ResponseType}}">
<input type="hidden" name="client_id" value="{{.ClientID}}">
<input type="hidden" name="redirect_uri" value="{{.RedirectURI}}">
<input type="hidden" name="state" value="{{.State}}">
<input type="hidden" name="code_challenge" value="{{.CodeChallenge}}">
<input type="hidden" name="code_challenge_method" value="{{.CodeChallengeMethod}}">
<input type="hidden" name="scope" value="{{.Scope}}">
<input type="hidden" name="resource" value="{{.Resource}}">{{end}}
<input type="hidden" name="csrf" value="{{.CSRF}}">
<div class="actions"><button type="submit" name="action" value="cancel">Cancel</button>
<button type="submit" name="action" value="allow" class="allow">Allow</button></div>
</form>{{end}}
</main></body></html>`))
