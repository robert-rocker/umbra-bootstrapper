package deploy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// DefaultMarkerStart and DefaultMarkerEnd delimit Umbra-managed blocks in user profiles ($PROFILE).
	DefaultMarkerStart = "# >>> umbra >>>"
	DefaultMarkerEnd   = "# <<< umbra <<<"
)

// UpsertMarkedBlock inserts or replaces a marked block in destPath without
// disturbing surrounding user lines. Returns changed=false when already identical.
func UpsertMarkedBlock(destPath, markerStart, markerEnd, body string) (bool, error) {
	block := strings.TrimRight(markerStart+"\n"+strings.TrimSpace(body)+"\n"+markerEnd, "\n") + "\n"

	var existing string
	raw, err := os.ReadFile(destPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("read %s: %w", destPath, err)
	}
	if err == nil {
		existing = strings.ReplaceAll(string(raw), "\r\n", "\n")
	}

	var updated string
	startIdx := strings.Index(existing, markerStart)
	endIdx := strings.Index(existing, markerEnd)
	if startIdx >= 0 && endIdx > startIdx {
		afterEnd := endIdx + len(markerEnd)
		if afterEnd < len(existing) && existing[afterEnd] == '\n' {
			afterEnd++
		}
		updated = existing[:startIdx] + block + existing[afterEnd:]
	} else if existing == "" {
		updated = block
	} else {
		sep := "\n"
		if strings.HasSuffix(existing, "\n") {
			sep = ""
		}
		updated = existing + sep + "\n" + block
	}

	if updated == existing {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return false, fmt.Errorf("create dir for %s: %w", destPath, err)
	}
	if err := writeAtomic(destPath, []byte(updated)); err != nil {
		return false, err
	}
	return true, nil
}

// RemoveMarkedBlock removes an Umbra-managed block from destPath while keeping
// all surrounding user lines intact.
func RemoveMarkedBlock(destPath, markerStart, markerEnd string) (bool, error) {
	raw, err := os.ReadFile(destPath)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", destPath, err)
	}
	existing := strings.ReplaceAll(string(raw), "\r\n", "\n")
	startIdx := strings.Index(existing, markerStart)
	endIdx := strings.Index(existing, markerEnd)
	if startIdx < 0 || endIdx <= startIdx {
		return false, nil
	}
	afterEnd := endIdx + len(markerEnd)
	if afterEnd < len(existing) && existing[afterEnd] == '\n' {
		afterEnd++
	}
	updated := strings.TrimRight(existing[:startIdx], "\n")
	rest := strings.TrimLeft(existing[afterEnd:], "\n")
	if updated != "" && rest != "" {
		updated = updated + "\n\n" + rest
	} else if rest != "" {
		updated = rest
	}
	if updated != "" && !strings.HasSuffix(updated, "\n") {
		updated += "\n"
	}
	if err := writeAtomic(destPath, []byte(updated)); err != nil {
		return false, err
	}
	return true, nil
}
