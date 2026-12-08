package tokens

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func loadRepoTokens(t *testing.T) (string, *TokenMap, []byte) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "brand", "tokens", "umbra.json"))
	if err != nil {
		t.Fatalf("read umbra.json: %v", err)
	}
	tm, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse umbra.json: %v", err)
	}
	eclipse, err := os.ReadFile(filepath.Join(root, "brand", "logo", "eclipse.svg"))
	if err != nil {
		t.Fatalf("read eclipse.svg: %v", err)
	}
	return root, tm, eclipse
}

// TestByteForByteParityAgainstCommittedOutputs proves the pure-Go compiler
// reproduces every existing Python-generated text file, contrast table, and
// 4K wallpaper PNG SHA-256 stamp identically.
func TestByteForByteParityAgainstCommittedOutputs(t *testing.T) {
	root, tm, eclipse := loadRepoTokens(t)

	// 1. Contrast table in brand/README.md
	readmeRaw, err := os.ReadFile(filepath.Join(root, "brand", "README.md"))
	if err != nil {
		t.Fatalf("read brand/README.md: %v", err)
	}
	readme := normalizeLF(string(readmeRaw))
	wantTable := ContrastTable(tm)
	if !strings.Contains(readme, wantTable) {
		t.Errorf("brand/README.md does not contain expected contrast table:\n%s", wantTable)
	}

	// 2. All text outputs (including v1 bootstrapper copies while bootstrapper/ exists)
	_, hasBS := os.Stat(filepath.Join(root, "bootstrapper"))
	outputs := RenderAll(tm, eclipse, hasBS == nil)
	paths := make([]string, 0, len(outputs))
	for p := range outputs {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	for _, rel := range paths {
		diskPath := filepath.Join(root, filepath.FromSlash(rel))
		raw, err := os.ReadFile(diskPath)
		if err != nil {
			t.Errorf("missing generated file %s: %v", rel, err)
			continue
		}
		got := normalizeLF(string(raw))
		want := normalizeLF(outputs[rel])
		if got != want {
			t.Errorf("byte-for-byte mismatch in %s:\n--- got (%d bytes) ---\n%s\n--- want (%d bytes) ---\n%s",
				rel, len(got), firstDiff(got, want), len(want), firstDiff(want, got))
		}
	}

	// 3. All 6 wallpaper PNG stamps + preview.png
	logos := map[string][]byte{}
	for _, name := range []string{"penumbra", "glitch"} {
		b, err := os.ReadFile(filepath.Join(root, "brand", "logo", name+".svg"))
		if err != nil {
			t.Fatalf("read logo %s: %v", name, err)
		}
		logos[name] = b
	}
	for _, wp := range Wallpapers(tm) {
		pngBytes, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(wp.RelPath)))
		if err != nil {
			t.Errorf("missing wallpaper %s: %v", wp.RelPath, err)
			continue
		}
		if reason := CheckWallpaperPNG(tm, wp.LogoName, wp.Variant, logos[wp.LogoName], pngBytes); reason != "" {
			t.Errorf("wallpaper %s stale: %s", wp.RelPath, reason)
		}
	}
	previewBytes, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(PreviewPath())))
	if err != nil {
		t.Errorf("missing preview %s: %v", PreviewPath(), err)
	} else if reason := CheckPreviewPNG(previewBytes); reason != "" {
		t.Errorf("preview %s invalid: %s", PreviewPath(), reason)
	}
}

func TestContrastAndValidatePassAndDetectFailures(t *testing.T) {
	_, tm, eclipse := loadRepoTokens(t)

	rows, ok := CheckContrast(tm)
	if !ok || len(rows) == 0 {
		t.Fatalf("expected all WCAG contrast checks to pass, ok=%v rows=%d", ok, len(rows))
	}

	// Synthetic failing contrast: force fg to match bg.
	badTM := *tm
	badResolved := make(map[string]Variant, len(tm.Resolved))
	for k, v := range tm.Resolved {
		badResolved[k] = v
	}
	u := badResolved["umbra"]
	badRoles := make(map[string]string, len(u.Roles))
	for k, v := range u.Roles {
		badRoles[k] = v
	}
	badRoles["fg"] = badRoles["bg"]
	u.Roles = badRoles
	badResolved["umbra"] = u
	badTM.Resolved = badResolved
	if _, ok := CheckContrast(&badTM); ok {
		t.Fatal("expected CheckContrast to fail when fg == bg")
	}

	outputs := RenderAll(tm, eclipse, false)
	vrep := ValidateOutputs(outputs)
	if len(vrep.Failures) > 0 || vrep.Checked == 0 {
		t.Fatalf("ValidateOutputs failed: checked=%d failures=%v", vrep.Checked, vrep.Failures)
	}

	// Synthetic validation failures.
	broken := map[string]string{
		"themes/terminals/windows-terminal/umbra.json": "{not-json",
		"themes/omarchy/umbra/colors.toml":             `mode = "dark"` + "\n",
		"themes/zellij/umbra.kdl":                      "themes { umbra {\n",
	}
	brep := ValidateOutputs(broken)
	if len(brep.Failures) != 3 {
		t.Fatalf("expected 3 validation failures, got %d: %v", len(brep.Failures), brep.Failures)
	}
}

func TestDriftDetectsRogueColors(t *testing.T) {
	_, tm, eclipse := loadRepoTokens(t)
	outputs := RenderAll(tm, eclipse, false)

	// Clean outputs have 0 drift.
	clean := CheckDrift(tm, outputs)
	if clean.OffCount != 0 {
		t.Fatalf("expected 0 drift on generated outputs, got %+v", clean)
	}

	// Plant rogue colors in multiple formats (.zsh, .fish, .kdl).
	planted := map[string]string{
		"themes/shell/colors.zsh":  "export X=#123456\n",
		"themes/shell/colors.fish": "set -g fish_color_normal 123456\n",
		"themes/zellij/umbra.kdl":  "            base 18 52 86\n",
	}
	rep := CheckDrift(tm, planted)
	if rep.OffCount != 3 || len(rep.Findings) != 3 {
		t.Fatalf("expected 3 drift findings for #123456, got %+v", rep)
	}
}

func normalizeLF(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

func firstDiff(a, b string) string {
	al := strings.Split(a, "\n")
	bl := strings.Split(b, "\n")
	for i := 0; i < len(al) && i < len(bl); i++ {
		if al[i] != bl[i] {
			return al[i]
		}
	}
	if len(al) > len(bl) {
		return al[len(bl)]
	}
	return ""
}
