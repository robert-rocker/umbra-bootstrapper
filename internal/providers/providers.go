// Package providers adapts Umbra's declarative package and tool actions to
// mise (Layer A, universal across all OSes) and thin native OS package managers
// (Layer B: apt, pacman, dnf, brew, winget).
package providers

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// Runner abstracts external command invocation so providers are 100% unit-testable.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
	LookPath(cmd string) bool
}

// ExecRunner executes real OS commands.
type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w (%s)", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func (ExecRunner) LookPath(cmd string) bool {
	_, err := exec.LookPath(cmd)
	return err == nil
}

// Provider executes install actions for one package/tool manager.
type Provider interface {
	Name() string
	Available(r Runner) bool
	Install(ctx context.Context, r Runner, env umbra.Environment, target string) error
}

// Registry returns all built-in Umbra package and tool providers keyed by name. lock is
// Umbra's embedded mise.lock (nil or empty: every tool resolves its version online).
func Registry(lock *MiseLock) map[string]Provider {
	list := []Provider{
		MiseProvider{Lock: lock},
		AptProvider{},
		PacmanProvider{},
		DnfProvider{},
		BrewProvider{},
		WingetProvider{},
	}
	out := make(map[string]Provider, len(list))
	for _, p := range list {
		out[p.Name()] = p
	}
	return out
}

// MiseProvider manages universal Layer A CLI/dev tools across Linux, WSL, macOS, and Windows.
// A tool in Lock installs with `mise install --locked` (ADR 0060): no GitHub API, and every
// artifact is checked against the lock's checksum. Others use `mise use --global`.
type MiseProvider struct {
	Lock   *MiseLock
	Getenv func(string) string // nil: os.Getenv
}

func (MiseProvider) Name() string            { return "mise" }
func (MiseProvider) Available(r Runner) bool { return r.LookPath("mise") }

func (p MiseProvider) Install(ctx context.Context, r Runner, env umbra.Environment, target string) error {
	if target == "mise" {
		if r.LookPath("mise") {
			return nil
		}
		switch env.OS {
		case umbra.OSWindows:
			_, err := r.Run(ctx, "winget", "install", "--id", "jdx.mise", "--exact", "--silent",
				"--accept-package-agreements", "--accept-source-agreements")
			return err
		case umbra.OSDarwin:
			_, err := r.Run(ctx, "brew", "install", "mise")
			return err
		default:
			_, err := r.Run(ctx, "sh", "-c", "curl -fsSL https://mise.run | sh")
			return err
		}
	}
	name, request := miseTarget(target)
	if dir := p.globalConfigDir(env); dir != "" && p.Lock != nil && p.Lock.Has(name) {
		err := p.installLocked(ctx, r, dir, name, request)
		if !errors.Is(err, errLockFormat) {
			return err
		}
	}
	_, err := r.Run(ctx, "mise", "use", "--global", target)
	return err
}

var errLockFormat = errors.New("global mise.lock has another format")

// installLocked declares the tool in the global config, copies Umbra's lock entries for it
// into the global lockfile (keeping every other entry), and installs it from those entries.
func (p MiseProvider) installLocked(ctx context.Context, r Runner, dir, name, request string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// `mise config set --global` refuses to create the global config (mise 2026.12), so an
	// empty one is created first.
	cfg := filepath.Join(dir, "config.toml")
	if _, err := os.Stat(cfg); errors.Is(err, fs.ErrNotExist) {
		if err := os.WriteFile(cfg, nil, 0o644); err != nil {
			return err
		}
	}
	lockPath := filepath.Join(dir, "mise.lock")
	cur, err := os.ReadFile(lockPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	merged, err := MergeMiseLock(cur, p.Lock, name)
	if err != nil {
		return fmt.Errorf("%w: %v", errLockFormat, err)
	}
	if _, err := r.Run(ctx, "mise", "config", "set", "--global", "tools."+tomlKey(name), request); err != nil {
		return err
	}
	tmp := lockPath + ".umbra-tmp"
	if err := os.WriteFile(tmp, merged, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, lockPath); err != nil {
		return err
	}
	_, err = r.Run(ctx, "mise", "install", "--locked", name)
	return err
}

// globalConfigDir is where mise keeps the global config and its lockfile: MISE_CONFIG_DIR,
// else $XDG_CONFIG_HOME/mise, else ~/.config/mise (Windows too). "" when MISE_GLOBAL_CONFIG_FILE
// points mise at one file: its lockfile is not Umbra's to place.
func (p MiseProvider) globalConfigDir(env umbra.Environment) string {
	getenv := p.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	if strings.TrimSpace(getenv("MISE_GLOBAL_CONFIG_FILE")) != "" {
		return ""
	}
	if d := strings.TrimSpace(getenv("MISE_CONFIG_DIR")); d != "" {
		return d
	}
	if d := strings.TrimSpace(getenv("XDG_CONFIG_HOME")); d != "" {
		return filepath.Join(d, "mise")
	}
	if env.HomeDir == "" {
		return ""
	}
	return filepath.Join(env.HomeDir, ".config", "mise")
}

// miseTarget splits a tools.json mise_pkg ("node@lts", "ripgrep", "npm:opencode-ai") into the
// tool name and the version request mise.toml makes ("latest" when none is given).
func miseTarget(target string) (name, request string) {
	if i := strings.LastIndex(target, "@"); i > 0 {
		return target[:i], target[i+1:]
	}
	return target, "latest"
}

// tomlKey quotes a tool name that is not a bare TOML key ("npm:opencode-ai").
func tomlKey(name string) string {
	for _, c := range name {
		if !(c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return `"` + name + `"`
		}
	}
	return name
}

// AptProvider installs Layer B primitives on Ubuntu/Debian.
type AptProvider struct{}

func (AptProvider) Name() string            { return "apt" }
func (AptProvider) Available(r Runner) bool { return r.LookPath("apt-get") }
func (AptProvider) Install(ctx context.Context, r Runner, _ umbra.Environment, target string) error {
	_, err := r.Run(ctx, "sudo", "apt-get", "install", "-y", "--no-install-recommends", target)
	return err
}

// PacmanProvider installs Layer B primitives on Arch and Omarchy.
type PacmanProvider struct{}

func (PacmanProvider) Name() string            { return "pacman" }
func (PacmanProvider) Available(r Runner) bool { return r.LookPath("pacman") }
func (PacmanProvider) Install(ctx context.Context, r Runner, _ umbra.Environment, target string) error {
	_, err := r.Run(ctx, "sudo", "pacman", "-S", "--needed", "--noconfirm", target)
	return err
}

// DnfProvider installs Layer B primitives on Fedora.
type DnfProvider struct{}

func (DnfProvider) Name() string            { return "dnf" }
func (DnfProvider) Available(r Runner) bool { return r.LookPath("dnf") }
func (DnfProvider) Install(ctx context.Context, r Runner, _ umbra.Environment, target string) error {
	_, err := r.Run(ctx, "sudo", "dnf", "install", "-y", target)
	return err
}

// BrewProvider installs Layer B primitives on macOS.
type BrewProvider struct{}

func (BrewProvider) Name() string            { return "brew" }
func (BrewProvider) Available(r Runner) bool { return r.LookPath("brew") }
func (BrewProvider) Install(ctx context.Context, r Runner, _ umbra.Environment, target string) error {
	if strings.HasPrefix(target, "--cask ") {
		pkg := strings.TrimSpace(strings.TrimPrefix(target, "--cask "))
		_, err := r.Run(ctx, "brew", "install", "--cask", pkg)
		return err
	}
	_, err := r.Run(ctx, "brew", "install", target)
	return err
}

// WingetProvider installs Layer B primitives on Windows 11.
type WingetProvider struct{}

func (WingetProvider) Name() string            { return "winget" }
func (WingetProvider) Available(r Runner) bool { return r.LookPath("winget") }
func (WingetProvider) Install(ctx context.Context, r Runner, _ umbra.Environment, target string) error {
	_, err := r.Run(ctx, "winget", "install", "--id", target, "--exact", "--silent",
		"--accept-package-agreements", "--accept-source-agreements")
	return err
}
