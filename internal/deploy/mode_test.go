package deploy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

func TestModeFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if m, err := ReadMode(dir); err != nil || m != "" {
		t.Fatalf("ReadMode on empty dir = %q, %v; want \"\", nil", m, err)
	}
	if err := WriteMode(dir, umbra.ModeWork); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(ModePath(dir))
	if string(raw) != "work\n" {
		t.Fatalf("mode file = %q; want one plain line, readable from zsh and Python", raw)
	}
	if m, err := ReadMode(dir); err != nil || m != umbra.ModeWork {
		t.Fatalf("ReadMode = %q, %v; want work", m, err)
	}
	if err := RemoveMode(dir); err != nil {
		t.Fatal(err)
	}
	if m, _ := ReadMode(dir); m != "" {
		t.Fatalf("after RemoveMode, ReadMode = %q", m)
	}
}

func TestReadModeRejectsGarbage(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(ModePath(dir), []byte("admin\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadMode(dir); err == nil {
		t.Fatal("ReadMode accepted an invalid Mode")
	}
}

func TestLedgerV1ProfileIsReadAsLegacyAndNotWrittenBack(t *testing.T) {
	dir := t.TempDir()
	v1 := `{"version":1,"profile":"work","theme":"lux","entries":{}}`
	if err := os.WriteFile(StatePath(dir), []byte(v1), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := LoadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.LegacyMode != umbra.ModeWork || st.Theme != umbra.ThemeLux {
		t.Fatalf("LegacyMode=%q Theme=%q", st.LegacyMode, st.Theme)
	}
	if err := SaveState(dir, st); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(StatePath(dir))
	if strings.Contains(string(raw), `"profile"`) {
		t.Fatalf("the ledger still records a Mode (ADR 0055):\n%s", raw)
	}
}

func TestPruneRemovesOnlyUnkeptEntriesAndRestoresBackups(t *testing.T) {
	home, state := t.TempDir(), t.TempDir()
	keep := filepath.Join(home, "keep.conf")
	gone := filepath.Join(home, "gone.conf")
	// gone.conf existed before Umbra: Apply backs it up, Prune must restore it.
	if err := os.WriteFile(gone, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	items := []Item{
		{ID: "cfg:keep", Component: "shell", SourceLabel: "config/keep", DestPath: keep, Content: []byte("k\n")},
		{ID: "cfg:gone", Component: "ai", SourceLabel: "config/gone", DestPath: gone, Content: []byte("g\n")},
	}
	if _, err := Apply(state, umbra.ThemeUmbra, items, Options{}); err != nil {
		t.Fatal(err)
	}

	dry, err := Prune(state, map[string]bool{"cfg:keep": true}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(dry.Removed) != 1 || dry.Removed[0] != gone {
		t.Fatalf("dry-run Removed = %v", dry.Removed)
	}
	if b, _ := os.ReadFile(gone); string(b) != "g\n" {
		t.Fatal("dry run changed the disk")
	}

	res, err := Prune(state, map[string]bool{"cfg:keep": true}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Restored) != 1 {
		t.Fatalf("Restored = %v", res.Restored)
	}
	if b, _ := os.ReadFile(gone); string(b) != "mine\n" {
		t.Fatalf("gone.conf = %q; want the user's own file back", b)
	}
	if b, _ := os.ReadFile(keep); string(b) != "k\n" {
		t.Fatal("Prune touched a kept file")
	}
	st, _ := LoadState(state)
	if _, ok := st.Entries["cfg:gone"]; ok {
		t.Fatal("pruned entry still in the ledger")
	}
	if _, ok := st.Entries["cfg:keep"]; !ok {
		t.Fatal("kept entry left the ledger")
	}
}

func TestPruneRefusesLocallyModifiedCopy(t *testing.T) {
	home, state := t.TempDir(), t.TempDir()
	dest := filepath.Join(home, "x.conf")
	items := []Item{{ID: "cfg:x", Component: "ai", SourceLabel: "config/x", DestPath: dest, Content: []byte("x\n")}}
	if _, err := Apply(state, umbra.ThemeUmbra, items, Options{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte("edited by hand\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Prune(state, nil, false); err == nil {
		t.Fatal("Prune removed a file the user edited")
	}
	if b, _ := os.ReadFile(dest); string(b) != "edited by hand\n" {
		t.Fatal("the edited file changed")
	}
}

func TestUninstallRemovesTheModeFile(t *testing.T) {
	state := t.TempDir()
	if err := WriteMode(state, umbra.ModePersonal); err != nil {
		t.Fatal(err)
	}
	if _, err := Uninstall(state); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ModePath(state)); !os.IsNotExist(err) {
		t.Fatal("uninstall left the Mode behind")
	}
}
