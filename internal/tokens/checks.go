package tokens

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ContrastRow records one WCAG contrast evaluation.
type ContrastRow struct {
	Variant string  `json:"variant"`
	Role    string  `json:"role"`
	On      string  `json:"on"`
	Ratio   float64 `json:"ratio"`
	Target  float64 `json:"target"`
	Pass    bool    `json:"pass"`
}

// Luminance computes WCAG 2.1 relative luminance for #RRGGBB.
func Luminance(hexColor string) float64 {
	h := Bare(hexColor)
	lin := func(part string) float64 {
		v, _ := strconv.ParseInt(part, 16, 64)
		x := float64(v) / 255.0
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(h[0:2]) + 0.7152*lin(h[2:4]) + 0.0722*lin(h[4:6])
}

// ContrastRatio returns the WCAG contrast ratio between two #RRGGBB colors.
func ContrastRatio(a, b string) float64 {
	la, lb := Luminance(a), Luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// CheckContrast evaluates all contrast targets in tm.Contrast across all variants.
func CheckContrast(tm *TokenMap) ([]ContrastRow, bool) {
	spec := tm.Contrast
	var rows []ContrastRow
	allPass := true

	add := func(variant, role, on string, r, target float64) {
		rounded := math.Round(r*100) / 100
		pass := rounded >= target
		if !pass {
			allPass = false
		}
		rows = append(rows, ContrastRow{
			Variant: variant,
			Role:    role,
			On:      on,
			Ratio:   r,
			Target:  target,
			Pass:    pass,
		})
	}

	for _, v := range tm.OrderedVariants() {
		for _, role := range spec.TextRoles {
			for _, on := range spec.On {
				add(v.Key, role, on, ContrastRatio(v.Roles[role], v.Roles[on]), spec.Text)
			}
		}
		for _, role := range spec.UIRoles {
			add(v.Key, role, "bg", ContrastRatio(v.Roles[role], v.Roles["bg"]), spec.UI)
		}
		add(v.Key, "fg", "selection", ContrastRatio(v.Roles["fg"], v.Roles["selection"]), spec.Text)
	}
	return rows, allPass
}

// ContrastTable formats the Markdown contrast table checked against brand/README.md.
func ContrastTable(tm *TokenMap) string {
	rows, _ := CheckContrast(tm)
	lines := make([]string, 0, len(rows)+2)
	lines = append(lines, "| variant | role | on | ratio | target |", "|---|---|---|---:|---:|")
	for _, r := range rows {
		targetStr := strconv.FormatFloat(r.Target, 'f', -1, 64)
		if !strings.Contains(targetStr, ".") {
			targetStr += ".0"
		}
		lines = append(lines, fmt.Sprintf("| %s | %s | %s | %.2f | %s |", r.Variant, r.Role, r.On, r.Ratio, targetStr))
	}
	return strings.Join(lines, "\n") + "\n"
}

// DriftFinding lists offending hex colors found in one file.
type DriftFinding struct {
	Path   string   `json:"path"`
	Colors []string `json:"colors"`
}

// DriftReport summarizes color drift across scanned files.
type DriftReport struct {
	Scanned  int            `json:"scanned"`
	OffCount int            `json:"off_count"`
	Findings []DriftFinding `json:"findings,omitempty"`
}

var (
	hexSixRe  = regexp.MustCompile(`#[0-9A-Fa-f]{6}`)
	rgbaHexRe = regexp.MustCompile(`rgba?\(([0-9A-Fa-f]{6})`)
	fishHexRe = regexp.MustCompile(`(?m)(?:\s|=)([0-9a-f]{6})(?:\s|$)`)
	kdlRGBRe  = regexp.MustCompile(`(?m)^\s*(?:base|background|emphasis_\d|player_\d+) (\d+) (\d+) (\d+)\s*$`)
)

// MapColors extracts every #RRGGBB color present in brand/tokens/umbra.json.
func MapColors(tm *TokenMap) map[string]bool {
	allowed := make(map[string]bool)
	for _, m := range hexColorRe.FindAllString(tm.RawJSON, -1) {
		allowed[strings.ToUpper(m)] = true
	}
	return allowed
}

// ColorsIn extracts all normalized uppercase #RRGGBB colors from a theme file's text.
func ColorsIn(path, text string) map[string]bool {
	found := make(map[string]bool)

	// Match #RRGGBB not followed by another hex digit (matches Python's negative lookahead).
	for _, loc := range hexSixRe.FindAllStringIndex(text, -1) {
		end := loc[1]
		if end < len(text) && isHexDigit(text[end]) {
			continue
		}
		found[strings.ToUpper(text[loc[0]:end])] = true
	}
	for _, sub := range rgbaHexRe.FindAllStringSubmatch(text, -1) {
		found["#"+strings.ToUpper(sub[1])] = true
	}
	if strings.HasSuffix(path, ".fish") {
		for _, sub := range fishHexRe.FindAllStringSubmatch(text, -1) {
			found["#"+strings.ToUpper(sub[1])] = true
		}
	}
	if strings.HasSuffix(path, ".kdl") {
		for _, sub := range kdlRGBRe.FindAllStringSubmatch(text, -1) {
			r, _ := strconv.Atoi(sub[1])
			g, _ := strconv.Atoi(sub[2])
			b, _ := strconv.Atoi(sub[3])
			found[fmt.Sprintf("#%02X%02X%02X", r, g, b)] = true
		}
	}
	return found
}

// CheckDrift verifies that every color in files belongs to tm's color map.
func CheckDrift(tm *TokenMap, files map[string]string) DriftReport {
	allowed := MapColors(tm)
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	rep := DriftReport{Scanned: len(paths)}
	for _, p := range paths {
		colors := ColorsIn(p, files[p])
		var off []string
		for c := range colors {
			if !allowed[c] {
				off = append(off, c)
			}
		}
		if len(off) > 0 {
			sort.Strings(off)
			rep.OffCount += len(off)
			rep.Findings = append(rep.Findings, DriftFinding{Path: p, Colors: off})
		}
	}
	return rep
}

// ValidationReport summarizes structural validation of rendered outputs.
type ValidationReport struct {
	Checked  int      `json:"checked"`
	Failures []string `json:"failures,omitempty"`
}

var (
	patGhostty  = regexp.MustCompile(`^(# .*|palette = \d+=#[0-9A-Fa-f]{6}|[a-z-]+ = #[0-9A-Fa-f]{6})$`)
	patKitty    = regexp.MustCompile(`^(# .*|[a-z_0-9]+ #[0-9A-Fa-f]{6})$`)
	patBtop     = regexp.MustCompile(`^(# .*|theme\[[a-z_]+\]="#[0-9A-Fa-f]{6}")$`)
	patTmux     = regexp.MustCompile(`^(# .*|set -g [a-z-]+ "[^"]+")$`)
	patHyprland = regexp.MustCompile(`^(# .*|\$umbra_[a-z]+ = rgb\([0-9a-f]{6}\)|general \{|\s+col\.[a-z_]+ = .+|\}|)$`)
	patWaybar   = regexp.MustCompile(`^(/\* .* \*/|@define-color umbra_[a-z]+ #[0-9A-Fa-f]{6};)$`)
	tomlKeyRe   = regexp.MustCompile(`^([A-Za-z0-9_.-]+|"[^"]+")\s*=`)
)

// OmarchyCoreKeys are the 24 keys required by Omarchy colors.toml (plan V14).
var OmarchyCoreKeys = []string{
	"mode", "accent", "selection", "muted",
	"background", "dark_background", "darker_background", "lighter_background",
	"foreground", "dark_foreground", "light_foreground", "bright_foreground",
	"red", "yellow", "green", "cyan", "blue", "magenta",
	"bright_red", "bright_yellow", "bright_green", "bright_cyan", "bright_blue", "bright_magenta",
}

// ValidateOutputs checks format validity for all generated outputs (pure Go stdlib).
func ValidateOutputs(outputs map[string]string) ValidationReport {
	paths := make([]string, 0, len(outputs))
	for rel := range outputs {
		if strings.HasPrefix(rel, "bootstrapper/") ||
			strings.HasSuffix(rel, ".md") ||
			strings.HasSuffix(rel, "LICENSE") ||
			strings.HasSuffix(rel, ".svg") ||
			strings.HasSuffix(rel, "icons.theme") {
			continue
		}
		paths = append(paths, rel)
	}
	sort.Strings(paths)

	rep := ValidationReport{Checked: len(paths)}
	for _, rel := range paths {
		text := outputs[rel]
		switch {
		case strings.HasSuffix(rel, ".json"):
			var v any
			if err := json.Unmarshal([]byte(text), &v); err != nil {
				rep.Failures = append(rep.Failures, fmt.Sprintf("%s: json: %v", rel, err))
			}
		case strings.HasSuffix(rel, ".tmTheme"):
			if err := validateXML(text); err != nil {
				rep.Failures = append(rep.Failures, fmt.Sprintf("%s: xml: %v", rel, err))
			}
		case strings.HasSuffix(rel, ".toml"):
			keys, err := validateSimpleTOML(text)
			if err != nil {
				rep.Failures = append(rep.Failures, fmt.Sprintf("%s: toml: %v", rel, err))
			} else if strings.HasSuffix(rel, "/colors.toml") && strings.HasPrefix(rel, "themes/omarchy/") {
				var missing []string
				for _, k := range OmarchyCoreKeys {
					if !keys[k] {
						missing = append(missing, k)
					}
				}
				if len(missing) > 0 {
					rep.Failures = append(rep.Failures, fmt.Sprintf("%s: missing Omarchy keys: %s", rel, strings.Join(missing, " ")))
				}
			}
		case strings.Contains(rel, "/ghostty/"):
			checkLines(rel, text, patGhostty, &rep.Failures)
		case strings.Contains(rel, "/kitty/"):
			checkLines(rel, text, patKitty, &rep.Failures)
		case strings.Contains(rel, "/hyprland/"):
			checkLines(rel, text, patHyprland, &rep.Failures)
		case strings.HasSuffix(rel, ".theme"):
			checkLines(rel, text, patBtop, &rep.Failures)
		case strings.HasSuffix(rel, ".tmux"):
			checkLines(rel, text, patTmux, &rep.Failures)
		case strings.HasSuffix(rel, ".css"):
			checkLines(rel, text, patWaybar, &rep.Failures)
		case strings.HasSuffix(rel, ".kdl"):
			if strings.Count(text, "{") != strings.Count(text, "}") {
				rep.Failures = append(rep.Failures, rel+": unbalanced braces")
			}
		case strings.HasSuffix(rel, ".lua"):
			if !strings.Contains(text, `vim.g.colors_name = "umbra"`) {
				rep.Failures = append(rep.Failures, rel+": missing vim.g.colors_name")
			}
		case strings.HasSuffix(rel, ".zsh"):
			if !strings.Contains(text, "export BAT_THEME=") {
				rep.Failures = append(rep.Failures, rel+": missing BAT_THEME export")
			}
		case strings.HasSuffix(rel, ".fish"):
			if !strings.Contains(text, "set -gx BAT_THEME") {
				rep.Failures = append(rep.Failures, rel+": missing BAT_THEME export")
			}
		}
	}
	return rep
}

func checkLines(rel, text string, pat *regexp.Regexp, failures *[]string) {
	for i, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		if !pat.MatchString(line) {
			*failures = append(*failures, fmt.Sprintf("%s:%d: unexpected line", rel, i+1))
			return
		}
	}
}

func validateXML(text string) error {
	dec := xml.NewDecoder(strings.NewReader(text))
	for {
		_, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func validateSimpleTOML(text string) (map[string]bool, error) {
	keys := make(map[string]bool)
	inMultiLine := false
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if inMultiLine {
			if strings.Contains(line, `"""`) {
				inMultiLine = false
			}
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			continue
		}
		m := tomlKeyRe.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("line %d: invalid TOML syntax %q", i+1, line)
		}
		k := strings.Trim(m[1], `"`)
		keys[k] = true
		if strings.Count(line, `"""`) == 1 {
			inMultiLine = true
		}
	}
	if inMultiLine {
		return nil, fmt.Errorf("unterminated multiline TOML string")
	}
	return keys, nil
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}
