package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

func linuxFactory() engineFactory {
	return factoryFor(testProbe{
		goos:   "linux",
		goarch: "amd64",
		files:  map[string]string{"/etc/os-release": "ID=ubuntu\n"},
		bins:   map[string]bool{"apt-get": true, "git": true, "mise": true},
	})
}

func withStdin(t *testing.T, input string) {
	t.Helper()
	old := stdin
	stdin = strings.NewReader(input)
	t.Cleanup(func() { stdin = old })
}

func modeFile(t *testing.T, state string) string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(state, "mode"))
	return string(b)
}

func TestCLIProfileFlagPointsToMode(t *testing.T) {
	for _, args := range [][]string{
		{"plan", "--profile", "work"},
		{"apply", "--profile=personal", "--dry-run"},
		{"doctor", "-profile", "work"},
	} {
		var out, errBuf bytes.Buffer
		if rc := run(args, &out, &errBuf, linuxFactory()); rc != 2 {
			t.Fatalf("%v: rc=%d; want 2", args, rc)
		}
		if !strings.Contains(errBuf.String(), "--profile is now --mode") || !strings.Contains(errBuf.String(), "umbra mode set") {
			t.Fatalf("%v: stderr = %q", args, errBuf.String())
		}
	}
}

func TestCLIApplyWithoutAnyModeIsRefused(t *testing.T) {
	tmp := t.TempDir()
	var out, errBuf bytes.Buffer
	rc := run([]string{"apply", "--skip-packages", "--skip-tools", "--home-dir", tmp + "/home", "--state-dir", tmp + "/state"}, &out, &errBuf, linuxFactory())
	if rc != 1 || !strings.Contains(errBuf.String(), "no Mode") {
		t.Fatalf("rc=%d stderr=%q; want rc 1 and a no-Mode message", rc, errBuf.String())
	}
}

func TestCLIModeShowsTheRecordedMode(t *testing.T) {
	tmp := t.TempDir()
	home, state := tmp+"/home", tmp+"/state"
	dirs := []string{"--home-dir", home, "--state-dir", state}

	var out, errBuf bytes.Buffer
	if rc := run(append([]string{"mode"}, dirs...), &out, &errBuf, linuxFactory()); rc != 1 {
		t.Fatalf("mode with none recorded: rc=%d; want 1", rc)
	}
	if !strings.Contains(out.String(), "no Mode yet") {
		t.Fatalf("stdout = %q", out.String())
	}

	out.Reset()
	if rc := run(append([]string{"apply", "--mode", "work", "--skip-packages", "--skip-tools", "--json"}, dirs...), &out, &errBuf, linuxFactory()); rc != 0 {
		t.Fatalf("apply rc=%d stderr=%s", rc, errBuf.String())
	}
	out.Reset()
	if rc := run(append([]string{"mode", "--json"}, dirs...), &out, &errBuf, linuxFactory()); rc != 0 {
		t.Fatalf("mode rc=%d stderr=%s", rc, errBuf.String())
	}
	var st umbra.ModeStatus
	if err := json.Unmarshal(out.Bytes(), &st); err != nil || st.Mode != umbra.ModeWork {
		t.Fatalf("mode --json = %s (%v)", out.String(), err)
	}

	errBuf.Reset()
	if rc := run(append([]string{"apply", "--mode", "personal", "--skip-packages", "--skip-tools"}, dirs...), &out, &errBuf, linuxFactory()); rc != 1 {
		t.Fatalf("apply in another Mode: rc=%d; want 1", rc)
	}
	if !strings.Contains(errBuf.String(), "umbra mode set personal") {
		t.Fatalf("stderr = %q", errBuf.String())
	}
}

func TestCLIModeSetShowsTheChangeAndAppliesNothingWithoutConfirmation(t *testing.T) {
	tmp := t.TempDir()
	home, state := tmp+"/home", tmp+"/state"
	dirs := []string{"--home-dir", home, "--state-dir", state, "--skip-packages", "--skip-tools"}

	var out, errBuf bytes.Buffer
	if rc := run(append([]string{"apply", "--mode", "personal", "--json"}, dirs...), &out, &errBuf, linuxFactory()); rc != 0 {
		t.Fatalf("apply rc=%d stderr=%s", rc, errBuf.String())
	}

	for _, answer := range []string{"n\n", "\n", ""} {
		withStdin(t, answer)
		out.Reset()
		if rc := run(append([]string{"mode", "set", "work"}, dirs...), &out, &errBuf, linuxFactory()); rc != 1 {
			t.Fatalf("answer %q: rc=%d; want 1", answer, rc)
		}
		got := out.String()
		for _, want := range []string{"personal → work", "Install (", "Configs written (", "[y/N]", "Nothing changed."} {
			if !strings.Contains(got, want) {
				t.Fatalf("answer %q: output lacks %q:\n%s", answer, want, got)
			}
		}
		if modeFile(t, state) != "personal\n" {
			t.Fatalf("answer %q changed the Mode", answer)
		}
	}

	out.Reset()
	if rc := run(append([]string{"mode", "set", "work", "--dry-run"}, dirs...), &out, &errBuf, linuxFactory()); rc != 0 || !strings.Contains(out.String(), "Dry run: nothing changed.") {
		t.Fatalf("dry run rc=%d out=%s", rc, out.String())
	}
	if rc := run(append([]string{"mode", "set", "work", "--json"}, dirs...), &out, &errBuf, linuxFactory()); rc != 2 {
		t.Fatalf("--json without --yes or --dry-run: rc=%d; want 2", rc)
	}
	if modeFile(t, state) != "personal\n" {
		t.Fatal("a dry run changed the Mode")
	}

	withStdin(t, "y\n")
	out.Reset()
	if rc := run(append([]string{"mode", "set", "work"}, dirs...), &out, &errBuf, linuxFactory()); rc != 0 {
		t.Fatalf("confirmed change rc=%d stderr=%s", rc, errBuf.String())
	}
	if !strings.Contains(out.String(), "now in work Mode") || modeFile(t, state) != "work\n" {
		t.Fatalf("after yes: mode=%q out=%s", modeFile(t, state), out.String())
	}

	out.Reset()
	if rc := run(append([]string{"mode", "set", "work", "--yes"}, dirs...), &out, &errBuf, linuxFactory()); rc != 0 || !strings.Contains(out.String(), "already in work Mode") {
		t.Fatalf("same Mode: rc=%d out=%s", rc, out.String())
	}
}

func TestCLIModeSetValidates(t *testing.T) {
	var out, errBuf bytes.Buffer
	for _, args := range [][]string{{"mode", "set"}, {"mode", "set", "home"}, {"mode", "work"}} {
		if rc := run(args, &out, &errBuf, linuxFactory()); rc != 2 {
			t.Fatalf("%v: rc=%d; want 2", args, rc)
		}
	}
}
