package providers

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

type recordedCall struct {
	name string
	args []string
}

type fakeRunner struct {
	bins  map[string]bool
	calls []recordedCall
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	f.calls = append(f.calls, recordedCall{name: name, args: args})
	return "", nil
}

func (f *fakeRunner) LookPath(cmd string) bool { return f.bins[cmd] }

func TestProvidersCommandShapes(t *testing.T) {
	reg := Registry(nil)
	cases := []struct {
		provider string
		env      umbra.Environment
		target   string
		bins     map[string]bool
		wantCmd  string
	}{
		{
			provider: "mise",
			env:      umbra.Environment{OS: umbra.OSLinux},
			target:   "starship",
			bins:     map[string]bool{"mise": true},
			wantCmd:  "mise use --global starship",
		},
		{
			provider: "mise",
			env:      umbra.Environment{OS: umbra.OSWindows},
			target:   "mise",
			bins:     map[string]bool{"winget": true},
			wantCmd:  "winget install --id jdx.mise --exact --silent --accept-package-agreements --accept-source-agreements",
		},
		{
			provider: "mise",
			env:      umbra.Environment{OS: umbra.OSDarwin},
			target:   "mise",
			bins:     map[string]bool{"brew": true},
			wantCmd:  "brew install mise",
		},
		{
			provider: "apt",
			env:      umbra.Environment{OS: umbra.OSLinux},
			target:   "zsh",
			bins:     map[string]bool{"apt-get": true},
			wantCmd:  "sudo apt-get install -y --no-install-recommends zsh",
		},
		{
			provider: "pacman",
			env:      umbra.Environment{OS: umbra.OSLinux},
			target:   "git",
			bins:     map[string]bool{"pacman": true},
			wantCmd:  "sudo pacman -S --needed --noconfirm git",
		},
		{
			provider: "dnf",
			env:      umbra.Environment{OS: umbra.OSLinux},
			target:   "zsh",
			bins:     map[string]bool{"dnf": true},
			wantCmd:  "sudo dnf install -y zsh",
		},
		{
			provider: "brew",
			env:      umbra.Environment{OS: umbra.OSDarwin},
			target:   "--cask ghostty",
			bins:     map[string]bool{"brew": true},
			wantCmd:  "brew install --cask ghostty",
		},
		{
			provider: "winget",
			env:      umbra.Environment{OS: umbra.OSWindows},
			target:   "Microsoft.PowerShell",
			bins:     map[string]bool{"winget": true},
			wantCmd:  "winget install --id Microsoft.PowerShell --exact --silent --accept-package-agreements --accept-source-agreements",
		},
	}

	for _, tc := range cases {
		t.Run(tc.provider+"_"+tc.target, func(t *testing.T) {
			p, ok := reg[tc.provider]
			if !ok {
				t.Fatalf("missing provider %q", tc.provider)
			}
			r := &fakeRunner{bins: tc.bins}
			if err := p.Install(context.Background(), r, tc.env, tc.target); err != nil {
				t.Fatalf("Install failed: %v", err)
			}
			if len(r.calls) != 1 {
				t.Fatalf("expected 1 call, got %d", len(r.calls))
			}
			got := r.calls[0].name + " " + strings.Join(r.calls[0].args, " ")
			if got != tc.wantCmd {
				t.Fatalf("got %q want %q", got, tc.wantCmd)
			}
		})
	}
}

func lockedMise(t *testing.T, env map[string]string) (MiseProvider, *fakeRunner) {
	t.Helper()
	lock, err := ParseMiseLock([]byte(umbraLock))
	if err != nil {
		t.Fatal(err)
	}
	return MiseProvider{Lock: lock, Getenv: func(k string) string { return env[k] }},
		&fakeRunner{bins: map[string]bool{"mise": true}}
}

func callLines(calls []recordedCall) string {
	var out []string
	for _, c := range calls {
		out = append(out, c.name+" "+strings.Join(c.args, " "))
	}
	return strings.Join(out, "\n")
}

// ADR 0060: a tool in Umbra's mise.lock is declared in the global config, its lock entries
// are copied into the global lockfile, and it is installed with --locked: no GitHub API.
func TestMiseInstallsALockedToolWithoutTheAPI(t *testing.T) {
	home := t.TempDir()
	p, r := lockedMise(t, nil)
	if err := p.Install(context.Background(), r, umbra.Environment{OS: umbra.OSLinux, HomeDir: home}, "ripgrep"); err != nil {
		t.Fatal(err)
	}
	want := "mise config set --global tools.ripgrep latest\nmise install --locked ripgrep"
	if got := callLines(r.calls); got != want {
		t.Fatalf("calls:\n%s\nwant:\n%s", got, want)
	}
	dir := filepath.Join(home, ".config", "mise")
	if b, err := os.ReadFile(filepath.Join(dir, "config.toml")); err != nil || len(b) != 0 {
		t.Fatalf("an empty global config is created for `mise config set` (%v, %q)", err, b)
	}
	b, err := os.ReadFile(filepath.Join(dir, "mise.lock"))
	if err != nil || !strings.Contains(string(b), "rg-windows-x64.zip") || strings.Contains(string(b), "core:rust") {
		t.Fatalf("global lock should hold ripgrep's entries only (%v):\n%s", err, b)
	}
}

func TestMiseKeepsTheUsersGlobalConfigAndLock(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("[tools]\npython = \"3.14\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mise.lock"), []byte("lockfile_version = 4\n\n[[tools.python]]\nversion = \"3.14.1\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, r := lockedMise(t, map[string]string{"MISE_CONFIG_DIR": dir})
	if err := p.Install(context.Background(), r, umbra.Environment{OS: umbra.OSDarwin, HomeDir: t.TempDir()}, "npm:opencode-ai"); err != nil {
		t.Fatal(err)
	}
	if got := callLines(r.calls); !strings.Contains(got, `mise config set --global tools."npm:opencode-ai" latest`) {
		t.Fatalf("calls:\n%s", got)
	}
	cfg, _ := os.ReadFile(filepath.Join(dir, "config.toml"))
	lock, _ := os.ReadFile(filepath.Join(dir, "mise.lock"))
	if !strings.Contains(string(cfg), "python") || !strings.Contains(string(lock), "3.14.1") || !strings.Contains(string(lock), "opencode") {
		t.Fatalf("config:\n%s\nlock:\n%s", cfg, lock)
	}
}

// Without a lock entry, or when the global config is one file mise was pointed at, or when the
// global lock has another format version, the tool installs as before (versions resolved online).
func TestMiseFallsBackToAnOnlineInstall(t *testing.T) {
	cases := []struct {
		name, target string
		env          map[string]string
		lock         string
	}{
		{name: "not locked", target: "node@lts"},
		{name: "one global file", target: "ripgrep", env: map[string]string{"MISE_GLOBAL_CONFIG_FILE": "/x/mise.toml"}},
		{name: "another lock format", target: "ripgrep", lock: "lockfile_version = 3\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			if c.lock != "" {
				dir := filepath.Join(home, ".config", "mise")
				_ = os.MkdirAll(dir, 0o755)
				_ = os.WriteFile(filepath.Join(dir, "mise.lock"), []byte(c.lock), 0o644)
			}
			p, r := lockedMise(t, c.env)
			if err := p.Install(context.Background(), r, umbra.Environment{OS: umbra.OSLinux, HomeDir: home}, c.target); err != nil {
				t.Fatal(err)
			}
			if got := callLines(r.calls); got != "mise use --global "+c.target {
				t.Fatalf("calls:\n%s", got)
			}
		})
	}
}
