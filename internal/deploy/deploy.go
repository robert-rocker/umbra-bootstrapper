package deploy

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// Item describes one desired config file to deploy.
type Item struct {
	ID            string
	Component     string
	SourceLabel   string // logical source (e.g. "config/starship/starship.toml")
	SourcePath    string // optional absolute file path on disk (for symlinks)
	Content       []byte // desired file bytes
	DestPath      string // resolved absolute destination path
	PreferSymlink bool   // attempt symlink when SourcePath != "" and content matches source
}

// Options controls deployment behavior.
type Options struct {
	DryRun      bool
	Force       bool
	SymlinkFunc func(oldname, newname string) error // defaults to os.Symlink
}

// DeployResult summarizes one Apply invocation.
type DeployResult struct {
	Changed   int
	Unchanged int
	BackedUp  int
	Entries   []Entry
}

// ExpandPath resolves ~ and Windows environment placeholders against explicit directories.
func ExpandPath(pattern, home, appData, localAppData, xdgConfig string) string {
	p := strings.TrimSpace(pattern)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		p = filepath.Join(home, p[2:])
	} else if p == "~" {
		p = home
	}
	if xdgConfig != "" {
		p = strings.ReplaceAll(p, "$XDG_CONFIG_HOME", xdgConfig)
	}
	if home != "" {
		p = strings.ReplaceAll(p, "%USERPROFILE%", home)
	}
	if appData != "" {
		p = strings.ReplaceAll(p, "%APPDATA%", appData)
	} else if home != "" {
		p = strings.ReplaceAll(p, "%APPDATA%", filepath.Join(home, "AppData", "Roaming"))
	}
	if localAppData != "" {
		p = strings.ReplaceAll(p, "%LOCALAPPDATA%", localAppData)
	} else if home != "" {
		p = strings.ReplaceAll(p, "%LOCALAPPDATA%", filepath.Join(home, "AppData", "Local"))
	}
	return filepath.Clean(filepath.FromSlash(strings.ReplaceAll(p, `\`, "/")))
}

// Diff compares desired items against disk and the state ledger without writing anything.
func Diff(stateDir string, items []Item) ([]umbra.DiffEntry, error) {
	st, err := LoadState(stateDir)
	if err != nil {
		return nil, err
	}

	out := make([]umbra.DiffEntry, 0, len(items))
	for _, it := range items {
		wantHash := sha256Hex(it.Content)
		entry, managed := st.Entries[it.ID]

		info, lerr := os.Lstat(it.DestPath)
		if errors.Is(lerr, os.ErrNotExist) {
			out = append(out, umbra.DiffEntry{
				ID:        it.ID,
				Component: it.Component,
				Dest:      it.DestPath,
				Status:    "create",
				Detail:    "destination does not exist",
			})
			continue
		}
		if lerr != nil {
			return nil, fmt.Errorf("stat %s: %w", it.DestPath, lerr)
		}

		// Symlink check
		if info.Mode()&os.ModeSymlink != 0 && it.PreferSymlink && it.SourcePath != "" {
			if target, err := os.Readlink(it.DestPath); err == nil && filepath.Clean(target) == filepath.Clean(it.SourcePath) {
				out = append(out, umbra.DiffEntry{
					ID:        it.ID,
					Component: it.Component,
					Dest:      it.DestPath,
					Status:    "unchanged",
					Detail:    "symlink up to date",
				})
				continue
			}
		}

		diskBytes, rerr := os.ReadFile(it.DestPath)
		if rerr != nil {
			out = append(out, umbra.DiffEntry{
				ID:        it.ID,
				Component: it.Component,
				Dest:      it.DestPath,
				Status:    "update",
				Detail:    "destination unreadable or broken link",
			})
			continue
		}
		diskHash := sha256Hex(diskBytes)
		if diskHash == wantHash {
			out = append(out, umbra.DiffEntry{
				ID:        it.ID,
				Component: it.Component,
				Dest:      it.DestPath,
				Status:    "unchanged",
				Detail:    "content matches",
			})
			continue
		}

		if managed && entry.Mode == ModeCopy && entry.SHA256 != "" && diskHash != entry.SHA256 {
			out = append(out, umbra.DiffEntry{
				ID:        it.ID,
				Component: it.Component,
				Dest:      it.DestPath,
				Status:    "conflict",
				Detail:    "modified locally since last apply (use --force to overwrite)",
			})
			continue
		}

		detail := "content differs"
		if !managed {
			detail = "existing unmanaged file (will be backed up)"
		}
		out = append(out, umbra.DiffEntry{
			ID:        it.ID,
			Component: it.Component,
			Dest:      it.DestPath,
			Status:    "update",
			Detail:    detail,
		})
	}
	return out, nil
}

// Apply deploys all items idempotently, backing up unmanaged files and falling
// back from symlink to hash-tracked managed copy when symlinks are unavailable.
func Apply(stateDir string, theme umbra.ThemeVariant, items []Item, opts Options) (DeployResult, error) {
	st, err := LoadState(stateDir)
	if err != nil {
		return DeployResult{}, err
	}
	symlinkFn := opts.SymlinkFunc
	if symlinkFn == nil {
		symlinkFn = os.Symlink
	}

	var res DeployResult
	st.Theme = theme

	for _, it := range items {
		wantHash := sha256Hex(it.Content)
		prev, managed := st.Entries[it.ID]

		info, lerr := os.Lstat(it.DestPath)
		exists := lerr == nil
		if lerr != nil && !errors.Is(lerr, os.ErrNotExist) {
			return res, fmt.Errorf("stat %s: %w", it.DestPath, lerr)
		}

		// Already satisfied?
		if exists {
			if info.Mode()&os.ModeSymlink != 0 && it.PreferSymlink && it.SourcePath != "" {
				if target, err := os.Readlink(it.DestPath); err == nil && filepath.Clean(target) == filepath.Clean(it.SourcePath) {
					entry := Entry{
						ID:         it.ID,
						Component:  it.Component,
						Source:     it.SourceLabel,
						Dest:       it.DestPath,
						Mode:       ModeSymlink,
						SHA256:     wantHash,
						BackupPath: prev.BackupPath,
					}
					st.Entries[it.ID] = entry
					res.Unchanged++
					res.Entries = append(res.Entries, entry)
					continue
				}
			}
			if diskBytes, err := os.ReadFile(it.DestPath); err == nil {
				diskHash := sha256Hex(diskBytes)
				if diskHash == wantHash && (!it.PreferSymlink || info.Mode()&os.ModeSymlink == 0) {
					mode := ModeCopy
					if info.Mode()&os.ModeSymlink != 0 {
						mode = ModeSymlink
					}
					entry := Entry{
						ID:         it.ID,
						Component:  it.Component,
						Source:     it.SourceLabel,
						Dest:       it.DestPath,
						Mode:       mode,
						SHA256:     wantHash,
						BackupPath: prev.BackupPath,
					}
					st.Entries[it.ID] = entry
					res.Unchanged++
					res.Entries = append(res.Entries, entry)
					continue
				}
				if managed && prev.Mode == ModeCopy && prev.SHA256 != "" && diskHash != prev.SHA256 && !opts.Force {
					return res, fmt.Errorf("conflict on %s: file was modified locally since last apply (pass --force to overwrite)", it.DestPath)
				}
			}
		}

		if opts.DryRun {
			res.Changed++
			continue
		}

		if err := os.MkdirAll(filepath.Dir(it.DestPath), 0o755); err != nil {
			return res, fmt.Errorf("create parent dir for %s: %w", it.DestPath, err)
		}

		backupPath := prev.BackupPath
		if exists && !managed {
			bp, err := createBackup(stateDir, it.ID, it.DestPath)
			if err != nil {
				return res, err
			}
			backupPath = bp
			res.BackedUp++
		}

		// Replace destination atomically/safely.
		if exists {
			if err := os.Remove(it.DestPath); err != nil {
				return res, fmt.Errorf("remove existing %s: %w", it.DestPath, err)
			}
		}

		mode := ModeCopy
		if it.PreferSymlink && it.SourcePath != "" {
			if err := symlinkFn(it.SourcePath, it.DestPath); err == nil {
				mode = ModeSymlink
			} else {
				// Graceful fallback (e.g. Windows without Developer Mode symlink privilege).
				if err := writeAtomic(it.DestPath, it.Content); err != nil {
					return res, err
				}
				mode = ModeCopy
			}
		} else {
			if err := writeAtomic(it.DestPath, it.Content); err != nil {
				return res, err
			}
		}

		entry := Entry{
			ID:         it.ID,
			Component:  it.Component,
			Source:     it.SourceLabel,
			Dest:       it.DestPath,
			Mode:       mode,
			SHA256:     wantHash,
			BackupPath: backupPath,
		}
		st.Entries[it.ID] = entry
		res.Changed++
		res.Entries = append(res.Entries, entry)
	}

	if !opts.DryRun {
		if err := SaveState(stateDir, st); err != nil {
			return res, err
		}
	}
	return res, nil
}

// Uninstall removes all Umbra-managed files recorded in state.json, restores
// any backups, and deletes the state ledger and the Mode record (ADR 0055).
func Uninstall(stateDir string) (umbra.UninstallResult, error) {
	st, err := LoadState(stateDir)
	if err != nil {
		return umbra.UninstallResult{}, err
	}

	ids := make([]string, 0, len(st.Entries))
	for id := range st.Entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	var res umbra.UninstallResult
	for _, id := range ids {
		entry := st.Entries[id]
		_, statErr := os.Lstat(entry.Dest)
		_, bakErr := os.Stat(entry.BackupPath)
		if err := removeEntry(entry); err != nil {
			return res, err
		}
		if statErr == nil {
			res.Removed = append(res.Removed, entry.Dest)
		}
		if entry.BackupPath != "" && bakErr == nil {
			res.Restored = append(res.Restored, entry.Dest)
		}
	}

	if err := RemoveMode(stateDir); err != nil {
		return res, err
	}
	if err := os.Remove(StatePath(stateDir)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return res, fmt.Errorf("remove state ledger: %w", err)
	}
	return res, nil
}

func createBackup(stateDir, id, destPath string) (string, error) {
	data, err := os.ReadFile(destPath)
	if err != nil {
		return "", fmt.Errorf("read %s for backup: %w", destPath, err)
	}
	backupDir := filepath.Join(stateDir, "backups")
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return "", fmt.Errorf("create backup dir: %w", err)
	}
	safeID := strings.NewReplacer(":", "_", "/", "_", `\`, "_").Replace(id)
	shortHash := sha256Hex(data)[:8]
	bp := filepath.Join(backupDir, fmt.Sprintf("%s-%s.bak", safeID, shortHash))
	if err := writeAtomic(bp, data); err != nil {
		return "", fmt.Errorf("write backup %s: %w", bp, err)
	}
	return bp, nil
}

func writeAtomic(dest string, data []byte) error {
	tmp := dest + ".umbra.tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write temp file %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename %s -> %s: %w", tmp, dest, err)
	}
	return nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
