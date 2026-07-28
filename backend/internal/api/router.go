// Package api wires HTTP handlers and routes. Handlers stay thin: they decode
// requests, delegate to policy/enforcement/audit, and encode responses.
package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"guardrail/backend/internal/audit"
	"guardrail/backend/internal/benchmark"
	"guardrail/backend/internal/enforcement"
	"guardrail/backend/internal/spendcap"
	"guardrail/backend/internal/store"
)

// Config carries everything the router needs from the process environment.
type Config struct {
	FrontendURL string
	// OperatorToken guards every operator-facing route. Guardrail has exactly
	// one operator credential by design — no user accounts, no tenancy.
	OperatorToken string
}

type server struct {
	store      *store.Store
	evaluator  *enforcement.Evaluator
	auditLog   *audit.Log
	limiter    *spendcap.Limiter
	benchmarks *benchmark.Runner
	cfg        Config
}

// NewRouter builds the HTTP handler tree.
func NewRouter(st *store.Store, evaluator *enforcement.Evaluator, auditLog *audit.Log, limiter *spendcap.Limiter, benchmarks *benchmark.Runner, cfg Config) http.Handler {
	s := &server{store: st, evaluator: evaluator, auditLog: auditLog, limiter: limiter, benchmarks: benchmarks, cfg: cfg}

	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(corsForFrontend(cfg.FrontendURL))

	r.Get("/healthz", func(w http.ResponseWriter, req *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Route("/v1", func(r chi.Router) {
		// Operator plane: configuring scope and reviewing what happened.
		r.Group(func(r chi.Router) {
			r.Use(s.requireOperator)

			r.Post("/agents", s.createAgent)
			r.Get("/agents", s.listAgents)
			r.Get("/agents/{id}", s.getAgent)
			r.Get("/agents/{id}/spend", s.getAgentSpend)
			r.Put("/agents/{id}/policy", s.putAgentPolicy)
			r.Get("/audit-log", s.listAuditLog)

			// Kill switches: one agent, or the whole fleet.
			r.Post("/agents/{id}/revoke", s.revokeAgent)
			r.Post("/agents/{id}/unrevoke", s.unrevokeAgent)
			r.Post("/emergency-stop", s.emergencyStop)
			r.Post("/emergency-stop/clear", s.clearEmergencyStop)
			r.Get("/system-state", s.getSystemState)

			// Self-test: enforcement accuracy and added latency.
			r.Post("/benchmarks/run", s.runBenchmark)
			r.Get("/benchmarks", s.listBenchmarks)
		})

		// Agent plane: an agent asking permission to act. Authenticated with
		// the agent's own key, not the operator token.
		r.Group(func(r chi.Router) {
			r.Use(s.requireAgent)

			r.Post("/actions/evaluate", s.evaluateAction)
		})
	})

	return r
}

// corsForFrontend allows the Vite dev server (and, later, the built dashboard)
// to call the API from a different origin.
func corsForFrontend(origin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if origin != "" {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			}
			if req.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, req)
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// decodeJSON reads a JSON body, rejecting unknown fields so a typo in a policy
// update fails loudly instead of silently leaving the scope unchanged.
func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
