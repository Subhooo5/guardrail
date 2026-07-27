package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// agentKeyPrefix makes a leaked key recognisable in logs and pastes.
const agentKeyPrefix = "gr_agent_"

type ctxKey int

const ctxKeyAgentID ctxKey = iota

// newAgentKey mints a per-agent credential. The raw value is returned to the
// operator once and never persisted — only hashAgentKey's output is stored.
func newAgentKey() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return agentKeyPrefix + hex.EncodeToString(buf), nil
}

// hashAgentKey derives the stored form of an agent credential.
//
// Plain sha256, unsalted: the input is 32 bytes of CSPRNG output rather than a
// human-chosen password, so there is nothing to brute-force and no dictionary
// to defend against. An unsalted digest is also deterministic, which is what
// lets authentication stay a single indexed lookup instead of a table scan.
func hashAgentKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// bearerToken pulls the credential out of an Authorization header.
func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

// requireOperator gates the operator-facing routes on the single shared
// OPERATOR_AUTH_TOKEN. Guardrail has exactly one operator credential by design
// — no user accounts, no tenancy.
func (s *server) requireOperator(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		presented := bearerToken(r)
		// Constant-time: a token check that leaks timing is a token check that
		// can be guessed one byte at a time.
		if s.cfg.OperatorToken == "" || subtle.ConstantTimeCompare([]byte(presented), []byte(s.cfg.OperatorToken)) != 1 {
			writeError(w, http.StatusUnauthorized, "operator token required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireAgent authenticates the calling agent by its own API key and puts the
// resolved agent ID on the request context.
//
// The identity comes from the credential, never from the request body — an
// agent that could name any agent_id it liked could have its action evaluated
// against a more permissive agent's scope, which would defeat the entire
// permission model.
func (s *server) requireAgent(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := bearerToken(r)
		if key == "" {
			writeError(w, http.StatusUnauthorized, "agent api key required")
			return
		}

		var agentID uuid.UUID
		err := s.store.DB.QueryRow(r.Context(),
			`SELECT id FROM agents WHERE api_key_hash = $1`, hashAgentKey(key)).Scan(&agentID)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "unknown agent api key")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not verify agent api key")
			return
		}

		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKeyAgentID, agentID)))
	})
}

// agentIDFrom returns the agent authenticated by requireAgent.
func agentIDFrom(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(ctxKeyAgentID).(uuid.UUID)
	return id, ok
}
