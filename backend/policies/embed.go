// Package policies embeds Guardrail's Rego sources into the binary.
//
// The .rego files live here (rather than beside the Go code that loads them)
// so policy is reviewable as policy. go:embed cannot reach into a parent
// directory, so this file exists to expose them as a filesystem the
// internal/policy package can compile at startup — with no runtime dependency
// on the working directory.
package policies

import "embed"

//go:embed *.rego
var FS embed.FS
