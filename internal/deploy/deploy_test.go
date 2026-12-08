package deploy

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

func TestApplyIdempotentBackupConflictAndUninstall(t *testing.T) {
	tmp := t.TempDir()
	stateDir := filepath.Join(tmp, "state")
	destA := filepath.Join(tmp, "home", ".config", "starship.toml")
	destB := filepath.Join(tmp, "home", ".zshrc")

	// Pre-existing unmanaged file that must be backed up and restored on uninstall.
	if err := os.MkdirAll(filepath.Dir(destB), 0o755); err != nil {
		t.Fatal(err)
	}
	origZshrc := "# user original zshrc\n"
	if err := os.WriteFile(destB, []byte(origZshrc), 0o644); err != nil {
		t.Fatal(err)
	}

	items := []Item{
		{ID: "cfg:starship", Component: "prompt", SourceLabel: "config/starship/starship.toml", Content: []byte("palette = 'umbra'\n"), DestPath: destA},
		{ID: "cfg:zsh", Component: "shell", SourceLabel: "config/zsh/zshrc", Content: []byte("# umbra zshrc\n"), DestPath: destB},
	}

	// 1. Initial diff shows create + update.
	diffs, err := Diff(stateDir, items)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if diffs[0].Status != "create" || diffs[1].Status != "update" {
		t.Fatalf("unexpected initial diffs: %+v", diffs)
	}

	// 2. First apply creates A, backs up and replaces B.
	res1, err := Apply(stateDir, umbra.ThemeUmbra, items, Options{})
	if err != nil {
		t.Fatalf("Apply 1: %v", err)
	}
	if res1.Changed != 2 || res1.BackedUp != 1 {
		t.Fatalf("unexpected res1: %+v", res1)
	}

	// 3. Second diff & apply must be 100% idempotent (0 changes).
	diffs2, err := Diff(stateDir, items)
	if err != nil {
		t.Fatalf("Diff 2: %v", err)
	}
	for _, d := range diffs2 {
		if d.Status != "unchanged" {
			t.Fatalf("expected unchanged after apply, got %+v", d)
		}
	}
	res2, err := Apply(stateDir, umbra.ThemeUmbra, items, Options{})
	if err != nil {
		t.Fatalf("Apply 2: %v", err)
	}
	if res2.Changed != 0 || res2.Unchanged != 2 {
		t.Fatalf("expected 0 changed on re-apply, got %+v", res2)
	}

	// 4. Local user modification triggers conflict unless --force is set.
	if err := os.WriteFile(destA, []byte("# user hand edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(stateDir, umbra.ThemeUmbra, items, Options{}); err == nil {
		t.Fatal("expected conflict error when managed file was edited locally")
	}
	if _, err := Apply(stateDir, umbra.ThemeUmbra, items, Options{Force: true}); err != nil {
		t.Fatalf("Apply --force should succeed: %v", err)
	}

	// 5. Uninstall removes managed files and restores original ~/.zshrc backup.
	ures, err := Uninstall(stateDir)
	if err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if len(ures.Removed) != 2 || len(ures.Restored) != 1 {
		t.Fatalf("unexpected uninstall result: %+v", ures)
	}
	if _, err := os.Stat(destA); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be removed", destA)
	}
	gotZshrc, err := os.ReadFile(destB)
	if err != nil || string(gotZshrc) != origZshrc {
		t.Fatalf("expected backup restored (%q), got %q err=%v", origZshrc, string(gotZshrc), err)
	}
}

func TestSymlinkFallbackToManagedCopy(t *testing.T) {
	tmp := t.TempDir()
	stateDir := filepath.Join(tmp, "state")
	src := filepath.Join(tmp, "src.toml")
	dest := filepath.Join(tmp, "dest.toml")
	content := []byte("palette = 'void'\n")
	if err := os.WriteFile(src, content, 0o644); err != nil {
		t.Fatal(err)
	}

	items := []Item{{
		ID: "cfg:test", Component: "prompt", SourceLabel: "src.toml",
		SourcePath: src, Content: content, DestPath: dest, PreferSymlink: true,
	}}

	// Simulate Windows without Developer Mode symlink privilege.
	res, err := Apply(stateDir, umbra.ThemeVoid, items, Options{
		SymlinkFunc: func(string, string) error { return errors.New("privilege not held") },
	})
	if err != nil {
		t.Fatalf("Apply fallback failed: %v", err)
	}
	if len(res.Entries) != 1 || res.Entries[0].Mode != ModeCopy {
		t.Fatalf("expected ModeCopy fallback, got %+v", res.Entries)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != string(content) {
		t.Fatalf("fallback copy mismatch: got %q err=%v", string(got), err)
	}
}

func TestMarkedBlockIdempotencyAndRemoval(t *testing.T) {
	tmp := t.TempDir()
	profile := filepath.Join(tmp, "Microsoft.PowerShell_profile.ps1")
	initial := "# my custom pwsh line\nSet-Alias ll Get-ChildItem\n"
	if err := os.WriteFile(profile, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	body := "Invoke-Expression (& starship init powershell)"
	changed1, err := UpsertMarkedBlock(profile, DefaultMarkerStart, DefaultMarkerEnd, body)
	if err != nil || !changed1 {
		t.Fatalf("Upsert 1: changed=%v err=%v", changed1, err)
	}
	changed2, err := UpsertMarkedBlock(profile, DefaultMarkerStart, DefaultMarkerEnd, body)
	if err != nil || changed2 {
		t.Fatalf("Upsert 2 should be idempotent: changed=%v err=%v", changed2, err)
	}

	got, _ := os.ReadFile(profile)
	if !strings.Contains(string(got), "Set-Alias ll") || !strings.Contains(string(got), body) {
		t.Fatalf("unexpected profile content:\n%s", string(got))
	}

	removed, err := RemoveMarkedBlock(profile, DefaultMarkerStart, DefaultMarkerEnd)
	if err != nil || !removed {
		t.Fatalf("RemoveMarkedBlock: removed=%v err=%v", removed, err)
	}
	after, _ := os.ReadFile(profile)
	if strings.Contains(string(after), DefaultMarkerStart) || !strings.Contains(string(after), "Set-Alias ll") {
		t.Fatalf("unexpected content after removal:\n%s", string(after))
	}
}
