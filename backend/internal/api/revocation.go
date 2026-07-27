package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guardrail/backend/internal/audit"
)

// Operator actions are recorded in the same hash-chained audit_log as agent
// decisions, under a category that separates them from evaluate traffic. An
// operator revoking an agent is as much a governed event as the agent acting.
const (
	categoryOperator = "operator"

	actionRevoke        = "agent.revoke"
	actionUnrevoke      = "agent.unrevoke"
	actionEmergencyStop = "fleet.emergency_stop"
	actionFleetResume   = "fleet.resume"
)

type reasonBody struct {
	Reason string `json:"reason"`
}

type revocationResponse struct {
	ID            uuid.UUID  `json:"id"`
	Name          string     `json:"name"`
	Revoked       bool       `json:"revoked"`
	RevokedAt     *time.Time `json:"revoked_at"`
	RevokedReason *string    `json:"revoked_reason"`
	AuditEntryID  uuid.UUID  `json:"audit_entry_id"`
}

type systemStateResponse struct {
	EmergencyStopActive bool       `json:"emergency_stop_active"`
	ActivatedAt         *time.Time `json:"activated_at"`
	ActivatedReason     *string    `json:"activated_reason"`
}

// revokeAgent halts one agent. Its in-flight authority ends at the next
// evaluate call, which short-circuits before the permission model runs.
//
// Revoking an already-revoked agent refreshes the timestamp and reason rather
// than erroring: an operator tightening the reason on a live incident should
// not have to care whether the first call already landed.
func (s *server) revokeAgent(w http.ResponseWriter, r *http.Request) {
	id, body, ok := s.agentIDAndReason(w, r)
	if !ok {
		return
	}

	var out revocationResponse
	err := s.store.DB.QueryRow(r.Context(),
		`UPDATE agents
		    SET revoked_at = now(), revoked_reason = $2
		  WHERE id = $1
		  RETURNING id, name, revoked_at, revoked_reason`,
		id, body.Reason,
	).Scan(&out.ID, &out.Name, &out.RevokedAt, &out.RevokedReason)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "agent not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not revoke agent")
		return
	}
	out.Revoked = true

	entry, err := s.recordOperatorAction(r.Context(), &id, actionRevoke, body.Reason)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "agent revoked but the action could not be recorded")
		return
	}
	out.AuditEntryID = entry.ID

	writeJSON(w, http.StatusOK, out)
}

// unrevokeAgent restores an agent. Clearing a non-revoked agent is a no-op that
// still records the operator's intent.
func (s *server) unrevokeAgent(w http.ResponseWriter, r *http.Request) {
	id, body, ok := s.agentIDAndReason(w, r)
	if !ok {
		return
	}

	var out revocationResponse
	err := s.store.DB.QueryRow(r.Context(),
		`UPDATE agents
		    SET revoked_at = NULL, revoked_reason = NULL
		  WHERE id = $1
		  RETURNING id, name, revoked_at, revoked_reason`,
		id,
	).Scan(&out.ID, &out.Name, &out.RevokedAt, &out.RevokedReason)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "agent not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not unrevoke agent")
		return
	}

	entry, err := s.recordOperatorAction(r.Context(), &id, actionUnrevoke, body.Reason)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "agent restored but the action could not be recorded")
		return
	}
	out.AuditEntryID = entry.ID

	writeJSON(w, http.StatusOK, out)
}

// emergencyStop halts the entire fleet.
func (s *server) emergencyStop(w http.ResponseWriter, r *http.Request) {
	var body reasonBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}

	state, err := s.setEmergencyStop(r.Context(), true, body.Reason)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not activate emergency stop")
		return
	}

	// agent_id is nil: a fleet-wide halt concerns no single agent.
	if _, err := s.recordOperatorAction(r.Context(), nil, actionEmergencyStop, body.Reason); err != nil {
		writeError(w, http.StatusInternalServerError, "emergency stop activated but the action could not be recorded")
		return
	}

	writeJSON(w, http.StatusOK, state)
}

// clearEmergencyStop resumes the fleet.
func (s *server) clearEmergencyStop(w http.ResponseWriter, r *http.Request) {
	var body reasonBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}

	state, err := s.setEmergencyStop(r.Context(), false, "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not clear emergency stop")
		return
	}

	if _, err := s.recordOperatorAction(r.Context(), nil, actionFleetResume, body.Reason); err != nil {
		writeError(w, http.StatusInternalServerError, "fleet resumed but the action could not be recorded")
		return
	}

	writeJSON(w, http.StatusOK, state)
}

// getSystemState reports the fleet kill switch. Read-only, so no audit write —
// the dashboard polls this on load to render the true current state.
func (s *server) getSystemState(w http.ResponseWriter, r *http.Request) {
	state, err := s.readSystemState(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read system state")
		return
	}
	writeJSON(w, http.StatusOK, state)
}

// setEmergencyStop flips the singleton row. It is an UPDATE, never an INSERT:
// the migration seeds the only row that can exist.
func (s *server) setEmergencyStop(ctx context.Context, active bool, reason string) (systemStateResponse, error) {
	var (
		state           systemStateResponse
		activatedAt     any
		activatedReason any
	)
	if active {
		activatedAt = time.Now().UTC()
		activatedReason = reason
	}

	err := s.store.DB.QueryRow(ctx,
		`UPDATE system_state
		    SET emergency_stop_active = $1, activated_at = $2, activated_reason = $3
		  WHERE id = true
		  RETURNING emergency_stop_active, activated_at, activated_reason`,
		active, activatedAt, activatedReason,
	).Scan(&state.EmergencyStopActive, &state.ActivatedAt, &state.ActivatedReason)
	if err != nil {
		return systemStateResponse{}, err
	}
	return state, nil
}

func (s *server) readSystemState(ctx context.Context) (systemStateResponse, error) {
	var state systemStateResponse
	err := s.store.DB.QueryRow(ctx,
		`SELECT emergency_stop_active, activated_at, activated_reason
		   FROM system_state WHERE id = true`,
	).Scan(&state.EmergencyStopActive, &state.ActivatedAt, &state.ActivatedReason)
	if err != nil {
		return systemStateResponse{}, err
	}
	return state, nil
}

// recordOperatorAction appends the operator's own action to the same chain the
// evaluate path writes to, so the log reads as one ordered history of
// everything that happened rather than two that have to be interleaved by hand.
//
// decision is always "allow": this records that the operator's action
// succeeded, not a judgement about an agent's request.
func (s *server) recordOperatorAction(ctx context.Context, agentID *uuid.UUID, action, reason string) (audit.Entry, error) {
	return s.auditLog.Append(ctx, agentID, action, categoryOperator, audit.DecisionAllow, reason, nil)
}

// agentIDAndReason parses the shared shape of the two per-agent routes.
func (s *server) agentIDAndReason(w http.ResponseWriter, r *http.Request) (uuid.UUID, reasonBody, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid agent id")
		return uuid.UUID{}, reasonBody{}, false
	}

	var body reasonBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return uuid.UUID{}, reasonBody{}, false
	}
	return id, body, true
}
