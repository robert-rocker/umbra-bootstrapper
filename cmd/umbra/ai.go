package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// aiTool is the AI-Standard's entry point, relative to the AI directory (`ai/` in this repository).
var aiTool = filepath.Join("tools", "umbra_ai.py")

// Seams for tests: the environment, the running binary and the process replacement.
var (
	getenv      = os.Getenv
	executable  = os.Executable
	lookPath    = exec.LookPath
	execProgram = replaceProcess
	runtimeGOOS = runtime.GOOS
)

// runAI hands the command line to the AI-Standard tool (ADR 0052 §5): `umbra ai status` runs
// `python3 -I <ai dir>/tools/umbra_ai.py status`. Every argument, -h included, is the tool's.
func runAI(args []string, stderr io.Writer) int {
	dir, err := findAIDir()
	if err != nil {
		fmt.Fprintf(stderr, "umbra ai: %v\n", err)
		return 1
	}
	py := ""
	for _, name := range []string{"python3", "python"} {
		if p, err := lookPath(name); err == nil {
			py = p
			break
		}
	}
	if py == "" {
		fmt.Fprintln(stderr, "umbra ai: needs python3 on PATH (see `umbra doctor`)")
		return 1
	}
	argv := append([]string{py, "-I", filepath.Join(dir, aiTool)}, args...)
	code, err := execProgram(py, argv)
	if err != nil {
		fmt.Fprintf(stderr, "umbra ai: %v\n", err)
		return 1
	}
	return code
}

// findAIDir returns the AI directory: UM_AI_DIR when set, else the `ai/` directory of the
// checkout this binary was built in (a `go build -o build/umbra` from the repo), else the one
// install.sh unpacked from a release.
func findAIDir() (string, error) {
	if dir := getenv("UM_AI_DIR"); dir != "" {
		if !isFile(filepath.Join(dir, aiTool)) {
			return "", fmt.Errorf("UM_AI_DIR=%s has no %s", dir, filepath.ToSlash(aiTool))
		}
		return dir, nil
	}
	if exe, err := executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			for d := filepath.Dir(real); ; d = filepath.Dir(d) {
				if isFile(filepath.Join(d, "ai", aiTool)) {
					return filepath.Join(d, "ai"), nil
				}
				if filepath.Dir(d) == d {
					break
				}
			}
		}
	}
	if dir := installedAIDir(); dir != "" && isFile(filepath.Join(dir, aiTool)) {
		return dir, nil
	}
	return "", errors.New("the AI-Standard was not found: install.sh puts it in ~/.local/share/umbra/ai, " +
		"or set UM_AI_DIR to the `ai` directory of an umbra clone")
}

// installedAIDir is where install.sh unpacks a release's AI-Standard and Orchestrator:
// $XDG_DATA_HOME/umbra/ai (default ~/.local/share/umbra/ai), %LOCALAPPDATA%\umbra\ai on Windows.
func installedAIDir() string {
	if runtimeGOOS == "windows" {
		if d := getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "umbra", "ai")
		}
	}
	data := getenv("XDG_DATA_HOME")
	if data == "" {
		home := getenv("HOME")
		if home == "" {
			home = getenv("USERPROFILE")
		}
		if home == "" {
			return ""
		}
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "umbra", "ai")
}

// runOrchestrator runs the Orchestrator from the AI directory with uv (ADR 0054):
// `umbra orchestrator check` is `uv run --frozen --package umbra-orchestrator umbra-orchestrator check`
// there; `ui` adds the Streamlit extra.
func runOrchestrator(args []string, stderr io.Writer) int {
	dir, err := findAIDir()
	if err != nil {
		fmt.Fprintf(stderr, "umbra orchestrator: %v\n", err)
		return 1
	}
	uv, err := lookPath("uv")
	if err != nil {
		fmt.Fprintln(stderr, "umbra orchestrator: needs uv on PATH (`umbra apply` installs it; see `umbra doctor`)")
		return 1
	}
	argv := []string{uv, "run", "--frozen", "--directory", dir, "--package", "umbra-orchestrator"}
	if len(args) > 0 && args[0] == "ui" {
		argv = append(argv, "--extra", "ui")
	}
	argv = append(append(argv, "umbra-orchestrator"), args...)
	code, err := execProgram(uv, argv)
	if err != nil {
		fmt.Fprintf(stderr, "umbra orchestrator: %v\n", err)
		return 1
	}
	return code
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}
