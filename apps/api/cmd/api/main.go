// Command api is the PC Laptop back-end entrypoint: it reads the configuration,
// loads the catalogue through the store adapter and serves the HTTP API until
// it receives an interrupt.
//
// The wiring in this file is the single place that knows which store
// implementation is in use. Moving to Supabase or a CMS means replacing one
// line here with another adapter; nothing else in the API changes.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"pclaptop/api/internal/auth"
	"pclaptop/api/internal/config"
	"pclaptop/api/internal/httpapi"
	"pclaptop/api/internal/store"
	"pclaptop/api/internal/store/jsonstore"
	"pclaptop/api/internal/store/sanitystore"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api stopped with an error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := loadEnvFile(); err != nil {
		return err
	}

	cfg := config.Load(os.Getenv)

	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	// Ctrl+C and SIGTERM cancel this context, which starts the shutdown below.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// The store adapter is the only thing that knows where the catalogue lives.
	// Sanity is the source of truth now; the JSON files stay available as the
	// API-only mode (`PCL_API_CATALOGUE_SOURCE=json`), which keeps their write
	// path usable the day this project runs without a CMS again.
	var catalogue store.Store
	switch cfg.CatalogueSource {
	case "json":
		loaded, err := jsonstore.Load(cfg.DataDir, log)
		if err != nil {
			return fmt.Errorf("loading catalogue: %w", err)
		}
		catalogue = loaded
		log.Info("catalogue source", "source", "json", "dataDir", cfg.DataDir)
	default:
		remote := sanitystore.New(sanitystore.Config{
			ProjectID:  cfg.SanityProjectID,
			Dataset:    cfg.SanityDataset,
			APIVersion: cfg.SanityAPIVersion,
			Token:      cfg.SanityToken,
			CacheTTL:   cfg.SanityCacheTTL,
			Logger:     log,
		})
		if err := remote.Load(ctx); err != nil {
			return fmt.Errorf("loading catalogue from Sanity: %w", err)
		}
		catalogue = remote
		log.Info("catalogue source", "source", "sanity", "cacheTTL", cfg.SanityCacheTTL)
	}

	// Auth is optional so the catalogue can run before Supabase is configured.
	// A missing URL or anon key disables only the auth endpoints.
	authService, authErr := auth.New(auth.Config{
		SupabaseURL:     cfg.SupabaseURL,
		SupabaseAnonKey: cfg.SupabaseAnonKey,
		JWTSecret:       cfg.SupabaseJWTSecret,
		JWTAudience:     cfg.SupabaseJWTAudience,
	})
	var authenticator httpapi.Authenticator
	if authErr != nil {
		log.Warn("auth endpoints disabled", "reason", authErr)
	} else {
		authenticator = authService
		log.Info("auth endpoints enabled", "supabaseURL", cfg.SupabaseURL)
	}

	server := &http.Server{
		Addr: cfg.Addr,
		Handler: httpapi.New(catalogue, httpapi.Config{
			Logger:           log,
			AllowedOrigins:   cfg.CORSOrigins,
			Auth:             authenticator,
			AuthCookieName:   cfg.AuthCookieName,
			AuthCookieSecure: cfg.AuthCookieSecure,
			RevalidateSecret: cfg.RevalidateSecret,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	listenErr := make(chan error, 1)
	go func() {
		log.Info("api listening",
			"addr", cfg.Addr,
			"catalogueSource", cfg.CatalogueSource,
			"revalidation", cfg.RevalidateSecret != "",
			"corsOrigins", cfg.CORSOrigins,
		)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			listenErr <- err
		}
	}()

	select {
	case err := <-listenErr:
		return fmt.Errorf("serving: %w", err)
	case <-ctx.Done():
		log.Info("shutdown signal received")
	}

	// Give in-flight requests a bounded chance to finish before exiting.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}

	log.Info("api stopped cleanly")
	return nil
}

// loadEnvFile reads .env from the working directory when it exists. godotenv
// keeps variables already present in the process environment, so deployment
// configuration always wins. A missing file is not an error: the API still
// starts with its defaults and the real process environment.
func loadEnvFile() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("loading .env: %w", err)
	}
	return nil
}
