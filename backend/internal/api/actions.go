package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"guardrail/backend/internal/enforcement"
	"guardrail/backend/internal/policy"
)

func (s *server) evaluateAction(w http.ResponseWriter, r *http.Request) {
	callerID, ok := agentIDFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "agent api key required")
		return
	}

	var body struct {
		AgentID     string `json:"agent_id"`
		Action      string `json:"action"`
		Category    string `json:"category"`
		ResourceID  string `json:"resource_id"`
		AmountCents int64  `json:"amount_cents"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	if body.Action == "" || body.Category == "" {
		writeError(w, http.StatusBadRequest, "action and category are required")
		return
	}

	// agent_id is optional, and is only ever a cross-check. The authoritative
	// identity is the API key the request arrived with, so an agent cannot have
	// its action judged against another agent's (possibly wider) scope.
	if body.AgentID != "" {
		claimed, err := uuid.Parse(body.AgentID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid agent_id")
			return
		}
		if claimed != callerID {
			writeError(w, http.StatusForbidden, "agent_id does not match the authenticated agent")
			return
		}
	}

	if body.AmountCents < 0 {
		writeError(w, http.StatusBadRequest, "amount_cents cannot be negative")
		return
	}

	result, err := s.evaluator.Evaluate(r.Context(), callerID, policy.Request{
		Action:      body.Action,
		Category:    body.Category,
		ResourceID:  body.ResourceID,
		AmountCents: body.AmountCents,
	})
	if errors.Is(err, enforcement.ErrAgentNotFound) {
		writeError(w, http.StatusNotFound, "agent not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not evaluate action")
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (s *server) listAuditLog(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "limit must be an integer")
			return
		}
		limit = parsed
	}

	entries, err := s.auditLog.List(r.Context(), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read audit log")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}
