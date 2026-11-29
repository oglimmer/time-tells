package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"time-tells/backend/internal/auth"
	"time-tells/backend/internal/config"
	"time-tells/backend/internal/db"
	"time-tells/backend/internal/fetch"
	"time-tells/backend/internal/mcp"
	"time-tells/backend/internal/oauth"
	"time-tells/backend/internal/server"
	"time-tells/backend/internal/timeline"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("ERROR config: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("ERROR %v", err)
	}
	defer pool.Close()

	app := &server.App{
		Cfg:      cfg,
		Store:    &timeline.Store{DB: pool},
		Sessions: auth.Sessions{Secret: []byte(cfg.SessionSecret)},
		OIDC: &auth.OIDC{Issuer: cfg.OIDCIssuer, ClientID: cfg.OIDCClientID,
			ClientSecret: cfg.OIDCClientSecret, RedirectURL: cfg.RedirectURL()},
		Fetch: fetch.New(server.MaxImageBody),
	}
	app.OAuth = &oauth.Server{DB: pool, Issuer: cfg.AppURL, Secret: []byte(cfg.SessionSecret), CurrentUser: app.SessionUser,
		Allowed: func(email string) bool { return cfg.LoginAllowed(email, true) }}
	go app.OAuth.RunCleanup(ctx)
	go app.Store.CleanOld(ctx)
	app.MCP = mcp.New(mcp.Deps{Store: app.Store, Fetch: app.Fetch, Verifier: app.OAuth, AppURL: cfg.AppURL})
	srv := app.NewHTTPServer()
	go func() {
		log.Printf("INFO listening on %s", cfg.ListenAddr)
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("ERROR serve: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
