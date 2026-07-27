// Command simulate is Guardrail's benchmark harness (task 5). It drives
// synthetic agent actions against the control plane to measure two things:
//
//   - enforcement accuracy: does every action get the decision the policy says
//     it should? (no false allows, no false denies)
//   - added latency: the overhead Guardrail introduces per agent action,
//     reported as p50/p95/p99.
//
// Scaffold only — the harness itself is implemented in follow-up work. It lives
// in its own module so the benchmark binary stays stdlib-only and never links
// the backend's OPA dependency.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	var (
		target = flag.String("target", "http://localhost:8080", "Guardrail control-plane base URL")
		agents = flag.Int("agents", 50, "number of concurrent simulated agents")
		n      = flag.Int("actions", 1000, "total actions to attempt")
	)
	flag.Parse()

	fmt.Printf("guardrail loadtest: target=%s agents=%d actions=%d\n", *target, *agents, *n)
	fmt.Fprintln(os.Stderr, "not yet implemented — see task 5 in CLAUDE.md")
	os.Exit(1)
}
