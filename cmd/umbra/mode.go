package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

// stdin is where `umbra mode set` reads its confirmation; tests replace it.
var stdin io.Reader = os.Stdin

func runMode(args []string, stdout, stderr io.Writer, newEng engineFactory) int {
	if len(args) > 0 && args[0] == "set" {
		return runModeSet(args[1:], stdout, stderr, newEng)
	}

	fs := flag.NewFlagSet("mode", flag.ContinueOnError)
	fs.SetOutput(stderr)
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON")
	prompt := fs.Bool("prompt", false, "print \"[work] \" in work Mode and nothing otherwise, for a shell prompt")
	manifestDir := fs.String("manifest-dir", "", "override embedded manifests")
	homeDir := fs.String("home-dir", "", "override target home directory")
	stateDir := fs.String("state-dir", "", "override state ledger directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *prompt {
		// A prompt must never print an error or fail: no Mode, or no engine, prints nothing.
		if eng, err := newEng(runtime.Options{ManifestDir: *manifestDir, HomeDir: *homeDir, StateDir: *stateDir}); err == nil {
			if st, err := eng.Mode(); err == nil && st.Mode == umbra.ModeWork {
				fmt.Fprint(stdout, "[work] ")
			}
		}
		return 0
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "umbra mode: unknown argument %q (did you mean `umbra mode set %s`?)\n", fs.Arg(0), fs.Arg(0))
		return 2
	}

	eng, err := newEng(runtime.Options{ManifestDir: *manifestDir, HomeDir: *homeDir, StateDir: *stateDir})
	if err != nil {
		fmt.Fprintf(stderr, "umbra mode: %v\n", err)
		return 1
	}
	st, err := eng.Mode()
	if err != nil {
		fmt.Fprintf(stderr, "umbra mode: %v\n", err)
		return 1
	}

	if *jsonOut {
		if rc := writeJSON(stdout, stderr, st); rc != 0 {
			return rc
		}
	} else if st.Mode != "" {
		fmt.Fprintln(stdout, st.Mode)
	} else {
		fmt.Fprintln(stdout, "This environment has no Mode yet.")
		for _, l := range st.Legacy {
			fmt.Fprintf(stdout, "  An older record says %s (%s): run `umbra mode set %s` to adopt it.\n", l.Mode, l.Source, l.Mode)
		}
		if len(st.Legacy) == 0 {
			fmt.Fprintln(stdout, "  Set it with `umbra mode set personal|work`, or with the first `umbra apply --mode personal|work`.")
		}
	}
	if st.Mode == "" {
		return 1
	}
	return 0
}

func runModeSet(args []string, stdout, stderr io.Writer, newEng engineFactory) int {
	fs := flag.NewFlagSet("mode set", flag.ContinueOnError)
	fs.SetOutput(stderr)
	themeFlag := fs.String("theme", "", "theme variant: umbra, void, or lux (default: the current one)")
	yes := fs.Bool("yes", false, "apply without asking for confirmation")
	dryRun := fs.Bool("dry-run", false, "show what changes and apply nothing")
	force := fs.Bool("force", false, "overwrite locally modified managed config files")
	skipPackages := fs.Bool("skip-packages", false, "skip native OS package manager installs")
	skipTools := fs.Bool("skip-tools", false, "skip mise universal CLI/dev tool installs")
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON (needs --yes or --dry-run)")
	manifestDir := fs.String("manifest-dir", "", "override embedded manifests")
	sourceDir := fs.String("source-dir", "", "local repo directory for config/ assets")
	homeDir := fs.String("home-dir", "", "override target home directory")
	stateDir := fs.String("state-dir", "", "override state ledger directory")

	// The Mode may come before or after the flags.
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintln(stderr, "umbra mode set: name the Mode: personal or work")
		return 2
	}
	modeRaw := rest[0]
	if err := fs.Parse(rest[1:]); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "umbra mode set: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	mode, err := umbra.ParseMode(modeRaw)
	if err != nil {
		fmt.Fprintf(stderr, "umbra mode set: %v\n", err)
		return 2
	}
	var theme umbra.ThemeVariant
	if *themeFlag != "" {
		if theme, err = umbra.ParseThemeVariant(*themeFlag); err != nil {
			fmt.Fprintf(stderr, "umbra mode set: %v\n", err)
			return 2
		}
	}
	if *jsonOut && !*yes && !*dryRun {
		fmt.Fprintln(stderr, "umbra mode set: --json cannot ask for confirmation; add --dry-run to see the change or --yes to apply it")
		return 2
	}

	eng, err := newEng(runtime.Options{
		ManifestDir: *manifestDir,
		SourceDir:   *sourceDir,
		HomeDir:     *homeDir,
		StateDir:    *stateDir,
	})
	if err != nil {
		fmt.Fprintf(stderr, "umbra mode set: %v\n", err)
		return 1
	}

	sel := umbra.Selection{Mode: mode, Theme: theme, SkipTools: *skipTools}
	ch, err := eng.PlanModeChange(sel)
	if err != nil {
		fmt.Fprintf(stderr, "umbra mode set: %v\n", err)
		return 1
	}

	if ch.From == ch.To {
		if *jsonOut {
			return writeJSON(stdout, stderr, ch)
		}
		fmt.Fprintf(stdout, "This environment is already in %s Mode; `umbra apply` brings it up to date.\n", ch.To)
		return 0
	}
	if !*jsonOut {
		printModeChange(stdout, ch)
	}
	if *dryRun {
		if *jsonOut {
			return writeJSON(stdout, stderr, ch)
		}
		fmt.Fprintln(stdout, "Dry run: nothing changed.")
		return 0
	}
	if !*yes && !confirm(stdout, fmt.Sprintf("Change this environment to %s Mode? [y/N] ", ch.To)) {
		fmt.Fprintln(stdout, "Nothing changed.")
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
	ch, err = eng.ChangeMode(sel, umbra.ApplyOptions{
		Force:        *force,
		SkipPackages: *skipPackages,
		SkipTools:    *skipTools,
	}, emit)
	if err != nil {
		fmt.Fprintf(stderr, "umbra mode set: %v\n", err)
		return 1
	}
	if *jsonOut {
		return writeJSON(stdout, stderr, ch)
	}
	fmt.Fprintf(stdout, "This environment is now in %s Mode.\n", ch.To)
	return 0
}

func confirm(w io.Writer, prompt string) bool {
	fmt.Fprint(w, prompt)
	line, _ := bufio.NewReader(stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}

func printModeChange(w io.Writer, ch umbra.ModeChange) {
	from := string(ch.From)
	if from == "" {
		from = "(none)"
	}
	p := ch.Plan
	fmt.Fprintf(w, "Umbra Mode change · %s → %s · target=%s · theme=%s\n", from, ch.To, p.Environment.Target, p.Selection.Theme)
	for _, warn := range p.Warnings {
		fmt.Fprintf(w, "  WARN  %s\n", warn)
	}

	fmt.Fprintf(w, "Install (%d):\n", len(ch.Install))
	for _, a := range ch.Install {
		fmt.Fprintf(w, "  +  %-28s  %-8s  %s\n", a.ID, a.Provider, a.Target)
	}
	fmt.Fprintf(w, "Configs written (%d):\n", len(ch.Configs))
	for _, d := range ch.Configs {
		fmt.Fprintf(w, "  ~  %-9s  %-16s  %s (%s)\n", strings.ToUpper(d.Status), d.ID, d.Dest, d.Detail)
	}
	fmt.Fprintf(w, "Configs removed (%d):\n", len(ch.Remove))
	for _, r := range ch.Remove {
		fmt.Fprintf(w, "  -  %s\n", r)
	}
	if len(ch.Restore) > 0 {
		fmt.Fprintf(w, "Backups restored (%d):\n", len(ch.Restore))
		for _, r := range ch.Restore {
			fmt.Fprintf(w, "  <  %s\n", r)
		}
	}
	if len(ch.LeftInstalled) > 0 {
		fmt.Fprintf(w, "Left installed (%d) — Umbra never uninstalls packages or tools; remove them yourself if you need to:\n", len(ch.LeftInstalled))
		for _, a := range ch.LeftInstalled {
			fmt.Fprintf(w, "  =  %-28s  %-8s  %s\n", a.ID, a.Provider, a.Target)
		}
	}
}
