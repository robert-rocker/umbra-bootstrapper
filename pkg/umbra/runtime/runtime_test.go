package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

type noopRunner struct {
	calls []string
}

func (n *noopRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	n.calls = append(n.calls, name+" "+strings.Join(args, " "))
	return "", nil
}

func (n *noopRunner) LookPath(string) bool { return true }

type stubProbe struct {
	goos   string
	goarch string
	env    map[string]string
	files  map[string]string
	dirs   map[string]bool
	bins   map[string]bool
	home   string
}

func (s stubProbe) GOOS() string   { return s.goos }
func (s stubProbe) GOARCH() string { return s.goarch }
func (s stubProbe) Getenv(k string) string {
	return s.env[k]
}
func (s stubProbe) ReadFile(p string) ([]byte, error) {
	if v, ok := s.files[p]; ok {
		return []byte(v), nil
	}
	return nil, errors.New("not found")
}
func (s stubProbe) DirExists(p string) bool      { return s.dirs[p] }
func (s stubProbe) LookPath(c string) bool       { return s.bins[c] }
func (s stubProbe) UserHomeDir() (string, error) { return s.home, nil }

func TestNewEngineEmbeddedManifestsAcrossTargets(t *testing.T) {
	probes := []struct {
		name       string
		probe      stubProbe
		wantTarget umbra.Target
	}{
		{
			name: "linux wsl",
			probe: stubProbe{
				goos: "linux", goarch: "amd64", home: "/home/tester",
				files: map[string]string{
					"/etc/os-release": "ID=ubuntu\n",
					"/proc/version":   "microsoft-standard-WSL2",
				},
				bins: map[string]bool{"apt-get": true, "git": true, "mise": true},
			},
			wantTarget: umbra.TargetWSL,
		},
		{
			name: "macos",
			probe: stubProbe{
				goos: "darwin", goarch: "arm64", home: "/tmp/tester",
				bins: map[string]bool{"brew": true, "git": true, "mise": true},
			},
			wantTarget: umbra.TargetMacOS,
		},
		{
			name: "windows",
			probe: stubProbe{
				goos: "windows", goarch: "amd64", home: `C:\Dev\tester`,
				bins: map[string]bool{"winget": true, "pwsh": true, "git": true, "mise": true},
			},
			wantTarget: umbra.TargetWindows,
		},
	}

	for _, tc := range probes {
		t.Run(tc.name, func(t *testing.T) {
			eng, err := NewEngine(Options{Probe: tc.probe})
			if err != nil {
				t.Fatalf("NewEngine: %v", err)
			}
			env, err := eng.Detect()
			if err != nil {
				t.Fatalf("Detect: %v", err)
			}
			if env.Target != tc.wantTarget {
				t.Fatalf("Target=%q want %q", env.Target, tc.wantTarget)
			}
			plan, err := eng.Plan(umbra.Selection{Mode: umbra.ModePersonal, Theme: umbra.ThemeUmbra})
			if err != nil {
				t.Fatalf("Plan: %v", err)
			}
			if len(plan.Actions) == 0 {
				t.Fatal("expected non-empty plan actions")
			}
			rep, err := eng.Doctor(umbra.Selection{Mode: umbra.ModeWork})
			if err != nil {
				t.Fatalf("Doctor: %v", err)
			}
			if !rep.OK() {
				t.Fatalf("expected healthy doctor report, got %+v", rep.Checks)
			}
		})
	}
}

func TestApplyDiffIdempotencyAndUninstallLifecycle(t *testing.T) {
	targets := []struct {
		name  string
		probe stubProbe
	}{
		{
			name: "linux-wsl",
			probe: stubProbe{
				goos: "linux", goarch: "amd64",
				files: map[string]string{"/etc/os-release": "ID=ubuntu\n", "/proc/version": "WSL2"},
				bins:  map[string]bool{"apt-get": true, "git": true, "mise": true},
			},
		},
		{
			name: "windows-powershell",
			probe: stubProbe{
				goos: "windows", goarch: "amd64",
				bins: map[string]bool{"winget": true, "pwsh": true, "git": true, "mise": true},
			},
		},
		{
			name: "macos",
			probe: stubProbe{
				goos: "darwin", goarch: "arm64",
				bins: map[string]bool{"brew": true, "git": true, "mise": true},
			},
		},
	}

	for _, tc := range targets {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			home := filepath.Join(tmp, "home")
			state := filepath.Join(tmp, "state")
			runner := &noopRunner{}

			eng, err := NewEngine(Options{
				Probe:    tc.probe,
				Runner:   runner,
				HomeDir:  home,
				StateDir: state,
			})
			if err != nil {
				t.Fatalf("NewEngine: %v", err)
			}

			sel := umbra.Selection{Mode: umbra.ModeWork, Theme: umbra.ThemeLux, SkipTools: true}
			opts := umbra.ApplyOptions{SkipPackages: true, SkipTools: true}

			// 1. Apply deploys configs.
			res1, err := eng.Apply(sel, opts, nil)
			if err != nil {
				t.Fatalf("Apply 1: %v", err)
			}
			if res1.ConfigsChanged == 0 {
				t.Fatalf("expected configs changed > 0, got %+v", res1)
			}

			// 2. Diff reports 0 pending.
			diff, err := eng.Diff(sel)
			if err != nil {
				t.Fatalf("Diff: %v", err)
			}
			if diff.PendingCount() != 0 {
				t.Fatalf("expected 0 pending after apply, got %+v", diff.Entries)
			}

			// 3. Re-apply is idempotent (0 changed).
			res2, err := eng.Apply(sel, opts, nil)
			if err != nil {
				t.Fatalf("Apply 2: %v", err)
			}
			if res2.ConfigsChanged != 0 {
				t.Fatalf("expected 0 configs changed on re-apply, got %+v", res2)
			}

			// 4. Uninstall cleans all managed files and state.json.
			ures, err := eng.Uninstall(nil)
			if err != nil {
				t.Fatalf("Uninstall: %v", err)
			}
			if len(ures.Removed) != res1.ConfigsChanged {
				t.Fatalf("expected %d removed, got %d", res1.ConfigsChanged, len(ures.Removed))
			}
			if _, err := os.Stat(filepath.Join(state, "state.json")); !os.IsNotExist(err) {
				t.Fatalf("expected state.json removed after uninstall")
			}
		})
	}
}
