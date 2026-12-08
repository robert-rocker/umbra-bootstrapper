package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeAI writes <dir>/ai/tools/umbra_ai.py and returns the ai directory.
func fakeAI(t *testing.T, dir string) string {
	t.Helper()
	ai := filepath.Join(dir, "ai")
	if err := os.MkdirAll(filepath.Join(ai, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ai, "tools", "umbra_ai.py"), []byte("print('ai')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return ai
}

// stubAI replaces the environment, the binary's path, PATH lookup and exec; it returns the argv
// that umbra handed over.
func stubAI(t *testing.T, env map[string]string, exe string, pythons ...string) *[]string {
	t.Helper()
	oldGetenv, oldExe, oldLook, oldExec := getenv, executable, lookPath, execProgram
	t.Cleanup(func() { getenv, executable, lookPath, execProgram = oldGetenv, oldExe, oldLook, oldExec })
	getenv = func(k string) string { return env[k] }
	executable = func() (string, error) { return exe, nil }
	lookPath = func(name string) (string, error) {
		for _, p := range pythons {
			if p == name {
				return "/usr/bin/" + name, nil
			}
		}
		return "", exec.ErrNotFound
	}
	var got []string
	execProgram = func(path string, argv []string) (int, error) {
		if path != argv[0] {
			t.Fatalf("exec %s with argv[0] %s", path, argv[0])
		}
		got = argv
		return 3, nil
	}
	return &got
}

func TestAIHandsEveryArgumentToTheTool(t *testing.T) {
	ai := fakeAI(t, t.TempDir())
	argv := stubAI(t, map[string]string{"UM_AI_DIR": ai}, "/nowhere/umbra", "python3", "python")
	var out, errBuf bytes.Buffer
	if rc := run([]string{"ai", "route", "--profile", "build", "-h"}, &out, &errBuf, linuxFactory()); rc != 3 {
		t.Fatalf("rc=%d stderr=%q; want the tool's exit code 3", rc, errBuf.String())
	}
	want := []string{"/usr/bin/python3", "-I", filepath.Join(ai, "tools", "umbra_ai.py"), "route", "--profile", "build", "-h"}
	if strings.Join(*argv, " ") != strings.Join(want, " ") {
		t.Fatalf("argv = %q; want %q", *argv, want)
	}
}

func TestAIFindsTheCheckoutAroundTheBinary(t *testing.T) {
	repo := t.TempDir()
	ai := fakeAI(t, repo)
	bin := filepath.Join(repo, "build", "umbra")
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	// `um` is a link in another directory: the real path decides.
	link := filepath.Join(t.TempDir(), "um")
	if err := os.Symlink(bin, link); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	argv := stubAI(t, map[string]string{}, link, "python")
	var out, errBuf bytes.Buffer
	run([]string{"ai", "status"}, &out, &errBuf, linuxFactory())
	// The tool is found from the binary's real path (macOS's /var is /private/var; Windows may
	// shorten the temp directory), so compare real paths.
	realAI, err := filepath.EvalSymlinks(ai)
	if err != nil {
		t.Fatal(err)
	}
	if len(*argv) != 4 || (*argv)[0] != "/usr/bin/python" || (*argv)[2] != filepath.Join(realAI, "tools", "umbra_ai.py") {
		t.Fatalf("argv = %q, stderr %q", *argv, errBuf.String())
	}
}

func TestAIRefusals(t *testing.T) {
	empty := t.TempDir()
	cases := []struct {
		name    string
		env     map[string]string
		pythons []string
		want    string
	}{
		{"UM_AI_DIR without the tool", map[string]string{"UM_AI_DIR": empty}, []string{"python3"}, "has no tools/umbra_ai.py"},
		{"no checkout", map[string]string{}, []string{"python3"}, "set UM_AI_DIR"},
		{"no python", map[string]string{"UM_AI_DIR": fakeAI(t, empty)}, nil, "needs python3"},
	}
	for _, c := range cases {
		argv := stubAI(t, c.env, filepath.Join(t.TempDir(), "umbra"), c.pythons...)
		var out, errBuf bytes.Buffer
		if rc := run([]string{"ai", "status"}, &out, &errBuf, linuxFactory()); rc != 1 || !strings.Contains(errBuf.String(), c.want) {
			t.Fatalf("%s: rc=%d stderr=%q; want 1 and %q", c.name, rc, errBuf.String(), c.want)
		}
		if *argv != nil {
			t.Fatalf("%s: ran %q", c.name, *argv)
		}
	}
}

func TestAIExecFailureIsReported(t *testing.T) {
	ai := fakeAI(t, t.TempDir())
	stubAI(t, map[string]string{"UM_AI_DIR": ai}, "/x/umbra", "python3")
	execProgram = func(string, []string) (int, error) { return 0, errors.New("exec format error") }
	var out, errBuf bytes.Buffer
	if rc := run([]string{"ai"}, &out, &errBuf, linuxFactory()); rc != 1 || !strings.Contains(errBuf.String(), "exec format error") {
		t.Fatalf("rc=%d stderr=%q", rc, errBuf.String())
	}
}

func TestModePrompt(t *testing.T) {
	tmp := t.TempDir()
	state := filepath.Join(tmp, "state")
	args := []string{"mode", "--prompt", "--home-dir", filepath.Join(tmp, "home"), "--state-dir", state}
	prompt := func() string {
		var out, errBuf bytes.Buffer
		if rc := run(args, &out, &errBuf, linuxFactory()); rc != 0 || errBuf.Len() > 0 {
			t.Fatalf("rc=%d stderr=%q; a prompt never fails", rc, errBuf.String())
		}
		return out.String()
	}
	if got := prompt(); got != "" {
		t.Fatalf("no Mode: %q", got)
	}
	for mode, want := range map[string]string{"personal": "", "work": "[work] ", "garbled": ""} {
		if err := os.MkdirAll(state, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(state, "mode"), []byte(mode+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := prompt(); got != want {
			t.Fatalf("%s: %q; want %q", mode, got, want)
		}
	}
}

func TestHelp(t *testing.T) {
	var out, errBuf bytes.Buffer
	if rc := run([]string{"--help"}, &out, &errBuf, linuxFactory()); rc != 0 {
		t.Fatal(rc)
	}
	for _, c := range commands {
		if !strings.Contains(out.String(), "umbra "+c.name) {
			t.Fatalf("usage does not list %s:\n%s", c.name, out.String())
		}
	}
	for cmd, want := range map[string]string{"plan": "-skip-tools", "mode": "-prompt", "ai": "umbra ai help", "theme": "contrast"} {
		out.Reset()
		if rc := run([]string{"help", cmd}, &out, &errBuf, linuxFactory()); rc != 0 || !strings.Contains(out.String(), want) {
			t.Fatalf("help %s: rc=%d out=%q", cmd, rc, out.String())
		}
	}
	if rc := run([]string{"help", "tasks"}, &out, &errBuf, linuxFactory()); rc != 2 {
		t.Fatalf("help of an unknown command: rc=%d", rc)
	}
}

func TestCompletionCoversEveryCommandAndFlag(t *testing.T) {
	for _, shell := range []string{"zsh", "fish"} {
		var out, errBuf bytes.Buffer
		if rc := run([]string{"completion", shell}, &out, &errBuf, linuxFactory()); rc != 0 {
			t.Fatalf("%s: rc=%d %s", shell, rc, errBuf.String())
		}
		script := out.String()
		for _, c := range commands {
			if !strings.Contains(script, c.name) {
				t.Fatalf("%s: no %s", shell, c.name)
			}
		}
		for _, p := range flagPaths() {
			fl := flagsOf(p...)
			if len(fl) == 0 {
				t.Fatalf("%v has no flags: the -h parse broke", p)
			}
			for _, f := range fl {
				if f.usage == "" || !strings.Contains(script, f.name) {
					t.Fatalf("%s: %v flag %q missing or without usage", shell, p, f.name)
				}
			}
		}
		if bin, err := exec.LookPath(shell); err == nil {
			f := filepath.Join(t.TempDir(), "c")
			if err := os.WriteFile(f, out.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			if b, err := exec.Command(bin, "-n", f).CombinedOutput(); err != nil {
				t.Fatalf("%s -n: %v\n%s", shell, err, b)
			}
		}
	}
	for _, f := range flagsOf("mode", "set") {
		if f.name == "prompt" {
			t.Fatal("mode set has no --prompt")
		}
	}
	var out, errBuf bytes.Buffer
	if rc := run([]string{"completion", "bash"}, &out, &errBuf, linuxFactory()); rc != 2 {
		t.Fatalf("bash: rc=%d", rc)
	}
}

func TestAIFindsTheReleaseInstall(t *testing.T) {
	// $XDG_DATA_HOME/umbra/ai, else ~/.local/share/umbra/ai: where install.sh unpacks a release.
	data, home := t.TempDir(), t.TempDir()
	cases := []struct {
		env map[string]string
		ai  string
	}{
		{map[string]string{"XDG_DATA_HOME": data, "HOME": home}, fakeAI(t, filepath.Join(data, "umbra"))},
		{map[string]string{"HOME": home}, fakeAI(t, filepath.Join(home, ".local", "share", "umbra"))},
	}
	for _, c := range cases {
		argv := stubAI(t, c.env, filepath.Join(t.TempDir(), "umbra"), "python3")
		var out, errBuf bytes.Buffer
		run([]string{"ai", "status"}, &out, &errBuf, linuxFactory())
		if len(*argv) != 4 || (*argv)[2] != filepath.Join(c.ai, "tools", "umbra_ai.py") {
			t.Fatalf("%v: argv = %q, stderr %q", c.env, *argv, errBuf.String())
		}
	}

	// Windows: %LOCALAPPDATA%\umbra\ai.
	local := t.TempDir()
	ai := fakeAI(t, filepath.Join(local, "umbra"))
	argv := stubAI(t, map[string]string{"LOCALAPPDATA": local, "HOME": t.TempDir()}, filepath.Join(t.TempDir(), "umbra"), "python")
	old := runtimeGOOS
	runtimeGOOS = "windows"
	t.Cleanup(func() { runtimeGOOS = old })
	var out, errBuf bytes.Buffer
	run([]string{"ai", "status"}, &out, &errBuf, linuxFactory())
	if len(*argv) != 4 || (*argv)[2] != filepath.Join(ai, "tools", "umbra_ai.py") {
		t.Fatalf("windows: argv = %q, stderr %q", *argv, errBuf.String())
	}
}

func TestOrchestratorRunsWithUV(t *testing.T) {
	ai := fakeAI(t, t.TempDir())
	argv := stubAI(t, map[string]string{"UM_AI_DIR": ai}, "/x/umbra", "uv")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"check", "--json"}, "/usr/bin/uv run --frozen --directory " + ai + " --package umbra-orchestrator umbra-orchestrator check --json"},
		{[]string{"ui", "--port", "8600"}, "/usr/bin/uv run --frozen --directory " + ai + " --package umbra-orchestrator --extra ui umbra-orchestrator ui --port 8600"},
		{[]string{"smoke", "--profile", "deep"}, "/usr/bin/uv run --frozen --directory " + ai + " --package umbra-orchestrator umbra-orchestrator smoke --profile deep"},
	} {
		var out, errBuf bytes.Buffer
		if rc := run(append([]string{"orchestrator"}, c.args...), &out, &errBuf, linuxFactory()); rc != 3 {
			t.Fatalf("%v: rc=%d stderr=%q", c.args, rc, errBuf.String())
		}
		if got := strings.Join(*argv, " "); got != c.want {
			t.Fatalf("%v:\n got %s\nwant %s", c.args, got, c.want)
		}
	}

	stubAI(t, map[string]string{"UM_AI_DIR": ai}, "/x/umbra", "python3")
	var out, errBuf bytes.Buffer
	if rc := run([]string{"orchestrator", "check"}, &out, &errBuf, linuxFactory()); rc != 1 || !strings.Contains(errBuf.String(), "needs uv") {
		t.Fatalf("no uv: rc=%d stderr=%q", rc, errBuf.String())
	}
}
