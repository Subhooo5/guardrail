// Command server is the Guardrail control-plane API.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"guardrail/backend/internal/api"
	"guardrail/backend/internal/audit"
	"guardrail/backend/internal/benchmark"
	"guardrail/backend/internal/enforcement"
	"guardrail/backend/internal/policy"
	"guardrail/backend/internal/spendcap"
	"guardrail/backend/internal/store"
)

func main() {
	// Load the repo-root .env when present; real environments set vars directly.
	_ = godotenv.Load("../.env", ".env")

	cfg := struct {
		Port          string
		DatabaseURL   string
		RedisURL      string
		FrontendURL   string
		OperatorToken string
	}{
		Port:          env("PORT", "8080"),
		DatabaseURL:   env("DATABASE_URL", ""),
		RedisURL:      env("REDIS_URL", ""),
		FrontendURL:   env("FRONTEND_URL", "http://localhost:5173"),
		OperatorToken: env("OPERATOR_AUTH_TOKEN", ""),
	}

	if cfg.DatabaseURL == "" || cfg.RedisURL == "" {
		log.Fatal("guardrail: DATABASE_URL and REDIS_URL must be set (copy .env.example to .env)")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	st, err := store.Open(dialCtx, cfg.DatabaseURL, cfg.RedisURL)
	if err != nil {
		log.Fatalf("guardrail: dependency check failed: %v", err)
	}
	defer st.Close()
	log.Printf("guardrail: dependencies ready — postgres=connected redis=connected")

	if cfg.OperatorToken == "" {
		log.Fatal("guardrail: OPERATOR_AUTH_TOKEN must be set — operator routes would otherwise be unguarded")
	}

	// Policy is compiled once at startup: a malformed .rego should stop the
	// control plane from booting, not surface as a denial at request time.
	engine, err := policy.New(ctx)
	if err != nil {
		log.Fatalf("guardrail: %v", err)
	}
	log.Print("guardrail: permission policy compiled")

	auditLog := audit.New(st.DB)
	limiter := spendcap.New(st.Redis)
	evaluator := enforcement.New(st.DB, engine, auditLog, limiter)
	benchmarks := benchmark.New(st.DB, engine, limiter)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           api.NewRouter(st, evaluator, auditLog, limiter, benchmarks, api.Config{FrontendURL: cfg.FrontendURL, OperatorToken: cfg.OperatorToken}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("guardrail: control plane listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("guardrail: server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Print("guardrail: shutting down")

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("guardrail: graceful shutdown failed: %v", err)
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
