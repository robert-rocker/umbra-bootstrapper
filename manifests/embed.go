// Package manifests embeds Umbra's default declarative JSON manifests into
// the single static umbra binary so `umbra plan` and `umbra doctor` run with
// zero external file dependencies on any OS.
package manifests

import "embed"

// FS holds the default profiles, OS manifests, universal tool catalog, and config catalog.
//
//go:embed modes/*.json os/*.json tools.json configs.json mise.toml mise.lock
var FS embed.FS
