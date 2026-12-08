package runtime

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/robert-rocker/umbra/manifests"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

var wslProbe = stubProbe{
	goos: "linux", goarch: "amd64",
	files: map[string]string{"/etc/os-release": "ID=ubuntu\n", "/proc/version": "WSL2"},
	bins:  map[string]bool{"apt-get": true, "git": true, "mise": true, "opencode": true},
}

var quiet = umbra.ApplyOptions{SkipPackages: true, SkipTools: true}

// personalOnlyManifests copies the embedded manifests and adds a config that only the personal
// Mode selects (component "ai", not work-safe), so a change to work has a file to remove.
func personalOnlyManifests(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, manifests.FS); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "configs.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var cat map[string][]map[string]any
	if err := json.Unmarshal(raw, &cat); err != nil {
		t.Fatal(err)
	}
	cat["configs"] = append(cat["configs"], map[string]any{
		"id": "ai-notes", "component": "ai", "source": "config/fastfetch/config.jsonc",
		"destinations": map[string]string{"default": "~/.config/ai-notes/config.jsonc"},
		"work_safe":    false, "description": "a personal-only file for the test",
	})
	out, _ := json.Marshal(cat)
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func newModeEngine(t *testing.T, manifestDir string) (umbra.Engine, string, string) {
	t.Helper()
	tmp := t.TempDir()
	home, state := filepath.Join(tmp, "home"), filepath.Join(tmp, "state")
	eng, err := NewEngine(Options{Probe: wslProbe, Runner: &noopRunner{}, HomeDir: home, StateDir: state, ManifestDir: manifestDir})
	if err != nil {
		t.Fatal(err)
	}
	return eng, home, state
}

func readModeFile(t *testing.T, state string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(state, "mode"))
	if err != nil {
		return ""
	}
	return string(b)
}

func TestNoModeAndNoneNamedIsRefused(t *testing.T) {
	eng, _, state := newModeEngine(t, "")
	sel := umbra.Selection{Theme: umbra.ThemeUmbra}
	if _, err := eng.Apply(sel, quiet, nil); !errors.Is(err, umbra.ErrNoMode) {
		t.Fatalf("Apply err = %v; want ErrNoMode", err)
	}
	if _, err := eng.Diff(sel); !errors.Is(err, umbra.ErrNoMode) {
		t.Fatalf("Diff err = %v; want ErrNoMode", err)
	}
	if _, err := eng.Doctor(sel); !errors.Is(err, umbra.ErrNoMode) {
		t.Fatalf("Doctor err = %v; want ErrNoMode", err)
	}
	if readModeFile(t, state) != "" {
		t.Fatal("a refused command recorded a Mode")
	}
}

func TestFirstApplyRecordsTheModeAndLaterCommandsUseIt(t *testing.T) {
	eng, _, state := newModeEngine(t, "")
	if _, err := eng.Apply(umbra.Selection{Mode: umbra.ModeWork}, umbra.ApplyOptions{SkipPackages: true, SkipTools: true, DryRun: true}, nil); err != nil {
		t.Fatal(err)
	}
	if readModeFile(t, state) != "" {
		t.Fatal("a dry run recorded a Mode")
	}
	if _, err := eng.Apply(umbra.Selection{Mode: umbra.ModeWork}, quiet, nil); err != nil {
		t.Fatal(err)
	}
	if got := readModeFile(t, state); got != "work\n" {
		t.Fatalf("mode file = %q; want work", got)
	}
	st, err := eng.Mode()
	if err != nil || st.Mode != umbra.ModeWork {
		t.Fatalf("Mode() = %+v, %v", st, err)
	}
	rep, err := eng.Doctor(umbra.Selection{})
	if err != nil || rep.Mode != umbra.ModeWork {
		t.Fatalf("Doctor with no Mode named = %q, %v; want the stored work", rep.Mode, err)
	}
	d, err := eng.Diff(umbra.Selection{})
	if err != nil || d.Selection.Mode != umbra.ModeWork {
		t.Fatalf("Diff with no Mode named = %q, %v", d.Selection.Mode, err)
	}
}

func TestAnotherModeIsRefusedExceptByPlanAndChangeMode(t *testing.T) {
	eng, _, state := newModeEngine(t, "")
	if _, err := eng.Apply(umbra.Selection{Mode: umbra.ModeWork}, quiet, nil); err != nil {
		t.Fatal(err)
	}
	personal := umbra.Selection{Mode: umbra.ModePersonal}
	var mm umbra.ModeMismatchError
	if _, err := eng.Apply(personal, quiet, nil); !errors.As(err, &mm) || mm.Stored != umbra.ModeWork {
		t.Fatalf("Apply in another Mode: err = %v; want ModeMismatchError", err)
	}
	if _, err := eng.Diff(personal); !errors.As(err, &mm) {
		t.Fatalf("Diff in another Mode: err = %v", err)
	}
	if _, err := eng.Doctor(personal); !errors.As(err, &mm) {
		t.Fatalf("Doctor in another Mode: err = %v", err)
	}
	if p, err := eng.Plan(personal); err != nil || p.Selection.Mode != umbra.ModePersonal {
		t.Fatalf("Plan is a preview and takes any Mode: %v", err)
	}
	if got := readModeFile(t, state); got != "work\n" {
		t.Fatalf("the Mode changed to %q without ChangeMode", got)
	}
}

func TestChangeModeShowsThenAppliesRemovesAndRecords(t *testing.T) {
	eng, home, state := newModeEngine(t, personalOnlyManifests(t))
	if _, err := eng.Apply(umbra.Selection{Mode: umbra.ModePersonal}, quiet, nil); err != nil {
		t.Fatal(err)
	}
	aiFile := filepath.Join(home, ".config", "ai-notes", "config.jsonc")
	if _, err := os.Stat(aiFile); err != nil {
		t.Fatalf("personal apply did not deploy the personal-only file: %v", err)
	}
	// An older `um mode` record next to Umbra's state dir.
	legacy := filepath.Join(filepath.Dir(state), "um", "mode")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("personal\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	work := umbra.Selection{Mode: umbra.ModeWork}
	ch, err := eng.PlanModeChange(work)
	if err != nil {
		t.Fatal(err)
	}
	if ch.From != umbra.ModePersonal || ch.To != umbra.ModeWork || ch.Applied {
		t.Fatalf("PlanModeChange = from %q to %q applied %v", ch.From, ch.To, ch.Applied)
	}
	if !slices.Contains(ch.Remove, aiFile) {
		t.Fatalf("Remove = %v; want the personal-only file", ch.Remove)
	}
	var left []string
	for _, a := range ch.LeftInstalled {
		left = append(left, a.ID)
	}
	if !slices.Contains(left, "tool:mise:opencode") {
		t.Fatalf("LeftInstalled = %v; want the installed personal-only tool opencode", left)
	}
	// --skip-tools skips installing, it does not unselect: tools both Modes select are not "left".
	skipping, err := eng.PlanModeChange(umbra.Selection{Mode: umbra.ModeWork, SkipTools: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(skipping.LeftInstalled) != len(ch.LeftInstalled) {
		t.Fatalf("with SkipTools, LeftInstalled = %d entries; want the same %d as without", len(skipping.LeftInstalled), len(ch.LeftInstalled))
	}
	if _, err := os.Stat(aiFile); err != nil || readModeFile(t, state) != "personal\n" {
		t.Fatal("PlanModeChange changed the environment")
	}

	done, err := eng.ChangeMode(work, quiet, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !done.Applied || done.Result == nil {
		t.Fatalf("ChangeMode result: %+v", done)
	}
	if _, err := os.Stat(aiFile); !os.IsNotExist(err) {
		t.Fatal("the personal-only file is still there in work Mode")
	}
	if got := readModeFile(t, state); got != "work\n" {
		t.Fatalf("mode file = %q; want work", got)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatal("the legacy um mode record was not removed")
	}
	if d, err := eng.Diff(umbra.Selection{}); err != nil || d.PendingCount() != 0 {
		t.Fatalf("after the change, Diff = %d pending, %v", d.PendingCount(), err)
	}
}

func TestChangeModeOnAnEnvironmentWithoutOne(t *testing.T) {
	eng, _, state := newModeEngine(t, "")
	ch, err := eng.ChangeMode(umbra.Selection{Mode: umbra.ModeWork}, quiet, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ch.From != "" || ch.To != umbra.ModeWork || readModeFile(t, state) != "work\n" {
		t.Fatalf("ChangeMode from nothing: %+v, file %q", ch, readModeFile(t, state))
	}
}

func TestModeListsLegacyRecords(t *testing.T) {
	eng, _, state := newModeEngine(t, "")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "state.json"), []byte(`{"version":1,"profile":"work","entries":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(filepath.Dir(state), "um", "mode")
	_ = os.MkdirAll(filepath.Dir(legacy), 0o755)
	if err := os.WriteFile(legacy, []byte("personal\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := eng.Mode()
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode != "" || len(st.Legacy) != 2 {
		t.Fatalf("Mode() = %+v; want no Mode and two legacy records", st)
	}
	// Legacy records are never adopted on their own.
	if _, err := eng.Diff(umbra.Selection{}); !errors.Is(err, umbra.ErrNoMode) {
		t.Fatalf("Diff err = %v; want ErrNoMode despite the legacy records", err)
	}
}
