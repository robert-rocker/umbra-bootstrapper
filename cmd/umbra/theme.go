package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/robert-rocker/umbra/internal/tokens"
)

func runTheme(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printThemeUsage(stdout)
		return 0
	}

	sub := args[0]
	fsFlags := flag.NewFlagSet("theme "+sub, flag.ContinueOnError)
	fsFlags.SetOutput(stderr)
	rootFlag := fsFlags.String("root", ".", "repository root containing brand/tokens/umbra.json")
	jsonOut := fsFlags.Bool("json", false, "emit machine-readable JSON")
	if err := fsFlags.Parse(args[1:]); err != nil {
		return 2
	}

	root, err := filepath.Abs(*rootFlag)
	if err != nil {
		fmt.Fprintf(stderr, "umbra theme %s: %v\n", sub, err)
		return 1
	}

	tm, eclipseSVG, logos, err := loadThemeInputs(root)
	if err != nil {
		fmt.Fprintf(stderr, "umbra theme %s: %v\n", sub, err)
		return 1
	}
	_, bsErr := os.Stat(filepath.Join(root, "bootstrapper"))
	includeBS := bsErr == nil

	switch sub {
	case "build":
		return runThemeBuildOrCheck(root, tm, eclipseSVG, logos, includeBS, false, *jsonOut, stdout, stderr)
	case "check":
		return runThemeBuildOrCheck(root, tm, eclipseSVG, logos, includeBS, true, *jsonOut, stdout, stderr)
	case "contrast":
		return runThemeContrast(tm, *jsonOut, stdout, stderr)
	case "drift":
		return runThemeDrift(root, tm, includeBS, *jsonOut, stdout, stderr)
	case "validate":
		return runThemeValidate(tm, eclipseSVG, includeBS, *jsonOut, stdout, stderr)
	case "verify":
		if rc := runThemeBuildOrCheck(root, tm, eclipseSVG, logos, includeBS, true, false, stdout, stderr); rc != 0 {
			return rc
		}
		if rc := runThemeDrift(root, tm, includeBS, false, stdout, stderr); rc != 0 {
			return rc
		}
		if rc := runThemeContrast(tm, false, io.Discard, stderr); rc != 0 {
			return rc
		}
		if rc := runThemeValidate(tm, eclipseSVG, includeBS, false, stdout, stderr); rc != 0 {
			return rc
		}
		return 0
	default:
		fmt.Fprintf(stderr, "umbra theme: unknown subcommand %q\n", sub)
		printThemeUsage(stderr)
		return 2
	}
}

func loadThemeInputs(root string) (*tokens.TokenMap, []byte, map[string][]byte, error) {
	raw, err := os.ReadFile(filepath.Join(root, "brand", "tokens", "umbra.json"))
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read brand/tokens/umbra.json: %w", err)
	}
	tm, err := tokens.Parse(raw)
	if err != nil {
		return nil, nil, nil, err
	}
	eclipse, err := os.ReadFile(filepath.Join(root, "brand", "logo", "eclipse.svg"))
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read brand/logo/eclipse.svg: %w", err)
	}
	logos := make(map[string][]byte, 2)
	for _, name := range []string{"penumbra", "glitch"} {
		b, err := os.ReadFile(filepath.Join(root, "brand", "logo", name+".svg"))
		if err != nil {
			return nil, nil, nil, fmt.Errorf("read brand/logo/%s.svg: %w", name, err)
		}
		logos[name] = b
	}
	return tm, eclipse, logos, nil
}

func runThemeBuildOrCheck(root string, tm *tokens.TokenMap, eclipse []byte, logos map[string][]byte, includeBS, checkOnly, jsonOut bool, stdout, stderr io.Writer) int {
	var stale, wrote []string

	readmeRaw, err := os.ReadFile(filepath.Join(root, "brand", "README.md"))
	if err != nil {
		stale = append(stale, "brand/README.md (missing)")
	} else {
		readme := strings.ReplaceAll(string(readmeRaw), "\r\n", "\n")
		if !strings.Contains(readme, tokens.ContrastTable(tm)) {
			stale = append(stale, "brand/README.md (contrast table: paste the output of `umbra theme contrast`)")
		}
	}

	outputs := tokens.RenderAll(tm, eclipse, includeBS)
	paths := make([]string, 0, len(outputs))
	for rel := range outputs {
		paths = append(paths, rel)
	}
	sort.Strings(paths)

	for _, rel := range paths {
		diskPath := filepath.Join(root, filepath.FromSlash(rel))
		want := outputs[rel]
		if existing, err := os.ReadFile(diskPath); err == nil {
			if strings.ReplaceAll(string(existing), "\r\n", "\n") == want {
				continue
			}
		}
		if checkOnly {
			stale = append(stale, rel)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(diskPath), 0o755); err != nil {
			fmt.Fprintf(stderr, "umbra theme build: mkdir %s: %v\n", rel, err)
			return 1
		}
		if err := os.WriteFile(diskPath, []byte(want), 0o644); err != nil {
			fmt.Fprintf(stderr, "umbra theme build: write %s: %v\n", rel, err)
			return 1
		}
		wrote = append(wrote, rel)
	}

	for _, wp := range tokens.Wallpapers(tm) {
		diskPath := filepath.Join(root, filepath.FromSlash(wp.RelPath))
		pngData, _ := os.ReadFile(diskPath)
		reason := tokens.CheckWallpaperPNG(tm, wp.LogoName, wp.Variant, logos[wp.LogoName], pngData)
		if reason == "" {
			continue
		}
		if checkOnly {
			stale = append(stale, fmt.Sprintf("%s (%s)", wp.RelPath, reason))
			continue
		}
		svg, err := tokens.WallpaperSVG(tm, wp.LogoName, wp.Variant, logos[wp.LogoName])
		if err != nil {
			fmt.Fprintf(stderr, "umbra theme build: %s: %v\n", wp.RelPath, err)
			return 1
		}
		sum := sha256.Sum256([]byte(svg))
		if err := renderStampedPNG(svg, diskPath, tokens.StampKey, hex.EncodeToString(sum[:]), tokens.WallWidth, tokens.WallHeight); err != nil {
			fmt.Fprintf(stderr, "umbra theme build: %s: %v\n", wp.RelPath, err)
			return 1
		}
		wrote = append(wrote, wp.RelPath)
	}

	previewRel := tokens.PreviewPath()
	previewDisk := filepath.Join(root, filepath.FromSlash(previewRel))
	previewData, _ := os.ReadFile(previewDisk)
	if reason := tokens.CheckPreviewPNG(previewData); reason != "" {
		if checkOnly {
			stale = append(stale, fmt.Sprintf("%s (%s)", previewRel, reason))
		} else {
			if err := renderStampedPNG(tokens.PreviewSVG(tm), previewDisk, tokens.PlaceholderKey, "TODO-OPERATOR", 1600, 900); err != nil {
				fmt.Fprintf(stderr, "umbra theme build: %s: %v\n", previewRel, err)
				return 1
			}
			wrote = append(wrote, previewRel)
		}
	}

	if jsonOut {
		res := map[string]any{
			"check_only": checkOnly,
			"outputs":    len(outputs),
			"wrote":      wrote,
			"stale":      stale,
			"ok":         len(stale) == 0,
		}
		if rc := writeJSON(stdout, stderr, res); rc != 0 {
			return rc
		}
	} else {
		for _, w := range wrote {
			fmt.Fprintf(stdout, "wrote %s\n", w)
		}
		if len(stale) > 0 {
			fmt.Fprintf(stdout, "stale or missing: %s\n", strings.Join(stale, ", "))
		} else if checkOnly {
			fmt.Fprintf(stdout, "themes: %d outputs current\n", len(outputs))
		}
	}

	if len(stale) > 0 {
		return 1
	}
	return 0
}

func runThemeContrast(tm *tokens.TokenMap, jsonOut bool, stdout, stderr io.Writer) int {
	rows, ok := tokens.CheckContrast(tm)
	if jsonOut {
		if rc := writeJSON(stdout, stderr, map[string]any{"ok": ok, "rows": rows}); rc != 0 {
			return rc
		}
	} else {
		fmt.Fprint(stdout, tokens.ContrastTable(tm))
		for _, r := range rows {
			if !r.Pass {
				fmt.Fprintf(stderr, "FAIL contrast %s: %s on %s %.2f < %.1f\n", r.Variant, r.Role, r.On, r.Ratio, r.Target)
			}
		}
	}
	if !ok {
		return 1
	}
	return 0
}

func runThemeDrift(root string, tm *tokens.TokenMap, includeBS, jsonOut bool, stdout, stderr io.Writer) int {
	scanDirs := []string{
		"themes",
		"brand/logo",
		"ai/docs/umbra/assets",
	}
	if includeBS {
		scanDirs = append(scanDirs,
			"bootstrapper/themes",
			"bootstrapper/env/.chezmoitemplates/starship",
			"bootstrapper/env/dot_config",
			"bootstrapper/internal/theme",
		)
	}

	files := make(map[string]string)
	for _, relDir := range scanDirs {
		absDir := filepath.Join(root, filepath.FromSlash(relDir))
		if _, err := os.Stat(absDir); os.IsNotExist(err) {
			continue
		}
		_ = filepath.WalkDir(absDir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(p))
			if ext == ".py" || ext == ".md" || ext == ".png" || filepath.Base(p) == ".gitkeep" {
				return nil
			}
			raw, err := os.ReadFile(p)
			if err != nil || !utf8.Valid(raw) {
				return nil
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return nil
			}
			files[filepath.ToSlash(rel)] = string(raw)
			return nil
		})
	}

	rep := tokens.CheckDrift(tm, files)
	if jsonOut {
		if rc := writeJSON(stdout, stderr, rep); rc != 0 {
			return rc
		}
	} else {
		fmt.Fprintf(stdout, "theme drift: %d value(s) not in the color map (%d files scanned)\n", rep.OffCount, rep.Scanned)
		for _, f := range rep.Findings {
			fmt.Fprintf(stdout, "  %s: %s\n", f.Path, strings.Join(f.Colors, " "))
		}
	}
	if rep.OffCount > 0 {
		return 1
	}
	return 0
}

func runThemeValidate(tm *tokens.TokenMap, eclipse []byte, includeBS, jsonOut bool, stdout, stderr io.Writer) int {
	outputs := tokens.RenderAll(tm, eclipse, includeBS)
	rep := tokens.ValidateOutputs(outputs)
	if jsonOut {
		if rc := writeJSON(stdout, stderr, rep); rc != 0 {
			return rc
		}
	} else {
		for _, fail := range rep.Failures {
			fmt.Fprintf(stderr, "FAIL %s\n", fail)
		}
		fmt.Fprintf(stdout, "validate: %d outputs, %d failure(s)\n", rep.Checked, len(rep.Failures))
	}
	if len(rep.Failures) > 0 {
		return 1
	}
	return 0
}

func renderStampedPNG(svg, destPath, key, val string, width, height int) error {
	rsvg, err := exec.LookPath("rsvg-convert")
	if err != nil {
		return fmt.Errorf("rsvg-convert not installed (needed only when re-rendering wallpaper PNGs)")
	}
	tmp, err := os.MkdirTemp("", "umbra-svg-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	src := filepath.Join(tmp, "in.svg")
	out := filepath.Join(tmp, "out.png")
	if err := os.WriteFile(src, []byte(svg), 0o644); err != nil {
		return err
	}
	cmd := exec.Command(rsvg, "-w", fmt.Sprint(width), "-h", fmt.Sprint(height), "-o", out, src)
	if combined, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("rsvg-convert: %w: %s", err, strings.TrimSpace(string(combined)))
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		return err
	}
	stamped, err := tokens.StampPNG(raw, key, val)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(destPath, stamped, 0o644)
}

func printThemeUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: umbra theme <subcommand> [--root dir] [--json]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  build     compile brand/tokens/umbra.json into all theme targets")
	fmt.Fprintln(w, "  check     verify generated themes, contrast table, and wallpaper stamps are current")
	fmt.Fprintln(w, "  contrast  print and verify WCAG AA contrast ratios for all variants")
	fmt.Fprintln(w, "  drift     scan tracked theme files for colors outside the token map")
	fmt.Fprintln(w, "  validate  parse and validate every generated theme output")
	fmt.Fprintln(w, "  verify    run check, drift, contrast, and validate in one pass")
}
