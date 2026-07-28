package api

import (
	"net/http"

	"github.com/google/uuid"

	"guardrail/backend/internal/benchmark"
)

// runBenchmark executes a benchmark synchronously and returns its summary.
//
// Synchronous by design: a run over a realistic action count finishes in low
// seconds, and a job queue would be infrastructure this project does not need.
func (s *server) runBenchmark(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AgentIDs        []string `json:"agent_ids"`
		ActionsPerAgent int      `json:"actions_per_agent"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}

	if body.ActionsPerAgent < 0 {
		writeError(w, http.StatusBadRequest, "actions_per_agent cannot be negative")
		return
	}
	if body.ActionsPerAgent > benchmark.MaxActionsPerAgent {
		writeError(w, http.StatusBadRequest, "actions_per_agent exceeds the maximum of 2000")
		return
	}

	agentIDs := make([]uuid.UUID, 0, len(body.AgentIDs))
	for _, raw := range body.AgentIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid agent id: "+raw)
			return
		}
		agentIDs = append(agentIDs, id)
	}

	summary, err := s.benchmarks.Run(r.Context(), agentIDs, body.ActionsPerAgent)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, summary)
}

// listBenchmarks returns past runs, most recent first, with the newest also
// surfaced separately so the dashboard does not have to index into the list.
func (s *server) listBenchmarks(w http.ResponseWriter, r *http.Request) {
	runs, err := s.benchmarks.List(r.Context(), 25)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read benchmark runs")
		return
	}

	var latest *benchmark.Summary
	if len(runs) > 0 {
		latest = &runs[0]
	}

	writeJSON(w, http.StatusOK, map[string]any{"runs": runs, "latest": latest})
}
