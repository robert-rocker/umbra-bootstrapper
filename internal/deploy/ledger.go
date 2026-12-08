// Package deploy manages cross-OS config file deployment with a SHA-256 state
// ledger, automatic backups, Windows symlink-to-copy fallback, diff, and clean uninstall.
package deploy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// Version 2 (ADR 0055) no longer records the Mode: <stateDir>/mode does. A version 1 ledger's
// "profile" is read into LegacyMode, only to point the operator at `umbra mode set`.
const ledgerVersion = 2

// Mode records how a file was deployed to disk.
type Mode string

const (
	ModeSymlink Mode = "symlink"
	ModeCopy    Mode = "copy"
)

// Entry tracks a single Umbra-managed file in the state ledger.
type Entry struct {
	ID         string `json:"id"`
	Component  string `json:"component"`
	Source     string `json:"source"`
	Dest       string `json:"dest"`
	Mode       Mode   `json:"mode"`
	SHA256     string `json:"sha256"`
	BackupPath string `json:"backup_path,omitempty"`
}

// State is the persisted state ledger (<StateDir>/state.json).
type State struct {
	Version    int                `json:"version"`
	Theme      umbra.ThemeVariant `json:"theme"`
	Entries    map[string]Entry   `json:"entries"` // keyed by Entry.ID
	LegacyMode umbra.Mode         `json:"-"`       // a version 1 ledger's "profile"; never written
}

// StatePath returns the canonical state ledger path inside stateDir.
func StatePath(stateDir string) string {
	return filepath.Join(stateDir, "state.json")
}

// LoadState reads <stateDir>/state.json, returning an empty State if it does not exist.
func LoadState(stateDir string) (State, error) {
	p := StatePath(stateDir)
	raw, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return State{
			Version: ledgerVersion,
			Entries: make(map[string]Entry),
		}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("read state ledger %s: %w", p, err)
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return State{}, fmt.Errorf("parse state ledger %s: %w", p, err)
	}
	var v1 struct {
		Profile umbra.Mode `json:"profile"`
	}
	if json.Unmarshal(raw, &v1) == nil {
		st.LegacyMode = v1.Profile
	}
	if st.Entries == nil {
		st.Entries = make(map[string]Entry)
	}
	if st.Version == 0 {
		st.Version = ledgerVersion
	}
	return st, nil
}

// SaveState writes <stateDir>/state.json atomically via a temporary file.
func SaveState(stateDir string, st State) error {
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return fmt.Errorf("create state dir %s: %w", stateDir, err)
	}
	st.Version = ledgerVersion
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state ledger: %w", err)
	}
	raw = append(raw, '\n')

	dest := StatePath(stateDir)
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("write temp state ledger: %w", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("commit state ledger: %w", err)
	}
	return nil
}
