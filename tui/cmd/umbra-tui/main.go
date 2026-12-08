// Command umbra-tui is the localized Bubble Tea v2 interactive frontend for
// Umbra (ADR 0050). It lives in its own Go module (tui/go.mod) so Bubble Tea
// and Lip Gloss dependencies never enter the zero-dependency root umbra binary.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
	"github.com/robert-rocker/umbra/tui/internal/i18n"
	"github.com/robert-rocker/umbra/tui/internal/wizard"
)

var version = "2.0.0-dev"

func main() {
	os.Exit(run())
}

func run() int {
	showVersion := flag.Bool("version", false, "print version and exit")
	dryRun := flag.Bool("dry-run", false, "start wizard in dry-run mode")
	skipPackages := flag.Bool("skip-packages", false, "skip native OS package installs")
	skipTools := flag.Bool("skip-tools", false, "skip mise universal CLI/dev tool installs")
	manifestDir := flag.String("manifest-dir", "", "override embedded manifests")
	sourceDir := flag.String("source-dir", "", "local repo directory for config/ assets")
	homeDir := flag.String("home-dir", "", "override target home directory")
	stateDir := flag.String("state-dir", "", "override state ledger directory")
	flag.Parse()

	if *showVersion {
		fmt.Printf("umbra-tui %s\n", version)
		return 0
	}

	eng, err := runtime.NewEngine(runtime.Options{
		ManifestDir: *manifestDir,
		SourceDir:   *sourceDir,
		HomeDir:     *homeDir,
		StateDir:    *stateDir,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "umbra-tui: %v\n", err)
		return 1
	}

	m := wizard.New(wizard.Config{
		Engine:       eng,
		Lang:         i18n.Detect(os.Getenv),
		DryRun:       *dryRun,
		SkipPackages: *skipPackages,
		SkipTools:    *skipTools,
	})

	finalModel, err := tea.NewProgram(m).Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "umbra-tui: %v\n", err)
		return 1
	}
	res := finalModel.(wizard.Model)
	if res.Aborted() {
		return 130
	}
	if res.Err() != nil {
		fmt.Fprintf(os.Stderr, "umbra-tui: %v\n", res.Err())
		return 1
	}
	return 0
}
