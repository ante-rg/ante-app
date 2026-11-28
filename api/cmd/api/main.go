// Command api serves the HTTP API and the built web app.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ante-rg/ante-app/api/internal/auth"
	"github.com/ante-rg/ante-app/api/internal/config"
	"github.com/ante-rg/ante-app/api/internal/db"
	apihttp "github.com/ante-rg/ante-app/api/internal/http"
	"github.com/ante-rg/ante-app/api/internal/store"
)

var version = "dev"

const shutdownTimeout = 10 * time.Second

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	if err := applyScorerPassword(ctx, pool, cfg.ScorerDBPassword); err != nil {
		return err
	}

	api := apihttp.NewAPIHandler(&apihttp.Server{
		DB:        pool,
		ScorerURL: cfg.ScorerURL,
		Client:    &http.Client{Timeout: 2 * time.Second},
		Version:   version,
	})
	authMode := "dev"
	a := apihttp.Auth{DevUser: cfg.AuthDevUser}
	if cfg.AuthDevUser == "" {
		authMode = "cloudflare_access"
		a = apihttp.Auth{Verifier: auth.NewAccess(ctx, cfg.CFAccessTeamDomain, cfg.CFAccessAUD)}
	}
	srv := &http.Server{Addr: cfg.Addr, Handler: apihttp.NewRouter(api, cfg.WebDir, a, store.New(pool), store.New(pool)), ReadHeaderTimeout: 10 * time.Second}

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("listening", "addr", cfg.Addr, "version", version, "auth", authMode)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func applyScorerPassword(ctx context.Context, pool *pgxpool.Pool, password string) error {
	if password == "" {
		slog.Warn("SCORER_DB_PASSWORD is not set; the scorer cannot read events")
		return nil
	}
	return db.SetScorerPassword(ctx, pool, password)
}
