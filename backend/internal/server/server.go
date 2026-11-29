package server

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"time-tells/backend/internal/auth"
	"time-tells/backend/internal/config"
	"time-tells/backend/internal/fetch"
	"time-tells/backend/internal/oauth"
	"time-tells/backend/internal/timeline"
)

const (
	sessionCookie = "tt_session"
	oidcCookie    = "tt_oidc"
	idTokenCookie = "tt_idt" // id_token_hint for the provider logout
	maxJSONBody   = 1 << 20
	MaxImageBody  = timeline.MaxImageBytes
)

type App struct {
	Cfg      config.Config
	Store    *timeline.Store
	Sessions auth.Sessions
	OIDC     *auth.OIDC
	Fetch    *fetch.Fetcher
	MCP      http.Handler // served at /mcp when set
	OAuth    *oauth.Server
}

type ctxKey struct{}

func (a *App) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	r.Get("/auth/login", a.login)
	r.Get("/auth/callback", a.callback)
	r.Post("/auth/logout", a.logout)
	a.OAuth.Routes(r)

	r.Route("/api", func(r chi.Router) {
		r.Get("/public/timelines", a.publicList)
		r.Get("/public/timelines/{slug}", a.publicGet)
		// each request holds a whole image (up to 10 MB, ~2 copies) in memory: cap parallel ones so the pod is not OOM-killed
		r.With(middleware.ThrottleBacklog(4, 50, 30*time.Second)).Get("/images/{id}", a.image)

		r.Group(func(r chi.Router) {
			r.Use(a.requireSession)
			r.Get("/me", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, user(r)) })
			r.Delete("/me", a.deleteAccount)
			r.Route("/admin", func(r chi.Router) {
				r.Get("/timelines", a.adminList)
				r.Post("/timelines", a.createTimeline)
				r.Get("/timelines/{id}", a.getTimeline)
				r.Put("/timelines/{id}", a.updateTimeline)
				r.Delete("/timelines/{id}", a.deleteTimeline)
				r.Post("/timelines/{id}/events", a.createEvent)
				r.Put("/events/{id}", a.updateEvent)
				r.Delete("/events/{id}", a.deleteEvent)
				r.Post("/images", a.uploadImage)
				r.Post("/images/from-url", a.imageFromURL)
				r.Get("/connections", a.listConnections)
				r.Delete("/connections/{id}", a.deleteConnection)
			})
		})
	})

	if a.MCP != nil {
		r.Handle("/mcp", a.MCP)
	}

	r.NotFound(a.notFound())
	return r
}

// notFound serves the SPA (with index.html fallback) when STATIC_DIR is set; API paths get JSON 404.
func (a *App) notFound() http.HandlerFunc {
	dir := a.Cfg.StaticDir
	files := http.FileServer(http.Dir(dir))
	return func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if dir == "" || p == "/api" || p == "/auth" || strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/auth/") {
			writeErr(w, http.StatusNotFound, "not found")
			return
		}
		if f, err := http.Dir(dir).Open(p); err == nil {
			st, err := f.Stat()
			f.Close()
			if err == nil && !st.IsDir() {
				files.ServeHTTP(w, r)
				return
			}
		}
		http.ServeFile(w, r, filepath.Join(dir, "index.html"))
	}
}

// --- auth ---

func randomToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (a *App) cookie(name, value string, maxAge int, path string) *http.Cookie {
	return &http.Cookie{Name: name, Value: value, Path: path, MaxAge: maxAge, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: a.Cfg.SecureCookies()}
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	state, nonce := randomToken(), randomToken()
	u, err := a.OIDC.AuthURL(r.Context(), state, nonce)
	if err != nil {
		serverErr(w, r, err, "login provider unavailable")
		return
	}
	next := base64.RawURLEncoding.EncodeToString([]byte(safeNext(r.URL.Query().Get("next"))))
	http.SetCookie(w, a.cookie(oidcCookie, state+"."+nonce+"."+next, 600, "/auth"))
	http.Redirect(w, r, u, http.StatusFound)
}

// safeNext only allows a same-origin relative path (open-redirect guard), default /create.
func safeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") ||
		strings.ContainsAny(next, "\\\r\n\t") || len(next) > 4000 {
		return "/create"
	}
	return next
}

func (a *App) callback(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(oidcCookie)
	http.SetCookie(w, a.cookie(oidcCookie, "", -1, "/auth"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "login expired, please try again")
		return
	}
	parts := append(strings.SplitN(c.Value, ".", 3), "", "")
	state, nonce := parts[0], parts[1]
	nextRaw, _ := base64.RawURLEncoding.DecodeString(parts[2])
	if state == "" || r.URL.Query().Get("state") != state {
		writeErr(w, http.StatusBadRequest, "invalid login state")
		return
	}
	u, err := a.OIDC.Exchange(r.Context(), r.URL.Query().Get("code"), nonce)
	if err != nil {
		log.Printf("WARN login failed: %v", err)
		writeErr(w, http.StatusUnauthorized, "login failed")
		return
	}
	if !a.Cfg.LoginAllowed(u.Email, u.EmailVerified) {
		log.Printf("WARN login refused for %q (email_verified=%v)", u.Email, u.EmailVerified)
		http.Error(w, "This account may not create timelines here.", http.StatusForbidden)
		return
	}
	tok, err := a.Sessions.Sign(u)
	if err != nil {
		serverErr(w, r, err, "login failed")
		return
	}
	http.SetCookie(w, a.cookie(sessionCookie, tok, int(auth.SessionTTL.Seconds()), "/"))
	http.SetCookie(w, a.cookie(idTokenCookie, u.IDToken, int(auth.SessionTTL.Seconds()), "/"))
	http.Redirect(w, r, a.Cfg.AppURL+safeNext(string(nextRaw)), http.StatusFound)
}

// SessionUser returns the user of a valid session cookie whose email is still allowed
// (ALLOWED_EMAILS is checked on every request, so removing someone takes effect at once).
// Verified is true: a list in place at login already required email_verified.
func (a *App) SessionUser(r *http.Request) (auth.User, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return auth.User{}, false
	}
	u, err := a.Sessions.Verify(c.Value)
	return u, err == nil && a.Cfg.LoginAllowed(u.Email, true)
}

func (a *App) listConnections(w http.ResponseWriter, r *http.Request) {
	list, err := a.OAuth.Connections(r.Context(), user(r).Sub)
	respond(w, r, http.StatusOK, list, err)
}

func (a *App) deleteConnection(w http.ResponseWriter, r *http.Request) {
	err := a.OAuth.DeleteConnection(r.Context(), user(r).Sub, chi.URLParam(r, "id"))
	if errors.Is(err, oauth.ErrNotFound) {
		err = timeline.ErrNotFound
	}
	respond(w, r, http.StatusNoContent, nil, err)
}

// logout ends the local session and returns the provider logout URL (empty when there is none);
// the browser goes there so the provider session ends too.
func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	var idToken string
	if c, err := r.Cookie(idTokenCookie); err == nil {
		idToken = c.Value
	}
	http.SetCookie(w, a.cookie(sessionCookie, "", -1, "/"))
	http.SetCookie(w, a.cookie(idTokenCookie, "", -1, "/"))
	writeJSON(w, http.StatusOK, map[string]string{"url": a.OIDC.LogoutURL(r.Context(), idToken, a.Cfg.AppURL+"/")})
}

// deleteAccount erases all data of the user and logs them out. Access is revoked first so a
// partial failure never leaves MCP clients able to write; a retry finishes the rest.
// The login itself lives at the OIDC provider; with no data left here the account is gone.
func (a *App) deleteAccount(w http.ResponseWriter, r *http.Request) {
	sub := user(r).Sub
	if err := a.OAuth.DeleteUser(r.Context(), sub); err != nil {
		serverErr(w, r, err, "account could not be deleted")
		return
	}
	if err := a.Store.DeleteOwner(r.Context(), sub); err != nil {
		serverErr(w, r, err, "account could not be deleted")
		return
	}
	log.Printf("INFO account deleted for sub %q", sub)
	a.logout(w, r)
}

func (a *App) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := a.SessionUser(r)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "not logged in")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	})
}

func user(r *http.Request) auth.User { return r.Context().Value(ctxKey{}).(auth.User) }

// --- public ---

func (a *App) publicList(w http.ResponseWriter, r *http.Request) {
	list, err := a.Store.List(r.Context(), "")
	respond(w, r, http.StatusOK, list, err)
}

func (a *App) publicGet(w http.ResponseWriter, r *http.Request) {
	d, err := a.Store.GetBySlug(r.Context(), chi.URLParam(r, "slug"))
	respond(w, r, http.StatusOK, d, err)
}

func (a *App) image(w http.ResponseWriter, r *http.Request) {
	ct, data, err := a.Store.Image(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		respond(w, r, 0, nil, err)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

// --- admin ---

func (a *App) adminList(w http.ResponseWriter, r *http.Request) {
	list, err := a.Store.List(r.Context(), user(r).Sub)
	respond(w, r, http.StatusOK, list, err)
}

func (a *App) createTimeline(w http.ResponseWriter, r *http.Request) {
	var in timeline.TimelineInput
	if decodeJSON(w, r, &in) {
		t, err := a.Store.Create(r.Context(), user(r).Sub, user(r).Name, in)
		respond(w, r, http.StatusCreated, t, err)
	}
}

func (a *App) getTimeline(w http.ResponseWriter, r *http.Request) {
	d, err := a.Store.GetOwned(r.Context(), user(r).Sub, chi.URLParam(r, "id"))
	respond(w, r, http.StatusOK, d, err)
}

func (a *App) updateTimeline(w http.ResponseWriter, r *http.Request) {
	var in timeline.TimelineInput
	if decodeJSON(w, r, &in) {
		t, err := a.Store.Update(r.Context(), user(r).Sub, user(r).Name, chi.URLParam(r, "id"), in)
		respond(w, r, http.StatusOK, t, err)
	}
}

func (a *App) deleteTimeline(w http.ResponseWriter, r *http.Request) {
	err := a.Store.Delete(r.Context(), user(r).Sub, chi.URLParam(r, "id"))
	respond(w, r, http.StatusNoContent, nil, err)
}

func (a *App) createEvent(w http.ResponseWriter, r *http.Request) {
	var in timeline.EventInput
	if decodeJSON(w, r, &in) {
		e, err := a.Store.CreateEvent(r.Context(), user(r).Sub, chi.URLParam(r, "id"), in)
		respond(w, r, http.StatusCreated, e, err)
	}
}

func (a *App) updateEvent(w http.ResponseWriter, r *http.Request) {
	var in timeline.EventInput
	if decodeJSON(w, r, &in) {
		e, err := a.Store.UpdateEvent(r.Context(), user(r).Sub, chi.URLParam(r, "id"), in)
		respond(w, r, http.StatusOK, e, err)
	}
}

func (a *App) deleteEvent(w http.ResponseWriter, r *http.Request) {
	err := a.Store.DeleteEvent(r.Context(), user(r).Sub, chi.URLParam(r, "id"))
	respond(w, r, http.StatusNoContent, nil, err)
}

func (a *App) uploadImage(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxImageBody)
	f, _, err := r.FormFile("file")
	if err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			writeErr(w, http.StatusRequestEntityTooLarge, "image too large (max 10 MB)")
		} else {
			writeErr(w, http.StatusBadRequest, "multipart field 'file' is required")
		}
		return
	}
	defer f.Close()
	if r.MultipartForm != nil {
		defer func() { _ = r.MultipartForm.RemoveAll() }()
	}
	data, err := io.ReadAll(f)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "could not read file")
		return
	}
	a.saveImage(w, r, data)
}

func (a *App) imageFromURL(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL string `json:"url"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	data, err := a.Fetch.Get(r.Context(), strings.TrimSpace(in.URL))
	switch {
	case err == nil:
		a.saveImage(w, r, data)
	case errors.Is(err, fetch.ErrTooLarge):
		writeErr(w, http.StatusRequestEntityTooLarge, "image too large (max 10 MB)")
	case errors.Is(err, fetch.ErrBadURL):
		writeErr(w, http.StatusBadRequest, fetch.ErrBadURL.Error())
	case errors.Is(err, fetch.ErrBlocked):
		writeErr(w, http.StatusBadRequest, fetch.ErrBlocked.Error())
	default:
		log.Printf("WARN [%s] image from url: %v", middleware.GetReqID(r.Context()), err)
		writeErr(w, http.StatusBadGateway, fetch.ErrUpstream.Error())
	}
}

func (a *App) saveImage(w http.ResponseWriter, r *http.Request, data []byte) {
	id, err := a.Store.SaveUpload(r.Context(), user(r).Sub, data)
	respond(w, r, http.StatusCreated, map[string]string{"id": id}, err)
}

// --- helpers ---

// decodeJSON requires a JSON content type (cheap CSRF guard) and caps the body size.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		writeErr(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBody)).Decode(dst); err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			writeErr(w, http.StatusRequestEntityTooLarge, "request body too large")
		} else {
			writeErr(w, http.StatusBadRequest, "invalid JSON body")
		}
		return false
	}
	return true
}

// respond maps domain errors to HTTP statuses, otherwise writes v (or no body for 204).
func respond(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	var invalid timeline.InvalidError
	switch {
	case err == nil && status == http.StatusNoContent:
		w.WriteHeader(status)
	case err == nil:
		writeJSON(w, status, v)
	case errors.Is(err, timeline.ErrNotFound):
		writeErr(w, http.StatusNotFound, "not found")
	case errors.Is(err, timeline.ErrSlugTaken):
		writeErr(w, http.StatusConflict, "slug already taken")
	case errors.As(err, &invalid):
		writeErr(w, http.StatusBadRequest, invalid.Error())
	default:
		serverErr(w, r, err, "internal error")
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func serverErr(w http.ResponseWriter, r *http.Request, err error, msg string) {
	log.Printf("ERROR [%s] %s %s: %v", middleware.GetReqID(r.Context()), r.Method, r.URL.Path, err)
	writeErr(w, http.StatusInternalServerError, msg)
}

// NewHTTPServer wraps the router with sane timeouts.
func (a *App) NewHTTPServer() *http.Server {
	return &http.Server{Addr: a.Cfg.ListenAddr, Handler: a.Routes(), ReadHeaderTimeout: 10 * time.Second}
}
