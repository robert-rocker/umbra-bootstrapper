# Planned platforms

Not supported today. Each entry says what exists and what is missing.

| Platform | Status | Today |
|---|---|---|
| macOS | Planned | Nothing runs on macOS. `install.sh` detects only Linux, WSL and Omarchy. The generated theme files for Alacritty, Kitty, Ghostty, Neovim, VS Code, bat and Starship are plain files you can copy by hand. |
| Fedora | Planned | `install.sh` stops on Fedora with "Unsupported system". The package list (`env/wsl/install/packages.tsv`) knows only `ubuntu`, `arch` and `omarchy`; Fedora needs its own rows, a `dnf` path in the installer and a container test. |
| Windows (native, PowerShell) | Planned | Nothing runs natively. Use WSL ([wsl.md](wsl.md)). The Windows Terminal schemes (`umbra`, `umbra-void`, `umbra-lux`) work for WSL profiles. |

Other Planned items: Omarchy void and lux themes, Discord and Spotify themes, and more TUI apps.
