package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

// Version is overridden at build time via -ldflags "-X main.Version=...".
var Version = "2.0.0-dev"

type engineFactory func(opts runtime.Options) (umbra.Engine, error)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, defaultEngineFactory))
}

func defaultEngineFactory(opts runtime.Options) (umbra.Engine, error) {
	return runtime.NewEngine(opts)
}

func run(args []string, stdout, stderr io.Writer, newEng engineFactory) int {
	if len(args) == 0 {
		printUsage(stdout)
		return 0
	}
	// `umbra ai` hands every argument to the AI-Standard tool, whose --profile is its own.
	if args[0] != "ai" && args[0] != "orchestrator" && renamedProfileFlag(args[1:]) {
		fmt.Fprintf(stderr, "umbra %s: --profile is now --mode, and the Mode is recorded once per environment (ADR 0055).\n", args[0])
		fmt.Fprintln(stderr, "  Leave it out to use this environment's Mode, or change the Mode with `umbra mode set personal|work`.")
		return 2
	}

	switch args[0] {
	case "plan":
		return runPlan(args[1:], stdout, stderr, newEng)
	case "diff":
		return runDiff(args[1:], stdout, stderr, newEng)
	case "apply":
		return runApply(args[1:], stdout, stderr, newEng)
	case "uninstall":
		return runUninstall(args[1:], stdout, stderr, newEng)
	case "doctor":
		return runDoctor(args[1:], stdout, stderr, newEng)
	case "mode":
		return runMode(args[1:], stdout, stderr, newEng)
	case "theme":
		return runTheme(args[1:], stdout, stderr)
	case "ai":
		return runAI(args[1:], stderr)
	case "orchestrator":
		return runOrchestrator(args[1:], stderr)
	case "completion":
		return runCompletion(args[1:], stdout, stderr)
	case "version", "--version", "-v":
		return runVersion(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		return runHelp(args[1:], stdout, stderr, newEng)
	default:
		fmt.Fprintf(stderr, "umbra: unknown command %q\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func runPlan(args []string, stdout, stderr io.Writer, newEng engineFactory) int {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.SetOutput(stderr)

	modeFlag := fs.String("mode", "", "Mode to preview: personal or work (default: this environment's Mode)")
	themeFlag := fs.String("theme", string(umbra.ThemeUmbra), "theme variant: umbra, void, or lux")
	componentsFlag := fs.String("components", "", "comma-separated component list (overrides the Mode's defaults)")
	skipFlag := fs.String("skip", "", "comma-separated components to skip")
	skipTools := fs.Bool("skip-tools", false, "skip mise universal CLI/dev tool installation")
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
	manifestDir := fs.String("manifest-dir", "", "override embedded manifests with a local directory")
	homeDir := fs.String("home-dir", "", "override target home directory")
	stateDir := fs.String("state-dir", "", "override state ledger directory")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	sel, err := parseSelection(*modeFlag, *themeFlag, *componentsFlag, *skipFlag, *skipTools)
	if err != nil {
		fmt.Fprintf(stderr, "umbra plan: %v\n", err)
		return 2
	}

	eng, err := newEng(runtime.Options{ManifestDir: *manifestDir, HomeDir: *homeDir, StateDir: *stateDir})
	if err != nil {
		fmt.Fprintf(stderr, "umbra plan: %v\n", err)
		return 1
	}

	plan, err := eng.Plan(sel)
	if err != nil {
		fmt.Fprintf(stderr, "umbra plan: %v\n", err)
		return 1
	}

	if *jsonOut {
		return writeJSON(stdout, stderr, plan)
	}
	printPlan(stdout, plan)
	return 0
}

func runDiff(args []string, stdout, stderr io.Writer, newEng engineFactory) int {
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	fs.SetOutput(stderr)

	modeFlag := fs.String("mode", "", "personal or work; must match this environment's Mode (default: that Mode)")
	themeFlag := fs.String("theme", string(umbra.ThemeUmbra), "theme variant: umbra, void, or lux")
	componentsFlag := fs.String("components", "", "comma-separated component list")
	skipFlag := fs.String("skip", "", "comma-separated components to skip")
	skipTools := fs.Bool("skip-tools", false, "skip mise tools")
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
	manifestDir := fs.String("manifest-dir", "", "override embedded manifests")
	sourceDir := fs.String("source-dir", "", "local repo directory for config/ assets")
	homeDir := fs.String("home-dir", "", "override target home directory")
	stateDir := fs.String("state-dir", "", "override state ledger directory")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	sel, err := parseSelection(*modeFlag, *themeFlag, *componentsFlag, *skipFlag, *skipTools)
	if err != nil {
		fmt.Fprintf(stderr, "umbra diff: %v\n", err)
		return 2
	}

	eng, err := newEng(runtime.Options{
		ManifestDir: *manifestDir,
		SourceDir:   *sourceDir,
		HomeDir:     *homeDir,
		StateDir:    *stateDir,
	})
	if err != nil {
		fmt.Fprintf(stderr, "umbra diff: %v\n", err)
		return 1
	}

	rep, err := eng.Diff(sel)
	if err != nil {
		fmt.Fprintf(stderr, "umbra diff: %v\n", err)
		return 1
	}

	if *jsonOut {
		return writeJSON(stdout, stderr, rep)
	}
	printDiff(stdout, rep)
	return 0
}

func runApply(args []string, stdout, stderr io.Writer, newEng engineFactory) int {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	fs.SetOutput(stderr)

	modeFlag := fs.String("mode", "", "personal or work; must match this environment's Mode (default: that Mode)")
	themeFlag := fs.String("theme", string(umbra.ThemeUmbra), "theme variant: umbra, void, or lux")
	componentsFlag := fs.String("components", "", "comma-separated component list")
	skipFlag := fs.String("skip", "", "comma-separated components to skip")
	skipPackages := fs.Bool("skip-packages", false, "skip native OS package manager installs")
	skipTools := fs.Bool("skip-tools", false, "skip mise universal CLI/dev tool installs")
	dryRun := fs.Bool("dry-run", false, "compute actions without writing to disk or running installers")
	force := fs.Bool("force", false, "overwrite locally modified managed config files")
	preferSymlink := fs.Bool("symlink", false, "prefer native symlinks when --source-dir is provided")
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
	manifestDir := fs.String("manifest-dir", "", "override embedded manifests")
	sourceDir := fs.String("source-dir", "", "local repo directory for config/ assets")
	homeDir := fs.String("home-dir", "", "override target home directory")
	stateDir := fs.String("state-dir", "", "override state ledger directory")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	sel, err := parseSelection(*modeFlag, *themeFlag, *componentsFlag, *skipFlag, *skipTools)
	if err != nil {
		fmt.Fprintf(stderr, "umbra apply: %v\n", err)
		return 2
	}

	eng, err := newEng(runtime.Options{
		ManifestDir: *manifestDir,
		SourceDir:   *sourceDir,
		HomeDir:     *homeDir,
		StateDir:    *stateDir,
	})
	if err != nil {
		fmt.Fprintf(stderr, "umbra apply: %v\n", err)
		return 1
	}

	var emit umbra.EventHandler
	if !*jsonOut {
		emit = func(ev umbra.Event) {
			if ev.Status == "start" {
				return
			}
			fmt.Fprintf(stdout, "  %-7s %-8s %s %s\n", strings.ToUpper(ev.Status), ev.Phase, ev.ActionID, ev.Message)
		}
	}

	res, err := eng.Apply(sel, umbra.ApplyOptions{
		DryRun:        *dryRun,
		Force:         *force,
		SkipPackages:  *skipPackages,
		SkipTools:     *skipTools,
		PreferSymlink: *preferSymlink,
	}, emit)
	if err != nil {
		fmt.Fprintf(stderr, "umbra apply: %v\n", err)
		return 1
	}

	if *jsonOut {
		return writeJSON(stdout, stderr, res)
	}
	fmt.Fprintf(stdout, "Apply complete (dry_run=%v): packages=%d tools=%d configs_changed=%d configs_unchanged=%d backed_up=%d os_hooks=%d\n",
		res.DryRun, res.PackagesInstalled, res.ToolsInstalled, res.ConfigsChanged, res.ConfigsUnchanged, res.ConfigsBackedUp, res.OSHooksChanged)
	return 0
}

func runUninstall(args []string, stdout, stderr io.Writer, newEng engineFactory) int {
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	fs.SetOutput(stderr)

	jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
	manifestDir := fs.String("manifest-dir", "", "override embedded manifests")
	homeDir := fs.String("home-dir", "", "override target home directory")
	stateDir := fs.String("state-dir", "", "override state ledger directory")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	eng, err := newEng(runtime.Options{
		ManifestDir: *manifestDir,
		HomeDir:     *homeDir,
		StateDir:    *stateDir,
	})
	if err != nil {
		fmt.Fprintf(stderr, "umbra uninstall: %v\n", err)
		return 1
	}

	res, err := eng.Uninstall(nil)
	if err != nil {
		fmt.Fprintf(stderr, "umbra uninstall: %v\n", err)
		return 1
	}

	if *jsonOut {
		return writeJSON(stdout, stderr, res)
	}
	fmt.Fprintf(stdout, "Uninstall complete: removed=%d restored=%d cleaned_hooks=%d\n",
		len(res.Removed), len(res.Restored), len(res.CleanedHooks))
	return 0
}

func runDoctor(args []string, stdout, stderr io.Writer, newEng engineFactory) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)

	modeFlag := fs.String("mode", "", "personal or work; must match this environment's Mode (default: that Mode)")
	skipTools := fs.Bool("skip-tools", false, "treat mise as optional")
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
	manifestDir := fs.String("manifest-dir", "", "override embedded manifests with a local directory")
	homeDir := fs.String("home-dir", "", "override target home directory")
	stateDir := fs.String("state-dir", "", "override state ledger directory")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	mode, err := parseOptionalMode(*modeFlag)
	if err != nil {
		fmt.Fprintf(stderr, "umbra doctor: %v\n", err)
		return 2
	}

	eng, err := newEng(runtime.Options{ManifestDir: *manifestDir, HomeDir: *homeDir, StateDir: *stateDir})
	if err != nil {
		fmt.Fprintf(stderr, "umbra doctor: %v\n", err)
		return 1
	}

	report, err := eng.Doctor(umbra.Selection{
		Mode:      mode,
		SkipTools: *skipTools,
	})
	if err != nil {
		fmt.Fprintf(stderr, "umbra doctor: %v\n", err)
		return 1
	}

	if *jsonOut {
		if rc := writeJSON(stdout, stderr, report); rc != 0 {
			return rc
		}
	} else {
		printDoctor(stdout, report)
	}
	if !report.OK() {
		return 1
	}
	return 0
}

func runVersion(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	fs.SetOutput(stderr)
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *jsonOut {
		return writeJSON(stdout, stderr, map[string]string{"version": Version})
	}
	fmt.Fprintf(stdout, "umbra %s\n", Version)
	return 0
}

// parseOptionalMode parses --mode; empty means "this environment's Mode", which the engine resolves.
func parseOptionalMode(raw string) (umbra.Mode, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	return umbra.ParseMode(raw)
}

func parseSelection(modeRaw, themeRaw, componentsRaw, skipRaw string, skipTools bool) (umbra.Selection, error) {
	mode, err := parseOptionalMode(modeRaw)
	if err != nil {
		return umbra.Selection{}, err
	}
	theme, err := umbra.ParseThemeVariant(themeRaw)
	if err != nil {
		return umbra.Selection{}, err
	}
	return umbra.Selection{
		Mode:       mode,
		Theme:      theme,
		Components: splitCSV(componentsRaw),
		Skip:       splitCSV(skipRaw),
		SkipTools:  skipTools,
	}, nil
}

func printPlan(w io.Writer, p umbra.Plan) {
	fmt.Fprintf(w, "Umbra Plan · target=%s (%s/%s) · mode=%s · theme=%s\n",
		p.Environment.Target, p.Environment.OS, p.Environment.Arch, p.Selection.Mode, p.Selection.Theme)
	for _, warn := range p.Warnings {
		fmt.Fprintf(w, "  WARN  %s\n", warn)
	}
	for _, act := range p.Actions {
		tag := "PLAN"
		if act.Kind == umbra.ActionSkip {
			tag = "SKIP"
		} else if act.NoOp {
			tag = "OK  "
		}
		line := fmt.Sprintf("  %s  %-28s  %-8s  %s", tag, act.ID, act.Provider, act.Target)
		if act.Reason != "" {
			line += fmt.Sprintf("  (%s)", act.Reason)
		}
		fmt.Fprintln(w, line)
	}
	fmt.Fprintf(w, "Summary: %d pending, %d satisfied/skipped, %d total\n",
		p.PendingCount(), p.NoOpCount(), len(p.Actions))
}

func printDiff(w io.Writer, d umbra.DiffReport) {
	fmt.Fprintf(w, "Umbra Diff · target=%s · mode=%s · theme=%s\n",
		d.Environment.Target, d.Selection.Mode, d.Selection.Theme)
	for _, e := range d.Entries {
		fmt.Fprintf(w, "  %-9s  %-16s  %s (%s)\n", strings.ToUpper(e.Status), e.ID, e.Dest, e.Detail)
	}
	fmt.Fprintf(w, "Pending changes: %d / %d\n", d.PendingCount(), len(d.Entries))
}

func printDoctor(w io.Writer, r umbra.DoctorReport) {
	fmt.Fprintf(w, "Umbra Doctor · target=%s (%s/%s) · mode=%s\n",
		r.Environment.Target, r.Environment.OS, r.Environment.Arch, r.Mode)
	for _, c := range r.Checks {
		tag := strings.ToUpper(string(c.Status))
		fmt.Fprintf(w, "  %-4s  %-20s  %s\n", tag, c.Name, c.Message)
		if c.Hint != "" && c.Status != umbra.CheckPass {
			fmt.Fprintf(w, "        hint: %s\n", c.Hint)
		}
	}
}

func writeJSON(stdout, stderr io.Writer, v any) int {
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(stderr, "umbra: encode json: %v\n", err)
		return 1
	}
	return 0
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// renamedProfileFlag reports whether args use the --profile flag that ADR 0055 renamed to --mode.
func renamedProfileFlag(args []string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		name := strings.TrimLeft(a, "-")
		if strings.HasPrefix(a, "-") && (name == "profile" || strings.HasPrefix(name, "profile=")) {
			return true
		}
	}
	return false
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "umbra — the developer environment, the AI-Standard and the Orchestrator (`um` is the same binary)")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  umbra plan      [--mode personal|work] [--theme umbra|void|lux] [--components a,b] [--skip c] [--skip-tools] [--json]")
	fmt.Fprintln(w, "  umbra diff      [--theme umbra|void|lux] [--source-dir dir] [--json]")
	fmt.Fprintln(w, "  umbra apply     [--mode personal|work] [--theme umbra|void|lux] [--dry-run] [--force] [--skip-packages] [--skip-tools] [--json]")
	fmt.Fprintln(w, "  umbra mode      [--prompt] [--json]")
	fmt.Fprintln(w, "  umbra mode set  personal|work [--theme t] [--dry-run] [--yes] [--force] [--skip-packages] [--skip-tools] [--json]")
	fmt.Fprintln(w, "  umbra uninstall [--state-dir dir] [--json]")
	fmt.Fprintln(w, "  umbra doctor    [--skip-tools] [--json]")
	fmt.Fprintln(w, "  umbra ai        <setup|init|profile|route|status|...>  (the AI-Standard tool; `umbra ai help`)")
	fmt.Fprintln(w, "  umbra orchestrator <check|scout|worker|ui|...>  (the Orchestrator, run with uv; `umbra orchestrator --help`)")
	fmt.Fprintln(w, "  umbra theme     <build|check|contrast|drift|validate|verify> [--root dir] [--json]")
	fmt.Fprintln(w, "  umbra completion zsh|fish")
	fmt.Fprintln(w, "  umbra version   [--json]")
	fmt.Fprintln(w, "  umbra help      [command]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "One Mode per environment (ADR 0055): the first `umbra apply --mode personal|work` records it;")
	fmt.Fprintln(w, "later commands use it, and only `umbra mode set` changes it, after showing what changes.")
	fmt.Fprintln(w, "`umbra ai` and `umbra orchestrator` find the AI directory through UM_AI_DIR, the clone the binary")
	fmt.Fprintln(w, "was built in, or where install.sh unpacked a release (~/.local/share/umbra/ai).")
}

// runHelp prints the usage, or one command's flags (`umbra help plan` is `umbra plan -h` on stdout).
func runHelp(args []string, stdout, stderr io.Writer, newEng engineFactory) int {
	if len(args) == 0 {
		printUsage(stdout)
		return 0
	}
	for _, c := range commands {
		if c.name != args[0] {
			continue
		}
		fmt.Fprintf(stdout, "umbra %s — %s\n", c.name, c.summary)
		switch c.name {
		case "ai":
			fmt.Fprintln(stdout, "Its commands and flags are the AI-Standard tool's: run `umbra ai help`.")
		case "orchestrator":
			fmt.Fprintln(stdout, "Its commands and flags are the Orchestrator's: run `umbra orchestrator --help`.")
		case "completion":
			fmt.Fprintln(stdout, "usage: umbra completion zsh|fish")
		case "help":
			fmt.Fprintln(stdout, "usage: umbra help [command]")
		case "theme":
			printThemeUsage(stdout)
		default:
			run(append(append([]string{}, args...), "-h"), stdout, stdout, newEng)
		}
		return 0
	}
	fmt.Fprintf(stderr, "umbra help: unknown command %q\n", args[0])
	return 2
}
