package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// agentResponse is an agent plus its current permission scope.
type agentResponse struct {
	ID                uuid.UUID `json:"id"`
	Name              string    `json:"name"`
	AllowedActions    []string  `json:"allowed_actions"`
	AllowedCategories []string  `json:"allowed_categories"`
	SpendCapCents     int64     `json:"spend_cap_cents"`
	CreatedAt         time.Time `json:"created_at"`
	// Revocation status, so the dashboard can show why an agent is halted
	// without a second round-trip. Read-only here; revocation.go owns writes.
	RevokedAt     *time.Time `json:"revoked_at"`
	RevokedReason *string    `json:"revoked_reason"`
	// APIKey is populated only in the response to POST /v1/agents. The key is
	// shown once, at creation, and never listed again.
	APIKey string `json:"api_key,omitempty"`
}

func (s *server) createAgent(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	if body.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}

	key, err := newAgentKey()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not generate agent api key")
		return
	}

	// Only the hash is persisted; `key` is returned to the caller below and
	// then discarded.
	var out agentResponse
	err = s.store.DB.QueryRow(r.Context(),
		`INSERT INTO agents (name, api_key_hash) VALUES ($1, $2) RETURNING id, name, created_at`,
		body.Name, hashAgentKey(key),
	).Scan(&out.ID, &out.Name, &out.CreatedAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create agent")
		return
	}

	// A new agent starts with an empty scope: it exists, and it may do nothing
	// until an operator says otherwise.
	if _, err := s.store.DB.Exec(r.Context(),
		`INSERT INTO agent_policies (agent_id) VALUES ($1) ON CONFLICT DO NOTHING`, out.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not initialise agent policy")
		return
	}

	out.AllowedActions = []string{}
	out.AllowedCategories = []string{}
	out.APIKey = key
	writeJSON(w, http.StatusCreated, out)
}

func (s *server) listAgents(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.DB.Query(r.Context(),
		`SELECT a.id, a.name, coalesce(p.allowed_actions, '{}'), coalesce(p.allowed_categories, '{}'),
		        coalesce(p.spend_cap_cents, 0), a.created_at, a.revoked_at, a.revoked_reason
		   FROM agents a
		   LEFT JOIN agent_policies p ON p.agent_id = a.id
		  ORDER BY a.created_at`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list agents")
		return
	}
	defer rows.Close()

	agents := []agentResponse{}
	for rows.Next() {
		var a agentResponse
		if err := rows.Scan(&a.ID, &a.Name, &a.AllowedActions, &a.AllowedCategories, &a.SpendCapCents, &a.CreatedAt,
			&a.RevokedAt, &a.RevokedReason); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read agents")
			return
		}
		agents = append(agents, a)
	}
	if rows.Err() != nil {
		writeError(w, http.StatusInternalServerError, "could not read agents")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"agents": agents})
}

func (s *server) getAgent(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid agent id")
		return
	}

	var a agentResponse
	err = s.store.DB.QueryRow(r.Context(),
		`SELECT a.id, a.name, coalesce(p.allowed_actions, '{}'), coalesce(p.allowed_categories, '{}'),
		        coalesce(p.spend_cap_cents, 0), a.created_at, a.revoked_at, a.revoked_reason
		   FROM agents a
		   LEFT JOIN agent_policies p ON p.agent_id = a.id
		  WHERE a.id = $1`, id,
	).Scan(&a.ID, &a.Name, &a.AllowedActions, &a.AllowedCategories, &a.SpendCapCents, &a.CreatedAt, &a.RevokedAt, &a.RevokedReason)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "agent not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read agent")
		return
	}

	writeJSON(w, http.StatusOK, a)
}

// getAgentSpend reports the agent's cap alongside what it has actually spent in
// the current UTC day.
//
// The cap lives in Postgres and the running total lives in Redis; joining them
// here means the dashboard reads one number it can trust rather than
// reimplementing the spend key scheme client-side.
func (s *server) getAgentSpend(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid agent id")
		return
	}

	var capCents int64
	err = s.store.DB.QueryRow(r.Context(),
		`SELECT coalesce(p.spend_cap_cents, 0)
		   FROM agents a
		   LEFT JOIN agent_policies p ON p.agent_id = a.id
		  WHERE a.id = $1`, id).Scan(&capCents)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "agent not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read spend cap")
		return
	}

	spentCents, err := s.limiter.Spent(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read current spend")
		return
	}

	// Remaining is floored at zero: a cap lowered mid-day can leave an agent
	// already over budget, and a negative "remaining" reads like credit.
	remaining := capCents - spentCents
	if remaining < 0 {
		remaining = 0
	}

	writeJSON(w, http.StatusOK, map[string]int64{
		"cap_cents":       capCents,
		"spent_cents":     spentCents,
		"remaining_cents": remaining,
	})
}

func (s *server) putAgentPolicy(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid agent id")
		return
	}

	var body struct {
		AllowedActions    []string `json:"allowed_actions"`
		AllowedCategories []string `json:"allowed_categories"`
		SpendCapCents     int64    `json:"spend_cap_cents"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	// An absent field means "empty", not "unchanged": a PUT replaces the whole
	// policy, so an operator narrowing an agent's permissions — or revoking its
	// budget by omitting spend_cap_cents — gets exactly what they sent.
	if body.AllowedActions == nil {
		body.AllowedActions = []string{}
	}
	if body.AllowedCategories == nil {
		body.AllowedCategories = []string{}
	}
	if body.SpendCapCents < 0 {
		writeError(w, http.StatusBadRequest, "spend_cap_cents cannot be negative")
		return
	}

	var exists bool
	if err := s.store.DB.QueryRow(r.Context(),
		`SELECT true FROM agents WHERE id = $1`, id).Scan(&exists); errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "agent not found")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "could not verify agent")
		return
	}

	var a agentResponse
	err = s.store.DB.QueryRow(r.Context(),
		`INSERT INTO agent_policies (agent_id, allowed_actions, allowed_categories, spend_cap_cents, updated_at)
		 VALUES ($1, $2, $3, $4, now())
		 ON CONFLICT (agent_id) DO UPDATE
		    SET allowed_actions = excluded.allowed_actions,
		        allowed_categories = excluded.allowed_categories,
		        spend_cap_cents = excluded.spend_cap_cents,
		        updated_at = now()
		 RETURNING agent_id, allowed_actions, allowed_categories, spend_cap_cents`,
		id, body.AllowedActions, body.AllowedCategories, body.SpendCapCents,
	).Scan(&a.ID, &a.AllowedActions, &a.AllowedCategories, &a.SpendCapCents)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update agent policy")
		return
	}

	if err := s.store.DB.QueryRow(r.Context(),
		`SELECT name, created_at FROM agents WHERE id = $1`, id).Scan(&a.Name, &a.CreatedAt); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read agent")
		return
	}

	writeJSON(w, http.StatusOK, a)
}
