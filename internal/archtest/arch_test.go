// Package archtest enforces the architectural boundary rules of ADR 0050 (A1-A5)
// using Go's standard library AST parser and go.mod inspection.
package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("go.mod not found at %s: %v", root, err)
	}
	return root
}

// TestA1_ZeroExternalDependencies enforces Rule A1: root go.mod has zero external requires.
func TestA1_ZeroExternalDependencies(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	for i, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}
		if strings.HasPrefix(trimmed, "require ") || trimmed == "require (" || strings.HasPrefix(trimmed, "require(") {
			t.Errorf("Rule A1 violation: go.mod line %d declares an external dependency: %q", i+1, trimmed)
		}
	}
}

// TestA2_PureDomainTokensAndPkgNoIO enforces Rule A2: pkg/umbra, internal/domain,
// and internal/tokens perform no OS, filesystem, network, or wall-clock I/O.
func TestA2_PureDomainTokensAndPkgNoIO(t *testing.T) {
	root := repoRoot(t)
	forbiddenImports := map[string]bool{
		"os":        true,
		"os/exec":   true,
		"io/fs":     true,
		"io/ioutil": true,
		"net":       true,
		"net/http":  true,
		"syscall":   true,
		"plugin":    true,
	}

	pureTargets := []struct {
		rel       string
		recursive bool
	}{
		{rel: filepath.Join("pkg", "umbra"), recursive: false},
		{rel: filepath.Join("internal", "domain"), recursive: true},
		{rel: filepath.Join("internal", "tokens"), recursive: true},
	}

	checked := 0
	for _, target := range pureTargets {
		dir := filepath.Join(root, target.rel)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			continue
		}
		files := collectGoFiles(t, dir, target.recursive, false)
		for _, file := range files {
			checked++
			fset := token.NewFileSet()
			parsed, err := parser.ParseFile(fset, file, nil, 0)
			if err != nil {
				t.Fatalf("parse %s: %v", file, err)
			}

			timeAliases := map[string]bool{}
			for _, imp := range parsed.Imports {
				impPath, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					t.Fatalf("unquote import in %s: %v", file, err)
				}
				if forbiddenImports[impPath] {
					t.Errorf("Rule A2 violation: %s imports forbidden I/O package %q", relTo(root, file), impPath)
				}
				if impPath == "time" {
					if imp.Name != nil && imp.Name.Name != "" {
						timeAliases[imp.Name.Name] = true
					} else {
						timeAliases["time"] = true
					}
				}
			}

			if len(timeAliases) > 0 {
				ast.Inspect(parsed, func(n ast.Node) bool {
					sel, ok := n.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					if id, ok := sel.X.(*ast.Ident); ok && timeAliases[id.Name] && sel.Sel.Name == "Now" {
						t.Errorf("Rule A2 violation: %s calls %s.Now() (wall-clock I/O)", relTo(root, file), id.Name)
					}
					return true
				})
			}
		}
	}
	if checked == 0 {
		t.Fatal("Rule A2 checked 0 files; expected pkg/umbra and internal/domain")
	}
}

// TestA3_LocalizedTUI enforces Rule A3: no package in the root module imports
// Bubble Tea, Charm packages, or the localized tui/ module.
func TestA3_LocalizedTUI(t *testing.T) {
	root := repoRoot(t)
	forbiddenPrefixes := []string{
		"charm.land/",
		"github.com/charmbracelet/",
		"github.com/robert-rocker/umbra/tui",
	}

	roots := []string{"cmd", "pkg", "internal", "manifests", "config"}
	checked := 0
	for _, r := range roots {
		dir := filepath.Join(root, r)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			continue
		}
		for _, file := range collectGoFiles(t, dir, true, true) {
			checked++
			fset := token.NewFileSet()
			parsed, err := parser.ParseFile(fset, file, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("parse %s: %v", file, err)
			}
			for _, imp := range parsed.Imports {
				impPath, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					t.Fatalf("unquote import in %s: %v", file, err)
				}
				for _, pfx := range forbiddenPrefixes {
					if impPath == pfx || strings.HasPrefix(impPath, pfx) {
						t.Errorf("Rule A3 violation: %s imports localized TUI dependency %q", relTo(root, file), impPath)
					}
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("Rule A3 checked 0 files")
	}
}

// TestA4_DomainProviderIsolation enforces Rule A4: internal/domain never imports
// platform, providers, deploy, runtime wiring, or cmd packages.
func TestA4_DomainProviderIsolation(t *testing.T) {
	root := repoRoot(t)
	forbiddenPrefixes := []string{
		"github.com/robert-rocker/umbra/internal/platform",
		"github.com/robert-rocker/umbra/internal/providers",
		"github.com/robert-rocker/umbra/internal/deploy",
		"github.com/robert-rocker/umbra/pkg/umbra/runtime",
		"github.com/robert-rocker/umbra/cmd",
	}

	domainDir := filepath.Join(root, "internal", "domain")
	files := collectGoFiles(t, domainDir, true, false)
	if len(files) == 0 {
		t.Fatal("Rule A4 found 0 files in internal/domain")
	}
	for _, file := range files {
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		for _, imp := range parsed.Imports {
			impPath, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", file, err)
			}
			for _, pfx := range forbiddenPrefixes {
				if impPath == pfx || strings.HasPrefix(impPath, pfx+"/") {
					t.Errorf("Rule A4 violation: %s imports forbidden package %q", relTo(root, file), impPath)
				}
			}
		}
	}
}

// TestA5_WorkModePolicyInvariant enforces Rule A5 against the real repository manifests.
func TestA5_WorkModePolicyInvariant(t *testing.T) {
	root := repoRoot(t)
	manifestsDir := filepath.Join(root, "manifests")

	read := func(rel string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(manifestsDir, rel))
		if err != nil {
			t.Fatalf("read manifest %s: %v", rel, err)
		}
		return b
	}

	bundle, err := domain.ParseBundle(domain.RawBundle{
		Modes: map[string][]byte{
			"personal": read(filepath.Join("modes", "personal.json")),
			"work":     read(filepath.Join("modes", "work.json")),
		},
		OSManifests: map[string][]byte{
			"linux":   read(filepath.Join("os", "linux.json")),
			"macos":   read(filepath.Join("os", "macos.json")),
			"windows": read(filepath.Join("os", "windows.json")),
		},
		ToolsJSON:   read("tools.json"),
		ConfigsJSON: read("configs.json"),
	})
	if err != nil {
		t.Fatalf("parse repository manifests: %v", err)
	}

	work, ok := bundle.Modes[umbra.ModeWork]
	if !ok {
		t.Fatal("missing work Mode manifest")
	}
	if work.AllowPersonalAccounts {
		t.Error("Rule A5 violation: work Mode must have allow_personal_accounts=false")
	}
	if work.AllowExternalMCP {
		t.Error("Rule A5 violation: work Mode must have allow_external_mcp=false")
	}

	nonWorkSafeSeen := 0
	for _, tool := range bundle.Tools.Tools {
		if !tool.WorkSafe {
			nonWorkSafeSeen++
			if dec := domain.EvaluateTool(work, tool); dec.Allowed {
				t.Errorf("Rule A5 violation: non-work-safe tool %q allowed under the work Mode", tool.ID)
			}
		}
	}
	if nonWorkSafeSeen == 0 {
		t.Error("Rule A5 check is vacuous: expected at least one non-work-safe tool in manifests/tools.json")
	}

	for _, cfg := range bundle.Configs.Configs {
		if !cfg.WorkSafe {
			if dec := domain.EvaluateConfig(work, cfg); dec.Allowed {
				t.Errorf("Rule A5 violation: non-work-safe config %q allowed under the work Mode", cfg.ID)
			}
		}
	}
	for _, om := range bundle.OSManifests {
		for _, pkg := range om.Packages {
			if !pkg.WorkSafe {
				if dec := domain.EvaluatePackage(work, pkg); dec.Allowed {
					t.Errorf("Rule A5 violation: non-work-safe OS package %q allowed under the work Mode", pkg.ID)
				}
			}
		}
		for _, hook := range om.OSHooks {
			if !hook.WorkSafe {
				if dec := domain.EvaluateOSHook(work, hook); dec.Allowed {
					t.Errorf("Rule A5 violation: non-work-safe OS hook %q allowed under the work Mode", hook.ID)
				}
			}
		}
	}
}

func collectGoFiles(t *testing.T, dir string, recursive, includeTests bool) []string {
	t.Helper()
	var files []string
	if !recursive {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read dir %s: %v", dir, err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
				continue
			}
			if !includeTests && strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			files = append(files, filepath.Join(dir, e.Name()))
		}
		return files
	}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		if !includeTests && strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		files = append(files, p)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	return files
}

func relTo(root, path string) string {
	r, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(r)
}
