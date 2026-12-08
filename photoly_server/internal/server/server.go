// Package server wires config, database, sessions, auth and the routes.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/WiscWebGroup/photoly/photoly_server/internal/ai"
	"github.com/WiscWebGroup/photoly/photoly_server/internal/app"
	"github.com/WiscWebGroup/photoly/photoly_server/internal/db"
	"github.com/WiscWebGroup/photoly/photoly_server/internal/httpx"
	"github.com/WiscWebGroup/photoly/photoly_server/internal/legal"
	"github.com/WiscWebGroup/photoly/photoly_server/internal/migrations"
	"github.com/WiscWebGroup/photoly/photoly_server/internal/session"
	"github.com/WiscWebGroup/photoly/photoly_server/internal/storage"
	"github.com/WiscWebGroup/photoly/photoly_server/internal/user/legacy"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ctxKey struct{}

// Hooks are optional extension points filled by routes.go (and cmd) so a missing package
// never breaks the build.
var (
	Registrars []func(*app.App)
	// Background goroutines started with serve (upload worker, AI scheduler...); stop on ctx.
	Background []func(ctx context.Context, a *app.App)
)

// Migrate applies migrations and seeds the database (the `migrate` subcommand).
func Migrate(ctx context.Context, cfg app.Config, migrationURL string) error {
	if err := migrations.Run(ctx, migrationURL); err != nil {
		return err
	}
	conn, err := pgx.Connect(ctx, migrationURL)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	var fresh bool
	if err := conn.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM "user")`).Scan(&fresh); err != nil {
		return err
	}
	if err := migrations.Seed(ctx, conn, cfg); err != nil || !fresh {
		return err
	}
	pool, err := pgxpool.New(ctx, migrationURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	return ai.EnableOnFreshInstall(ctx, pool)
}

// New builds the App and the root handler. openapi is served at /openapi.json.
func New(ctx context.Context, cfg app.Config, openapi []byte) (*app.App, http.Handler, error) {
	return newWithRouter(ctx, cfg, openapi, http.NewServeMux())
}

func newWithRouter(ctx context.Context, cfg app.Config, openapi []byte, mux app.Router) (*app.App, http.Handler, error) {
	pool, err := db.Open(ctx, cfg.DatabaseURL, 60*time.Second)
	if err != nil {
		return nil, nil, err
	}
	storage.Init(cfg.UploadFolder)
	if cfg.DemoEmail != "" {
		// The demo reset restores files with cp -a, which gives every folder a new inode, so
		// the identities saved in the golden DB would all mismatch. Blank them; EnsureRoots
		// re-records the roots, and a blank folder identity skips the guard.
		if err = storage.ForgetLocalIdentities(ctx, pool); err != nil {
			pool.Close()
			return nil, nil, err
		}
	}
	if err = storage.EnsureRoots(ctx, pool, cfg.UploadFolder); err != nil {
		pool.Close()
		return nil, nil, err
	}

	store := session.Store{Pool: pool}
	legacy.Sessions = store

	a := &app.App{Context: ctx, Cfg: cfg, Pool: pool, Mux: mux, StartedAt: time.Now(), BootID: legacy.NewUUID()}
	a.Go(store.Sweep)
	a.Go(func(ctx context.Context) { storage.SweepSources(ctx, pool, cfg.UploadFolder) })
	a.Auth = func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			u, ok := store.Lookup(r.Context(), r.Header.Get("HRD-Token"))
			if !ok {
				httpx.JSON(w, nil, 403) // HTTP 200 with msgCode 403, like Flask
				return
			}
			next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
		}
	}
	a.Admin = func(next http.HandlerFunc) http.HandlerFunc {
		return a.Auth(func(w http.ResponseWriter, r *http.Request) {
			if a.UserFrom(r.Context()).Role != "admin" {
				httpx.JSON(w, -2, 400) // BusinessError(-2)
				return
			}
			next(w, r)
		})
	}
	a.UserFrom = func(ctx context.Context) app.User {
		u, _ := ctx.Value(ctxKey{}).(app.User)
		return u
	}

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			httpx.JSON(w, nil, 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	// Public: lets the frontend show the demo landing page and pre-fill the demo login.
	mux.HandleFunc("GET /demo", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, map[string]any{"enabled": cfg.DemoEmail != "", "email": cfg.DemoEmail, "password": cfg.DemoPassword}, 200)
	})
	mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(openapi)
	})
	for _, register := range Registrars {
		register(a)
	}
	// "/x/" and "/x" are the same route.
	var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if legal.Serve(w, r) {
			return
		}
		if p := r.URL.Path; len(p) > 1 && p[len(p)-1] == '/' {
			r.URL.Path = p[:len(p)-1]
			r.URL.RawPath = ""
		}
		// Upload file bodies have no per-file size limit.
		if cfg.MaxContentLength > 0 && !(r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/uploads/") && strings.HasSuffix(r.URL.Path, "/content")) {
			r.Body = http.MaxBytesReader(w, r.Body, cfg.MaxContentLength)
		}
		mux.ServeHTTP(w, r)
	})
	h = demoGuard(cfg.DemoEmail, store.Lookup, h)
	return a, h, nil
}

// Serve runs the HTTP server until ctx ends, then drains for 15s.
func Serve(ctx context.Context, a *app.App, h http.Handler) error {
	a.StartedAt = time.Now()
	srv := &http.Server{Addr: a.Cfg.Addr, Handler: h, ReadHeaderTimeout: 15 * time.Second}
	StartBackground(a)
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Printf("photoly: listening on %s", a.Cfg.Addr)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	a.Wait()
	return nil
}

func StartBackground(a *app.App) {
	for _, bg := range Background {
		a.Go(func(ctx context.Context) { bg(ctx, a) })
	}
}
