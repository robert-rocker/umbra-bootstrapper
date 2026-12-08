// Package platform detects the host OS, architecture, Linux distro, WSL,
// Omarchy, macOS, Windows PowerShell context, and available CLI tools.
package platform

import (
	"strings"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// Probe abstracts host OS inspection so detection is 100% deterministic and
// unit-testable across all target OSes from any build host.
type Probe interface {
	GOOS() string
	GOARCH() string
	Getenv(key string) string
	ReadFile(path string) ([]byte, error)
	DirExists(path string) bool
	LookPath(cmd string) bool
	UserHomeDir() (string, error)
}

var inspectedTools = []string{
	"agy",
	"apt-get",
	"bat",
	"batcat",
	"brew",
	"claude",
	"copilot",
	"curl",
	"dnf",
	"eza",
	"fastfetch",
	"fd",
	"fdfind",
	"fish",
	"fzf",
	"gemini",
	"gh",
	"ghostty",
	"git",
	"glazewm",
	"helm",
	"just",
	"k3d",
	"kubectl",
	"lazygit",
	"mise",
	"node",
	"nvim",
	"ollama",
	"opencode",
	"pacman",
	"pnpm",
	"powershell",
	"pwsh",
	"python",
	"python3",
	"rg",
	"rustc",
	"starship",
	"uv",
	"winget",
	"wt",
	"zellij",
	"zoxide",
	"zsh",
}

// Detect inspects the host via p and returns a normalized Environment snapshot.
func Detect(p Probe) umbra.Environment {
	goos := strings.ToLower(strings.TrimSpace(p.GOOS()))
	home, _ := p.UserHomeDir()

	tools := make(map[string]bool, len(inspectedTools))
	for _, cmd := range inspectedTools {
		if p.LookPath(cmd) {
			tools[cmd] = true
		}
	}

	env := umbra.Environment{
		OS:      parseOS(goos),
		Arch:    strings.TrimSpace(p.GOARCH()),
		Target:  umbra.TargetUnsupported,
		Distro:  umbra.DistroNone,
		HasMise: tools["mise"],
		Tools:   tools,
		HomeDir: home,
	}

	switch env.OS {
	case umbra.OSWindows:
		env.Target = umbra.TargetWindows
		env.Distro = umbra.DistroNone
		env.PackageManager = detectWindowsPM(tools)
		env.Shell = detectWindowsShell(tools)
		env.ConfigDir, env.StateDir = resolveWindowsDirs(p, home)

	case umbra.OSDarwin:
		env.Target = umbra.TargetMacOS
		env.Distro = umbra.DistroNone
		if tools["brew"] {
			env.PackageManager = "brew"
		}
		env.Shell = detectUnixShell(p, tools)
		env.ConfigDir, env.StateDir = resolveUnixDirs(p, home)

	case umbra.OSLinux:
		env.Distro = detectLinuxDistro(p)
		env.IsWSL = detectWSL(p)
		env.IsOmarchy = !env.IsWSL && detectOmarchy(p, home)
		if env.IsOmarchy {
			env.Distro = umbra.DistroOmarchy
			env.Target = umbra.TargetOmarchy
		} else if env.IsWSL {
			env.Target = umbra.TargetWSL
		} else {
			env.Target = umbra.TargetLinuxNative
		}
		env.PackageManager = detectLinuxPM(env.Distro, tools)
		env.Shell = detectUnixShell(p, tools)
		env.ConfigDir, env.StateDir = resolveUnixDirs(p, home)
	}

	return env
}

func parseOS(goos string) umbra.OS {
	switch goos {
	case "linux":
		return umbra.OSLinux
	case "darwin":
		return umbra.OSDarwin
	case "windows":
		return umbra.OSWindows
	default:
		return umbra.OSUnknown
	}
}

func detectWindowsPM(tools map[string]bool) string {
	if tools["winget"] {
		return "winget"
	}
	return ""
}

func detectWindowsShell(tools map[string]bool) string {
	if tools["pwsh"] {
		return "pwsh"
	}
	if tools["powershell"] {
		return "powershell"
	}
	return "pwsh"
}

func detectUnixShell(p Probe, tools map[string]bool) string {
	if sh := strings.TrimSpace(p.Getenv("SHELL")); sh != "" {
		parts := strings.Split(sh, "/")
		if base := parts[len(parts)-1]; base != "" {
			return base
		}
	}
	if tools["zsh"] {
		return "zsh"
	}
	if tools["fish"] {
		return "fish"
	}
	return "sh"
}

func detectLinuxDistro(p Probe) umbra.Distro {
	raw, err := p.ReadFile("/etc/os-release")
	if err != nil {
		return umbra.DistroUnknown
	}
	var id, idLike string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "ID=") {
			id = unquote(strings.TrimPrefix(line, "ID="))
		} else if strings.HasPrefix(line, "ID_LIKE=") {
			idLike = unquote(strings.TrimPrefix(line, "ID_LIKE="))
		}
	}
	switch strings.ToLower(id) {
	case "ubuntu":
		return umbra.DistroUbuntu
	case "debian":
		return umbra.DistroDebian
	case "arch", "archlinux":
		return umbra.DistroArch
	case "fedora":
		return umbra.DistroFedora
	}
	like := strings.ToLower(idLike)
	switch {
	case strings.Contains(like, "ubuntu"):
		return umbra.DistroUbuntu
	case strings.Contains(like, "debian"):
		return umbra.DistroDebian
	case strings.Contains(like, "arch"):
		return umbra.DistroArch
	case strings.Contains(like, "fedora"):
		return umbra.DistroFedora
	default:
		return umbra.DistroUnknown
	}
}

func detectWSL(p Probe) bool {
	// Explicit override preserves the container test contract (UM_IS_WSL=0|1).
	switch strings.TrimSpace(p.Getenv("UM_IS_WSL")) {
	case "1":
		return true
	case "0":
		return false
	}
	if p.Getenv("WSL_DISTRO_NAME") != "" || p.Getenv("WSL_INTEROP") != "" {
		return true
	}
	raw, err := p.ReadFile("/proc/version")
	if err != nil {
		return false
	}
	lower := strings.ToLower(string(raw))
	return strings.Contains(lower, "microsoft") || strings.Contains(lower, "wsl")
}

func detectOmarchy(p Probe, home string) bool {
	if strings.TrimSpace(p.Getenv("OMARCHY_PATH")) != "" {
		return true
	}
	if p.DirExists("/etc/omarchy") {
		return true
	}
	if home != "" && p.DirExists(joinUnix(home, ".local", "share", "omarchy")) {
		return true
	}
	return false
}

func detectLinuxPM(distro umbra.Distro, tools map[string]bool) string {
	switch distro {
	case umbra.DistroArch, umbra.DistroOmarchy:
		if tools["pacman"] {
			return "pacman"
		}
	case umbra.DistroUbuntu, umbra.DistroDebian:
		if tools["apt-get"] {
			return "apt"
		}
	case umbra.DistroFedora:
		if tools["dnf"] {
			return "dnf"
		}
	}
	switch {
	case tools["pacman"]:
		return "pacman"
	case tools["apt-get"]:
		return "apt"
	case tools["dnf"]:
		return "dnf"
	default:
		return ""
	}
}

func resolveUnixDirs(p Probe, home string) (configDir, stateDir string) {
	if xdgCfg := strings.TrimSpace(p.Getenv("XDG_CONFIG_HOME")); xdgCfg != "" {
		configDir = joinUnix(xdgCfg, "umbra")
	} else if home != "" {
		configDir = joinUnix(home, ".config", "umbra")
	}
	if xdgState := strings.TrimSpace(p.Getenv("XDG_STATE_HOME")); xdgState != "" {
		stateDir = joinUnix(xdgState, "umbra")
	} else if home != "" {
		stateDir = joinUnix(home, ".local", "state", "umbra")
	}
	return configDir, stateDir
}

func resolveWindowsDirs(p Probe, home string) (configDir, stateDir string) {
	if appData := strings.TrimSpace(p.Getenv("APPDATA")); appData != "" {
		configDir = joinWin(appData, "umbra")
	} else if home != "" {
		configDir = joinWin(home, ".config", "umbra")
	}
	if localAppData := strings.TrimSpace(p.Getenv("LOCALAPPDATA")); localAppData != "" {
		stateDir = joinWin(localAppData, "umbra")
	} else if home != "" {
		stateDir = joinWin(home, ".local", "state", "umbra")
	}
	return configDir, stateDir
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	return strings.Trim(s, `"'`)
}

func joinUnix(parts ...string) string {
	var clean []string
	for i, part := range parts {
		if i == 0 {
			clean = append(clean, strings.TrimRight(part, "/"))
		} else {
			clean = append(clean, strings.Trim(part, "/"))
		}
	}
	return strings.Join(clean, "/")
}

func joinWin(parts ...string) string {
	var clean []string
	for i, part := range parts {
		if i == 0 {
			clean = append(clean, strings.TrimRight(part, `\/`))
		} else {
			clean = append(clean, strings.Trim(part, `\/`))
		}
	}
	return strings.Join(clean, `\`)
}
