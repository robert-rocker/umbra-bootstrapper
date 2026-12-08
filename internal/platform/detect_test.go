package platform

import (
	"errors"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

type fakeProbe struct {
	goos   string
	goarch string
	env    map[string]string
	files  map[string]string
	dirs   map[string]bool
	bins   map[string]bool
	home   string
}

func (f fakeProbe) GOOS() string   { return f.goos }
func (f fakeProbe) GOARCH() string { return f.goarch }
func (f fakeProbe) Getenv(k string) string {
	if f.env == nil {
		return ""
	}
	return f.env[k]
}
func (f fakeProbe) ReadFile(p string) ([]byte, error) {
	if f.files != nil {
		if v, ok := f.files[p]; ok {
			return []byte(v), nil
		}
	}
	return nil, errors.New("not found")
}
func (f fakeProbe) DirExists(p string) bool { return f.dirs != nil && f.dirs[p] }
func (f fakeProbe) LookPath(c string) bool  { return f.bins != nil && f.bins[c] }
func (f fakeProbe) UserHomeDir() (string, error) {
	return f.home, nil
}

func TestDetectCrossOSMatrix(t *testing.T) {
	cases := []struct {
		name       string
		probe      fakeProbe
		wantOS     umbra.OS
		wantTarget umbra.Target
		wantDistro umbra.Distro
		wantPM     string
		wantShell  string
		wantWSL    bool
		wantOmarch bool
		wantConfig string
		wantState  string
	}{
		{
			name: "native ubuntu",
			probe: fakeProbe{
				goos: "linux", goarch: "amd64", home: "/home/tester",
				env:   map[string]string{"SHELL": "/usr/bin/zsh"},
				files: map[string]string{"/etc/os-release": "ID=ubuntu\nVERSION_ID=\"24.04\"\n"},
				bins:  map[string]bool{"apt-get": true, "git": true, "mise": true},
			},
			wantOS: umbra.OSLinux, wantTarget: umbra.TargetLinuxNative, wantDistro: umbra.DistroUbuntu,
			wantPM: "apt", wantShell: "zsh",
			wantConfig: "/home/tester/.config/umbra", wantState: "/home/tester/.local/state/umbra",
		},
		{
			name: "native fedora",
			probe: fakeProbe{
				goos: "linux", goarch: "amd64", home: "/home/tester",
				files: map[string]string{"/etc/os-release": "ID=fedora\n"},
				bins:  map[string]bool{"dnf": true, "zsh": true},
			},
			wantOS: umbra.OSLinux, wantTarget: umbra.TargetLinuxNative, wantDistro: umbra.DistroFedora,
			wantPM: "dnf", wantShell: "zsh",
			wantConfig: "/home/tester/.config/umbra", wantState: "/home/tester/.local/state/umbra",
		},
		{
			name: "wsl arch via proc version",
			probe: fakeProbe{
				goos: "linux", goarch: "amd64", home: "/home/tester",
				files: map[string]string{
					"/etc/os-release": "ID=arch\n",
					"/proc/version":   "Linux version 6.6.36.3-microsoft-standard-WSL2",
				},
				bins: map[string]bool{"pacman": true, "git": true},
			},
			wantOS: umbra.OSLinux, wantTarget: umbra.TargetWSL, wantDistro: umbra.DistroArch,
			wantPM: "pacman", wantShell: "sh", wantWSL: true,
			wantConfig: "/home/tester/.config/umbra", wantState: "/home/tester/.local/state/umbra",
		},
		{
			name: "wsl override disabled",
			probe: fakeProbe{
				goos: "linux", goarch: "amd64", home: "/home/tester",
				env: map[string]string{"UM_IS_WSL": "0", "WSL_DISTRO_NAME": "Ubuntu"},
				files: map[string]string{
					"/etc/os-release": "ID=ubuntu\n",
					"/proc/version":   "microsoft-standard-WSL2",
				},
				bins: map[string]bool{"apt-get": true},
			},
			wantOS: umbra.OSLinux, wantTarget: umbra.TargetLinuxNative, wantDistro: umbra.DistroUbuntu,
			wantPM: "apt", wantShell: "sh", wantWSL: false,
			wantConfig: "/home/tester/.config/umbra", wantState: "/home/tester/.local/state/umbra",
		},
		{
			name: "omarchy desktop",
			probe: fakeProbe{
				goos: "linux", goarch: "amd64", home: "/home/tester",
				files: map[string]string{"/etc/os-release": "ID=arch\n"},
				dirs:  map[string]bool{"/home/tester/.local/share/omarchy": true},
				bins:  map[string]bool{"pacman": true, "zsh": true},
			},
			wantOS: umbra.OSLinux, wantTarget: umbra.TargetOmarchy, wantDistro: umbra.DistroOmarchy,
			wantPM: "pacman", wantShell: "zsh", wantOmarch: true,
			wantConfig: "/home/tester/.config/umbra", wantState: "/home/tester/.local/state/umbra",
		},
		{
			name: "macos apple silicon",
			probe: fakeProbe{
				goos: "darwin", goarch: "arm64", home: "/tmp/tester",
				env:  map[string]string{"SHELL": "/bin/zsh", "XDG_CONFIG_HOME": "/tmp/tester/.xdg-cfg"},
				bins: map[string]bool{"brew": true, "mise": true, "git": true},
			},
			wantOS: umbra.OSDarwin, wantTarget: umbra.TargetMacOS, wantDistro: umbra.DistroNone,
			wantPM: "brew", wantShell: "zsh",
			wantConfig: "/tmp/tester/.xdg-cfg/umbra", wantState: "/tmp/tester/.local/state/umbra",
		},
		{
			name: "windows powershell 7",
			probe: fakeProbe{
				goos: "windows", goarch: "amd64", home: `C:\Dev\tester`,
				env: map[string]string{
					"APPDATA":      `C:\Dev\tester\AppData\Roaming`,
					"LOCALAPPDATA": `C:\Dev\tester\AppData\Local`,
				},
				bins: map[string]bool{"winget": true, "pwsh": true, "mise": true, "git": true},
			},
			wantOS: umbra.OSWindows, wantTarget: umbra.TargetWindows, wantDistro: umbra.DistroNone,
			wantPM: "winget", wantShell: "pwsh",
			wantConfig: `C:\Dev\tester\AppData\Roaming\umbra`, wantState: `C:\Dev\tester\AppData\Local\umbra`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Detect(tc.probe)
			if got.OS != tc.wantOS {
				t.Errorf("OS=%q want %q", got.OS, tc.wantOS)
			}
			if got.Target != tc.wantTarget {
				t.Errorf("Target=%q want %q", got.Target, tc.wantTarget)
			}
			if got.Distro != tc.wantDistro {
				t.Errorf("Distro=%q want %q", got.Distro, tc.wantDistro)
			}
			if got.PackageManager != tc.wantPM {
				t.Errorf("PackageManager=%q want %q", got.PackageManager, tc.wantPM)
			}
			if got.Shell != tc.wantShell {
				t.Errorf("Shell=%q want %q", got.Shell, tc.wantShell)
			}
			if got.IsWSL != tc.wantWSL {
				t.Errorf("IsWSL=%v want %v", got.IsWSL, tc.wantWSL)
			}
			if got.IsOmarchy != tc.wantOmarch {
				t.Errorf("IsOmarchy=%v want %v", got.IsOmarchy, tc.wantOmarch)
			}
			if got.ConfigDir != tc.wantConfig {
				t.Errorf("ConfigDir=%q want %q", got.ConfigDir, tc.wantConfig)
			}
			if got.StateDir != tc.wantState {
				t.Errorf("StateDir=%q want %q", got.StateDir, tc.wantState)
			}
		})
	}
}
