// Package umbra defines the stable, stdlib-only public contract shared by
// cmd/umbra and the localized tui/ module (ADR 0050).
//
// This package must remain pure (Rule A2): it never performs OS, filesystem,
// network, or wall-clock I/O.
package umbra

import (
	"fmt"
	"strings"
)

// OS identifies the host operating system family.
type OS string

const (
	OSLinux   OS = "linux"
	OSDarwin  OS = "darwin"
	OSWindows OS = "windows"
	OSUnknown OS = "unknown"
)

// Target identifies the concrete Umbra execution target.
type Target string

const (
	TargetLinuxNative Target = "linux-native"
	TargetWSL         Target = "wsl"
	TargetOmarchy     Target = "omarchy"
	TargetMacOS       Target = "macos"
	TargetWindows     Target = "windows"
	TargetUnsupported Target = "unsupported"
)

// Distro identifies the Linux distribution when OS is linux.
type Distro string

const (
	DistroUbuntu  Distro = "ubuntu"
	DistroDebian  Distro = "debian"
	DistroArch    Distro = "arch"
	DistroFedora  Distro = "fedora"
	DistroOmarchy Distro = "omarchy"
	DistroNone    Distro = "none"
	DistroUnknown Distro = "unknown"
)

// Mode is the strict personal vs. work boundary of an environment (ADR 0007, 0050, 0055).
type Mode string

const (
	ModePersonal Mode = "personal"
	ModeWork     Mode = "work"
)

// ParseMode validates and normalizes a Mode name.
func ParseMode(raw string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(ModePersonal):
		return ModePersonal, nil
	case string(ModeWork):
		return ModeWork, nil
	default:
		return "", fmt.Errorf("invalid mode %q: must be %q or %q", raw, ModePersonal, ModeWork)
	}
}

// ThemeVariant identifies one of the three Umbra color map variants (ADR 0025).
type ThemeVariant string

const (
	ThemeUmbra ThemeVariant = "umbra"
	ThemeVoid  ThemeVariant = "void"
	ThemeLux   ThemeVariant = "lux"
)

// ParseThemeVariant validates and normalizes a theme variant name.
func ParseThemeVariant(raw string) (ThemeVariant, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(ThemeUmbra):
		return ThemeUmbra, nil
	case string(ThemeVoid):
		return ThemeVoid, nil
	case string(ThemeLux):
		return ThemeLux, nil
	default:
		return "", fmt.Errorf("invalid theme %q: must be %q, %q, or %q", raw, ThemeUmbra, ThemeVoid, ThemeLux)
	}
}

// Environment describes the detected host machine state.
type Environment struct {
	OS             OS              `json:"os"`
	Arch           string          `json:"arch"`
	Target         Target          `json:"target"`
	Distro         Distro          `json:"distro"`
	Shell          string          `json:"shell"`
	PackageManager string          `json:"package_manager"`
	IsWSL          bool            `json:"is_wsl"`
	IsOmarchy      bool            `json:"is_omarchy"`
	HasMise        bool            `json:"has_mise"`
	Tools          map[string]bool `json:"tools"`
	HomeDir        string          `json:"home_dir"`
	ConfigDir      string          `json:"config_dir"`
	StateDir       string          `json:"state_dir"`
}

// Supported reports whether this environment has a supported Umbra target.
func (e Environment) Supported() bool {
	return e.Target != "" && e.Target != TargetUnsupported && e.OS != OSUnknown
}

// Selection captures the user's desired configuration options.
type Selection struct {
	Mode       Mode         `json:"mode"`
	Theme      ThemeVariant `json:"theme"`
	Components []string     `json:"components,omitempty"`
	Skip       []string     `json:"skip,omitempty"`
	SkipTools  bool         `json:"skip_tools,omitempty"`
}

// ActionKind classifies a single reconciliation step in a Plan.
type ActionKind string

const (
	ActionInstallPackage ActionKind = "install_package"
	ActionInstallTool    ActionKind = "install_tool"
	ActionLinkConfig     ActionKind = "link_config"
	ActionConfigureOS    ActionKind = "configure_os"
	ActionSkip           ActionKind = "skip"
)

// Action represents one deterministic, inspectable step in a Plan.
type Action struct {
	ID        string     `json:"id"`
	Kind      ActionKind `json:"kind"`
	Component string     `json:"component"`
	Provider  string     `json:"provider"`
	Target    string     `json:"target"`
	Summary   string     `json:"summary"`
	Reason    string     `json:"reason,omitempty"`
	NoOp      bool       `json:"noop"`
}

// Plan is the deterministic result of reconciling Environment + Selection against manifests.
type Plan struct {
	Environment Environment `json:"environment"`
	Selection   Selection   `json:"selection"`
	Actions     []Action    `json:"actions"`
	Warnings    []string    `json:"warnings,omitempty"`
}

// PendingCount returns the number of actions that will make changes when applied.
func (p Plan) PendingCount() int {
	n := 0
	for _, a := range p.Actions {
		if !a.NoOp && a.Kind != ActionSkip {
			n++
		}
	}
	return n
}

// NoOpCount returns the number of actions that are already satisfied or skipped.
func (p Plan) NoOpCount() int {
	return len(p.Actions) - p.PendingCount()
}

// CheckStatus represents the outcome of a single doctor check.
type CheckStatus string

const (
	CheckPass CheckStatus = "pass"
	CheckWarn CheckStatus = "warn"
	CheckFail CheckStatus = "fail"
)

// CheckResult is one diagnostic item in a DoctorReport.
type CheckResult struct {
	Name     string      `json:"name"`
	Category string      `json:"category"`
	Status   CheckStatus `json:"status"`
	Message  string      `json:"message"`
	Hint     string      `json:"hint,omitempty"`
}

// DoctorReport summarizes environment health and policy compliance.
type DoctorReport struct {
	Environment Environment   `json:"environment"`
	Mode        Mode          `json:"mode"`
	Checks      []CheckResult `json:"checks"`
}

// OK reports true when no check has status CheckFail.
func (r DoctorReport) OK() bool {
	for _, c := range r.Checks {
		if c.Status == CheckFail {
			return false
		}
	}
	return true
}

// Event is a structured progress update emitted during execution (consumed by CLI and tui/).
type Event struct {
	Phase    string `json:"phase"`
	ActionID string `json:"action_id,omitempty"`
	Status   string `json:"status"`
	Message  string `json:"message"`
}

// EventHandler receives structured execution events during Apply and Uninstall.
type EventHandler func(Event)

// DiffEntry describes the reconciliation state of a single managed config file.
type DiffEntry struct {
	ID        string `json:"id"`
	Component string `json:"component"`
	Dest      string `json:"dest"`
	Status    string `json:"status"` // create, update, conflict, unchanged
	Detail    string `json:"detail,omitempty"`
}

// DiffReport summarizes pending config changes before Apply.
type DiffReport struct {
	Environment Environment `json:"environment"`
	Selection   Selection   `json:"selection"`
	Entries     []DiffEntry `json:"entries"`
}

// PendingCount returns the number of entries that are not unchanged.
func (d DiffReport) PendingCount() int {
	n := 0
	for _, e := range d.Entries {
		if e.Status != "unchanged" {
			n++
		}
	}
	return n
}

// ApplyOptions controls execution behavior of Engine.Apply.
type ApplyOptions struct {
	DryRun        bool `json:"dry_run,omitempty"`
	Force         bool `json:"force,omitempty"`
	SkipPackages  bool `json:"skip_packages,omitempty"`
	SkipTools     bool `json:"skip_tools,omitempty"`
	PreferSymlink bool `json:"prefer_symlink,omitempty"`
}

// ApplyResult summarizes the outcome of Engine.Apply.
type ApplyResult struct {
	Plan              Plan `json:"plan"`
	DryRun            bool `json:"dry_run"`
	PackagesInstalled int  `json:"packages_installed"`
	ToolsInstalled    int  `json:"tools_installed"`
	ConfigsChanged    int  `json:"configs_changed"`
	ConfigsUnchanged  int  `json:"configs_unchanged"`
	ConfigsBackedUp   int  `json:"configs_backed_up"`
	OSHooksChanged    int  `json:"os_hooks_changed"`
}

// UninstallResult summarizes files removed and backups restored by Engine.Uninstall.
type UninstallResult struct {
	Removed      []string `json:"removed,omitempty"`
	Restored     []string `json:"restored,omitempty"`
	CleanedHooks []string `json:"cleaned_hooks,omitempty"`
}

// ModeStatus reports the environment's stored Mode (ADR 0055).
type ModeStatus struct {
	// Mode is the stored Mode, or "" when none is set.
	Mode Mode `json:"mode"`
	// Legacy lists earlier records of a Mode that are no longer read, such as a version 1
	// ledger's profile or the `um mode` file, so the operator can adopt one with `umbra mode set`.
	Legacy []LegacyMode `json:"legacy,omitempty"`
}

// LegacyMode is one earlier record of a Mode.
type LegacyMode struct {
	Source string `json:"source"`
	Mode   Mode   `json:"mode"`
}

// ModeChange is what `umbra mode set` would do (Applied false) or did (Applied true).
type ModeChange struct {
	From Mode `json:"from"` // "" on an environment with no Mode yet
	To   Mode `json:"to"`
	// Plan is the plan in the new Mode.
	Plan Plan `json:"plan"`
	// Install holds the package and tool actions that will be installed.
	Install []Action `json:"install,omitempty"`
	// Configs holds the managed files that will be written or changed.
	Configs []DiffEntry `json:"configs,omitempty"`
	// Remove holds the managed files that leave, because the new Mode does not select them.
	Remove []string `json:"remove,omitempty"`
	// Restore holds the files whose pre-Umbra version comes back when they leave.
	Restore []string `json:"restore,omitempty"`
	// LeftInstalled holds packages and tools of the old Mode that the new Mode does not select.
	// Umbra never uninstalls software: they stay until the operator removes them.
	LeftInstalled []Action `json:"left_installed,omitempty"`
	Applied       bool     `json:"applied"`
	// Result is set once the change is applied.
	Result *ApplyResult `json:"result,omitempty"`
}

// ErrNoMode means the environment has no Mode and the caller named none (ADR 0055).
var ErrNoMode = fmt.Errorf("this environment has no Mode: pass --mode personal|work for the first bootstrap, or run `umbra mode set personal|work`")

// ModeMismatchError means a command named a Mode other than the environment's.
type ModeMismatchError struct {
	Stored, Asked Mode
}

func (e ModeMismatchError) Error() string {
	return fmt.Sprintf("this environment is in %s Mode, not %s; change it only with `umbra mode set %s`, which shows what changes first (ADR 0055)", e.Stored, e.Asked, e.Asked)
}

// Engine is the primary facade consumed by cmd/umbra and tui/.
//
// Mode (ADR 0055): a Selection with an empty Mode takes the stored one, and ErrNoMode when there
// is none. Diff, Doctor and Apply refuse a Mode other than the stored one (ModeMismatchError);
// Plan is a preview and accepts any. Apply records the Mode on an environment that has none.
// Only ChangeMode changes a stored Mode.
type Engine interface {
	Detect() (Environment, error)
	Plan(sel Selection) (Plan, error)
	Doctor(sel Selection) (DoctorReport, error)
	Diff(sel Selection) (DiffReport, error)
	Apply(sel Selection, opts ApplyOptions, emit EventHandler) (ApplyResult, error)
	Uninstall(emit EventHandler) (UninstallResult, error)
	// Mode reads the stored Mode and any legacy records.
	Mode() (ModeStatus, error)
	// PlanModeChange computes what changing to sel.Mode would do, changing nothing.
	PlanModeChange(sel Selection) (ModeChange, error)
	// ChangeMode applies the change PlanModeChange describes and records the new Mode.
	ChangeMode(sel Selection, opts ApplyOptions, emit EventHandler) (ModeChange, error)
}
