package deploy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// ModePath returns <stateDir>/mode: the one record of the environment's Mode (ADR 0055). It is a
// single plain line so the engine, `um`, the zsh prompt and the Python tools all read it the
// same way, without parsing the ledger.
func ModePath(stateDir string) string {
	return filepath.Join(stateDir, "mode")
}

// ReadMode returns the stored Mode, or "" when none is set. Anything else in the file is an
// error: a broken record must never silently become a default.
func ReadMode(stateDir string) (umbra.Mode, error) {
	raw, err := os.ReadFile(ModePath(stateDir))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read mode %s: %w", ModePath(stateDir), err)
	}
	m, err := umbra.ParseMode(strings.TrimSpace(string(raw)))
	if err != nil {
		return "", fmt.Errorf("%s: %w", ModePath(stateDir), err)
	}
	return m, nil
}

// WriteMode records the environment's Mode atomically.
func WriteMode(stateDir string, m umbra.Mode) error {
	if _, err := umbra.ParseMode(string(m)); err != nil {
		return err
	}
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return fmt.Errorf("create state dir %s: %w", stateDir, err)
	}
	return writeAtomic(ModePath(stateDir), []byte(string(m)+"\n"))
}

// RemoveMode deletes the Mode record; a missing record is not an error.
func RemoveMode(stateDir string) error {
	if err := os.Remove(ModePath(stateDir)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove mode: %w", err)
	}
	return nil
}

// PruneResult lists what Prune removed and which pre-Umbra files it put back.
type PruneResult struct {
	Removed  []string `json:"removed,omitempty"`
	Restored []string `json:"restored,omitempty"`
}

// Prune removes every managed file whose ledger ID is not in keep, restores the backup taken
// when Umbra first replaced it, and drops it from the ledger. It refuses, changing nothing, when
// one of those files was edited by hand since Umbra wrote it. With dryRun it only reports.
func Prune(stateDir string, keep map[string]bool, dryRun bool) (PruneResult, error) {
	st, err := LoadState(stateDir)
	if err != nil {
		return PruneResult{}, err
	}
	var ids []string
	for id := range st.Entries {
		if !keep[id] {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)

	for _, id := range ids {
		e := st.Entries[id]
		if e.Mode != ModeCopy || e.SHA256 == "" {
			continue
		}
		if data, err := os.ReadFile(e.Dest); err == nil && sha256Hex(data) != e.SHA256 {
			return PruneResult{}, fmt.Errorf("%s was edited since Umbra wrote it; move your changes elsewhere, then retry", e.Dest)
		}
	}

	var res PruneResult
	for _, id := range ids {
		e := st.Entries[id]
		if _, err := os.Lstat(e.Dest); err == nil {
			res.Removed = append(res.Removed, e.Dest)
		}
		if e.BackupPath != "" {
			if _, err := os.Stat(e.BackupPath); err == nil {
				res.Restored = append(res.Restored, e.Dest)
			}
		}
		if dryRun {
			continue
		}
		if err := removeEntry(e); err != nil {
			return res, err
		}
		delete(st.Entries, id)
	}
	if dryRun || len(ids) == 0 {
		return res, nil
	}
	return res, SaveState(stateDir, st)
}

// removeEntry deletes a managed file and puts back the user's file it replaced, if any.
func removeEntry(e Entry) error {
	if _, err := os.Lstat(e.Dest); err == nil {
		if err := os.Remove(e.Dest); err != nil {
			return fmt.Errorf("remove managed file %s: %w", e.Dest, err)
		}
	}
	if e.BackupPath == "" {
		return nil
	}
	data, err := os.ReadFile(e.BackupPath)
	if err != nil {
		return nil // no backup left to restore
	}
	if err := os.MkdirAll(filepath.Dir(e.Dest), 0o755); err != nil {
		return fmt.Errorf("restore dir for %s: %w", e.Dest, err)
	}
	if err := writeAtomic(e.Dest, data); err != nil {
		return fmt.Errorf("restore backup %s -> %s: %w", e.BackupPath, e.Dest, err)
	}
	_ = os.Remove(e.BackupPath)
	return nil
}
