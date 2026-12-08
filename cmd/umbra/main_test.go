package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

type testProbe struct {
	goos   string
	goarch string
	bins   map[string]bool
	files  map[string]string
}

func (p testProbe) GOOS() string                 { return p.goos }
func (p testProbe) GOARCH() string               { return p.goarch }
func (p testProbe) Getenv(string) string         { return "" }
func (p testProbe) DirExists(string) bool        { return false }
func (p testProbe) LookPath(c string) bool       { return p.bins[c] }
func (p testProbe) UserHomeDir() (string, error) { return "/home/tester", nil }
func (p testProbe) ReadFile(path string) ([]byte, error) {
	if v, ok := p.files[path]; ok {
		return []byte(v), nil
	}
	return nil, errors.New("not found")
}

func factoryFor(p testProbe) engineFactory {
	return func(opts runtime.Options) (umbra.Engine, error) {
		opts.Probe = p
		return runtime.NewEngine(opts)
	}
}

func TestCLIPlanJSON(t *testing.T) {
	var out, errBuf bytes.Buffer
	factory := factoryFor(testProbe{
		goos:   "linux",
		goarch: "amd64",
		files:  map[string]string{"/etc/os-release": "ID=ubuntu\n"},
		bins:   map[string]bool{"apt-get": true, "git": true, "mise": true},
	})

	rc := run([]string{"plan", "--mode", "work", "--theme", "void", "--json"}, &out, &errBuf, factory)
	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	var plan umbra.Plan
	if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if plan.Selection.Mode != umbra.ModeWork || plan.Selection.Theme != umbra.ThemeVoid {
		t.Fatalf("unexpected selection: %+v", plan.Selection)
	}
	if plan.Environment.Target != umbra.TargetLinuxNative {
		t.Fatalf("unexpected target: %q", plan.Environment.Target)
	}
}

func TestCLIDoctorExitCodes(t *testing.T) {
	t.Run("healthy machine exits 0", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		factory := factoryFor(testProbe{
			goos:   "darwin",
			goarch: "arm64",
			bins:   map[string]bool{"brew": true, "git": true, "mise": true},
		})
		rc := run([]string{"doctor", "--mode", "work"}, &out, &errBuf, factory)
		if rc != 0 {
			t.Fatalf("rc=%d stdout=%s stderr=%s", rc, out.String(), errBuf.String())
		}
		if !strings.Contains(out.String(), "Umbra Doctor") {
			t.Fatalf("unexpected output: %s", out.String())
		}
	})

	t.Run("missing git exits 1", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		factory := factoryFor(testProbe{
			goos:   "windows",
			goarch: "amd64",
			bins:   map[string]bool{"winget": true},
		})
		rc := run([]string{"doctor", "--mode", "work", "--json"}, &out, &errBuf, factory)
		if rc != 1 {
			t.Fatalf("expected rc=1 when git missing, got %d", rc)
		}
		var rep umbra.DoctorReport
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
			t.Fatalf("invalid doctor json: %v", err)
		}
		if rep.OK() {
			t.Fatal("expected rep.OK()=false")
		}
	})
}

func TestCLIValidationAndVersion(t *testing.T) {
	var out, errBuf bytes.Buffer
	factory := factoryFor(testProbe{goos: "linux", goarch: "amd64"})

	if rc := run([]string{"plan", "--mode", "invalid"}, &out, &errBuf, factory); rc != 2 {
		t.Fatalf("expected rc=2 for invalid mode, got %d", rc)
	}
	if rc := run([]string{"unknown-cmd"}, &out, &errBuf, factory); rc != 2 {
		t.Fatalf("expected rc=2 for unknown command, got %d", rc)
	}

	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"version", "--json"}, &out, &errBuf, factory); rc != 0 {
		t.Fatalf("version rc=%d stderr=%s", rc, errBuf.String())
	}
	if !strings.Contains(out.String(), Version) {
		t.Fatalf("expected version %q in %q", Version, out.String())
	}
}

func TestCLIThemeVerifyOnRepo(t *testing.T) {
	var out, errBuf bytes.Buffer
	factory := factoryFor(testProbe{goos: "linux", goarch: "amd64"})

	for _, sub := range []string{"check", "drift", "contrast", "validate", "verify"} {
		out.Reset()
		errBuf.Reset()
		rc := run([]string{"theme", sub, "--root", "../.."}, &out, &errBuf, factory)
		if rc != 0 {
			t.Errorf("umbra theme %s failed (rc=%d): stdout=%s stderr=%s", sub, rc, out.String(), errBuf.String())
		}
	}
}

func TestCLIApplyDiffUninstallLifecycle(t *testing.T) {
	tmp := t.TempDir()
	home := tmp + "/home"
	state := tmp + "/state"
	factory := factoryFor(testProbe{
		goos:   "linux",
		goarch: "amd64",
		files:  map[string]string{"/etc/os-release": "ID=ubuntu\n"},
		bins:   map[string]bool{"apt-get": true, "git": true, "mise": true},
	})

	var out, errBuf bytes.Buffer
	// 1. Apply
	rc := run([]string{"apply", "--mode", "work", "--theme", "void", "--skip-packages", "--skip-tools", "--home-dir", home, "--state-dir", state, "--json"}, &out, &errBuf, factory)
	if rc != 0 {
		t.Fatalf("apply rc=%d stderr=%s", rc, errBuf.String())
	}
	var ares umbra.ApplyResult
	if err := json.Unmarshal(out.Bytes(), &ares); err != nil || ares.ConfigsChanged == 0 {
		t.Fatalf("unexpected apply result: err=%v res=%+v", err, ares)
	}

	// 2. Diff must show 0 pending
	out.Reset()
	errBuf.Reset()
	rc = run([]string{"diff", "--mode", "work", "--theme", "void", "--skip-tools", "--home-dir", home, "--state-dir", state, "--json"}, &out, &errBuf, factory)
	if rc != 0 {
		t.Fatalf("diff rc=%d stderr=%s", rc, errBuf.String())
	}
	var drep umbra.DiffReport
	if err := json.Unmarshal(out.Bytes(), &drep); err != nil || drep.PendingCount() != 0 {
		t.Fatalf("expected 0 pending diff: err=%v rep=%+v", err, drep)
	}

	// 3. Re-apply must report 0 changed
	out.Reset()
	errBuf.Reset()
	rc = run([]string{"apply", "--mode", "work", "--theme", "void", "--skip-packages", "--skip-tools", "--home-dir", home, "--state-dir", state, "--json"}, &out, &errBuf, factory)
	if rc != 0 {
		t.Fatalf("re-apply rc=%d stderr=%s", rc, errBuf.String())
	}
	var ares2 umbra.ApplyResult
	if err := json.Unmarshal(out.Bytes(), &ares2); err != nil || ares2.ConfigsChanged != 0 {
		t.Fatalf("expected 0 changed on re-apply: err=%v res=%+v", err, ares2)
	}

	// 4. Uninstall cleans all managed files
	out.Reset()
	errBuf.Reset()
	rc = run([]string{"uninstall", "--home-dir", home, "--state-dir", state, "--json"}, &out, &errBuf, factory)
	if rc != 0 {
		t.Fatalf("uninstall rc=%d stderr=%s", rc, errBuf.String())
	}
	var ures umbra.UninstallResult
	if err := json.Unmarshal(out.Bytes(), &ures); err != nil || len(ures.Removed) != ares.ConfigsChanged {
		t.Fatalf("unexpected uninstall result: err=%v res=%+v", err, ures)
	}
}
