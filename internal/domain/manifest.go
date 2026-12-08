// Package domain contains Umbra's pure planning, policy, and diagnostic logic.
//
// Rule A2: this package never imports os, os/exec, io/fs, net, syscall, or
// calls time.Now. All inputs arrive as parsed values or raw JSON bytes.
package domain

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// ModeManifest defines the defaults and safety boundaries for a profile.
type ModeManifest struct {
	Name                  umbra.Mode `json:"name"`
	Description           string     `json:"description"`
	DefaultComponents     []string   `json:"default_components"`
	BlockedComponents     []string   `json:"blocked_components,omitempty"`
	BlockedTools          []string   `json:"blocked_tools,omitempty"`
	AllowPersonalAccounts bool       `json:"allow_personal_accounts"`
	AllowExternalMCP      bool       `json:"allow_external_mcp"`
}

// PackageSpec describes one OS-native package primitive (Layer B).
type PackageSpec struct {
	ID          string            `json:"id"`
	Component   string            `json:"component"`
	Command     string            `json:"command,omitempty"`
	Packages    map[string]string `json:"packages"` // keyed by package manager: apt, pacman, dnf, brew, winget
	Targets     []string          `json:"targets,omitempty"`
	Required    bool              `json:"required"`
	WorkSafe    bool              `json:"work_safe"`
	Description string            `json:"description"`
}

// OSHookSpec describes an OS-specific configuration hook (WSL, Omarchy, Windows).
type OSHookSpec struct {
	ID          string   `json:"id"`
	Component   string   `json:"component"`
	Targets     []string `json:"targets"`
	TargetPath  string   `json:"target_path"`
	WorkSafe    bool     `json:"work_safe"`
	Description string   `json:"description"`
}

// OSManifest holds the thin native package and OS hook declarations for one OS family.
type OSManifest struct {
	OS       umbra.OS      `json:"os"`
	Packages []PackageSpec `json:"packages"`
	OSHooks  []OSHookSpec  `json:"os_hooks,omitempty"`
}

// ToolSpec describes one universal Layer A CLI/dev tool managed by mise.
type ToolSpec struct {
	ID          string   `json:"id"`
	MisePkg     string   `json:"mise_pkg"`
	Component   string   `json:"component"`
	Command     string   `json:"command"`
	AltCommands []string `json:"alt_commands,omitempty"`
	Targets     []string `json:"targets,omitempty"` // empty means all targets
	WorkSafe    bool     `json:"work_safe"`
	Description string   `json:"description"`
}

// ToolCatalog lists universal cross-OS tools.
type ToolCatalog struct {
	Tools []ToolSpec `json:"tools"`
}

// ConfigSpec describes one plain shared config file deployed from config/.
type ConfigSpec struct {
	ID           string            `json:"id"`
	Component    string            `json:"component"`
	Source       string            `json:"source"`
	Destinations map[string]string `json:"destinations"` // keyed by target (wsl, omarchy, linux-native, macos, windows) or os (linux, darwin, windows) or "default"
	Targets      []string          `json:"targets,omitempty"`
	WorkSafe     bool              `json:"work_safe"`
	Description  string            `json:"description"`
}

// ConfigCatalog lists plain config deployments.
type ConfigCatalog struct {
	Configs []ConfigSpec `json:"configs"`
}

// Bundle aggregates all declarative manifests needed to build a Plan or DoctorReport.
type Bundle struct {
	Modes       map[umbra.Mode]ModeManifest
	OSManifests map[umbra.OS]OSManifest
	Tools       ToolCatalog
	Configs     ConfigCatalog
}

// RawBundle carries unparsed JSON payloads so callers keep I/O outside domain.
type RawBundle struct {
	Modes       map[string][]byte
	OSManifests map[string][]byte
	ToolsJSON   []byte
	ConfigsJSON []byte
}

// ParseBundle validates and decodes a RawBundle into a typed Bundle.
func ParseBundle(raw RawBundle) (Bundle, error) {
	b := Bundle{
		Modes:       make(map[umbra.Mode]ModeManifest, len(raw.Modes)),
		OSManifests: make(map[umbra.OS]OSManifest, len(raw.OSManifests)),
	}

	profileKeys := sortedKeys(raw.Modes)
	for _, k := range profileKeys {
		var pm ModeManifest
		if err := json.Unmarshal(raw.Modes[k], &pm); err != nil {
			return Bundle{}, fmt.Errorf("parse profile manifest %q: %w", k, err)
		}
		if _, err := umbra.ParseMode(string(pm.Name)); err != nil {
			return Bundle{}, fmt.Errorf("profile manifest %q: %w", k, err)
		}
		b.Modes[pm.Name] = pm
	}

	osKeys := sortedKeys(raw.OSManifests)
	for _, k := range osKeys {
		var om OSManifest
		if err := json.Unmarshal(raw.OSManifests[k], &om); err != nil {
			return Bundle{}, fmt.Errorf("parse OS manifest %q: %w", k, err)
		}
		if om.OS == "" {
			return Bundle{}, fmt.Errorf("OS manifest %q missing os field", k)
		}
		b.OSManifests[om.OS] = om
	}

	if len(raw.ToolsJSON) > 0 {
		if err := json.Unmarshal(raw.ToolsJSON, &b.Tools); err != nil {
			return Bundle{}, fmt.Errorf("parse tools catalog: %w", err)
		}
	}
	if len(raw.ConfigsJSON) > 0 {
		if err := json.Unmarshal(raw.ConfigsJSON, &b.Configs); err != nil {
			return Bundle{}, fmt.Errorf("parse configs catalog: %w", err)
		}
	}

	return b, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
