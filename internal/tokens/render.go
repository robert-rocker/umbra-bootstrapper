package tokens

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const (
	// OmarchyThemeDir is the mirrored Omarchy theme root directory.
	OmarchyThemeDir = "themes/omarchy/umbra"
	// OmarchyThemeURL is the public clone URL referenced in Omarchy theme README.
	OmarchyThemeURL = "https://github.com/robert-rocker/omarchy-umbra-theme.git"
)

// RenderAll compiles every text theme output from tm and eclipseSVG.
// When includeBootstrapper is true, it also produces the v1 bootstrapper copies.
func RenderAll(tm *TokenMap, eclipseSVG []byte, includeBootstrapper bool) map[string]string {
	out := map[string]string{
		OmarchyThemeDir + "/README.md":     RenderThemeReadme(tm),
		OmarchyThemeDir + "/LICENSE":       RenderThemeLicense(),
		"themes/nvim/colors/umbra.lua":     RenderNvim(tm),
		"themes/vscode/package.json":       RenderVSCodePackage(tm),
		"ai/docs/umbra/assets/eclipse.svg": string(eclipseSVG),
	}
	if includeBootstrapper {
		out["bootstrapper/internal/theme/tokens_gen.go"] = RenderGoTokens(tm, true)
	}

	for _, v := range tm.OrderedVariants() {
		dir := OmarchyDir(v)
		out[dir+"/colors.toml"] = RenderOmarchyColors(tm, v)
		out[dir+"/icons.theme"] = "Yaru-purple\n"
		out["themes/terminals/windows-terminal/"+v.Name+".json"] = RenderWindowsTerminal(v)
		out["themes/terminals/ghostty/"+v.Name] = RenderGhostty(tm, v)
		out["themes/terminals/alacritty/"+v.Name+".toml"] = RenderAlacritty(tm, v)
		out["themes/terminals/kitty/"+v.Name+".conf"] = RenderKitty(tm, v)
		out["themes/tmux/"+v.Name+".tmux"] = RenderTmux(tm, v)
		out["themes/zellij/"+v.Name+".kdl"] = RenderZellij(tm, v)
		out["themes/btop/"+v.Name+".theme"] = RenderBtop(tm, v)
		out["themes/hyprland/"+v.Name+".conf"] = RenderHyprland(tm, v)
		out["themes/waybar/"+v.Name+".css"] = RenderWaybar(tm, v)
		out["themes/shell/colors"+v.Suffix+".zsh"] = RenderZsh(tm, v)
		out["themes/shell/colors"+v.Suffix+".fish"] = RenderFish(tm, v)
		out["themes/bat/"+BatName(v)+".tmTheme"] = RenderBat(tm, v)
		out["themes/vscode/themes/"+v.Name+"-color-theme.json"] = RenderVSCodeTheme(tm, v)
		if includeBootstrapper {
			out["bootstrapper/env/.chezmoitemplates/starship/"+v.Key+".toml"] = RenderStarship(tm, v)
		}
	}

	if includeBootstrapper {
		// Byte-identical copies under bootstrapper/themes/ (ADR 0045, retired in Phase 4).
		var toCopy []string
		for rel := range out {
			if strings.HasPrefix(rel, "themes/") &&
				rel != OmarchyThemeDir+"/README.md" &&
				rel != OmarchyThemeDir+"/LICENSE" {
				toCopy = append(toCopy, rel)
			}
		}
		for _, rel := range toCopy {
			out["bootstrapper/"+rel] = out[rel]
		}
	}

	return out
}

// RenderOmarchyColors renders themes/omarchy/<name>/colors.toml.
func RenderOmarchyColors(tm *TokenMap, v Variant) string {
	c, ansi, bright := v.C, v.ANSI, v.Bright
	type kv struct{ k, val string }
	rows := []kv{
		{"mode", v.Kind},
		{},
		{"accent", c["ultraviolet"]},
		{"selection", v.Sel},
		{"muted", bright["black"]},
		{},
		{"background", c["umbra"]},
		{"dark_background", c["void"]},
		{"darker_background", c["void"]},
		{"lighter_background", c["penumbra"]},
		{},
		{"foreground", c["starlight"]},
		{"dark_foreground", c["ash"]},
		{"light_foreground", ansi["white"]},
		{"bright_foreground", bright["white"]},
		{},
		{"red", ansi["red"]},
		{"yellow", ansi["yellow"]},
		{"green", ansi["green"]},
		{"cyan", ansi["cyan"]},
		{"blue", ansi["blue"]},
		{"magenta", ansi["magenta"]},
		{},
		{"bright_red", bright["red"]},
		{"bright_yellow", bright["yellow"]},
		{"bright_green", bright["green"]},
		{"bright_cyan", bright["cyan"]},
		{"bright_blue", bright["blue"]},
		{"bright_magenta", bright["magenta"]},
		{},
		{"hyprland_active_border", fmt.Sprintf("rgba(%see) rgba(%see) %ddeg", Bare(c["ultraviolet"]), Bare(c["plasma"]), tm.Gradient.ActiveBorder.AngleDeg)},
		{"hyprland_inactive_border", fmt.Sprintf("rgba(%saa)", Bare(c["dusk"]))},
	}
	lines := make([]string, 0, len(rows)+1)
	lines = append(lines, "# "+tm.Header)
	for _, r := range rows {
		if r.k == "" {
			lines = append(lines, "")
		} else {
			lines = append(lines, fmt.Sprintf("%s = %q", r.k, r.val))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// RenderWindowsTerminal renders Windows Terminal JSON scheme with exact key ordering.
func RenderWindowsTerminal(v Variant) string {
	c := v.C
	name := v.Label
	if v.Key == "umbra" {
		name = "Umbra"
	}
	type wtScheme struct {
		Name                string `json:"name"`
		Background          string `json:"background"`
		Foreground          string `json:"foreground"`
		CursorColor         string `json:"cursorColor"`
		SelectionBackground string `json:"selectionBackground"`
		Black               string `json:"black"`
		Red                 string `json:"red"`
		Green               string `json:"green"`
		Yellow              string `json:"yellow"`
		Blue                string `json:"blue"`
		Purple              string `json:"purple"`
		Cyan                string `json:"cyan"`
		White               string `json:"white"`
		BrightBlack         string `json:"brightBlack"`
		BrightRed           string `json:"brightRed"`
		BrightGreen         string `json:"brightGreen"`
		BrightYellow        string `json:"brightYellow"`
		BrightBlue          string `json:"brightBlue"`
		BrightPurple        string `json:"brightPurple"`
		BrightCyan          string `json:"brightCyan"`
		BrightWhite         string `json:"brightWhite"`
	}
	s := wtScheme{
		Name:                name,
		Background:          c["umbra"],
		Foreground:          c["starlight"],
		CursorColor:         v.Cursor,
		SelectionBackground: v.Sel,
		Black:               v.ANSI["black"],
		Red:                 v.ANSI["red"],
		Green:               v.ANSI["green"],
		Yellow:              v.ANSI["yellow"],
		Blue:                v.ANSI["blue"],
		Purple:              v.ANSI["magenta"],
		Cyan:                v.ANSI["cyan"],
		White:               v.ANSI["white"],
		BrightBlack:         v.Bright["black"],
		BrightRed:           v.Bright["red"],
		BrightGreen:         v.Bright["green"],
		BrightYellow:        v.Bright["yellow"],
		BrightBlue:          v.Bright["blue"],
		BrightPurple:        v.Bright["magenta"],
		BrightCyan:          v.Bright["cyan"],
		BrightWhite:         v.Bright["white"],
	}
	return marshalIndentedJSON(s)
}

// RenderGhostty renders a Ghostty theme file.
func RenderGhostty(tm *TokenMap, v Variant) string {
	c := v.C
	lines := []string{"# " + tm.Header}
	for i, n := range tm.ANSIOrder {
		lines = append(lines, fmt.Sprintf("palette = %d=%s", i, v.ANSI[n]))
	}
	for i, n := range tm.ANSIOrder {
		lines = append(lines, fmt.Sprintf("palette = %d=%s", i+8, v.Bright[n]))
	}
	lines = append(lines,
		"background = "+c["umbra"],
		"foreground = "+c["starlight"],
		"cursor-color = "+v.Cursor,
		"selection-background = "+v.Sel,
		"selection-foreground = "+c["starlight"],
	)
	return strings.Join(lines, "\n") + "\n"
}

// RenderAlacritty renders an Alacritty TOML theme.
func RenderAlacritty(tm *TokenMap, v Variant) string {
	c := v.C
	lines := []string{
		"# " + tm.Header, "",
		"[colors.primary]",
		fmt.Sprintf("background = %q", c["umbra"]),
		fmt.Sprintf("foreground = %q", c["starlight"]), "",
		"[colors.cursor]",
		fmt.Sprintf("text = %q", c["umbra"]),
		fmt.Sprintf("cursor = %q", v.Cursor), "",
		"[colors.selection]",
		fmt.Sprintf("text = %q", c["starlight"]),
		fmt.Sprintf("background = %q", v.Sel), "",
	}
	for _, grp := range []struct {
		name string
		pal  map[string]string
	}{
		{"normal", v.ANSI},
		{"bright", v.Bright},
	} {
		lines = append(lines, "[colors."+grp.name+"]")
		for _, n := range tm.ANSIOrder {
			lines = append(lines, fmt.Sprintf("%s = %q", n, grp.pal[n]))
		}
		lines = append(lines, "")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
}

// RenderKitty renders a Kitty .conf theme.
func RenderKitty(tm *TokenMap, v Variant) string {
	c := v.C
	lines := []string{
		"# " + tm.Header,
		"foreground " + c["starlight"],
		"background " + c["umbra"],
		"selection_foreground " + c["starlight"],
		"selection_background " + v.Sel,
		"cursor " + v.Cursor,
		"active_border_color " + c["ultraviolet"],
		"inactive_border_color " + c["dusk"],
		"active_tab_foreground " + c["umbra"],
		"active_tab_background " + c["ultraviolet"],
		"inactive_tab_foreground " + c["ash"],
		"inactive_tab_background " + c["penumbra"],
	}
	for i, n := range tm.ANSIOrder {
		lines = append(lines, fmt.Sprintf("color%d %s", i, v.ANSI[n]))
	}
	for i, n := range tm.ANSIOrder {
		lines = append(lines, fmt.Sprintf("color%d %s", i+8, v.Bright[n]))
	}
	return strings.Join(lines, "\n") + "\n"
}

// RenderTmux renders a tmux style file.
func RenderTmux(tm *TokenMap, v Variant) string {
	c := v.C
	lines := []string{
		"# " + tm.Header,
		fmt.Sprintf(`set -g status-style "bg=%s,fg=%s"`, c["penumbra"], c["starlight"]),
		fmt.Sprintf(`set -g window-status-style "bg=%s,fg=%s"`, c["penumbra"], c["ash"]),
		fmt.Sprintf(`set -g window-status-current-style "bg=%s,fg=%s,bold"`, c["ultraviolet"], c["umbra"]),
		fmt.Sprintf(`set -g pane-border-style "fg=%s"`, c["dusk"]),
		fmt.Sprintf(`set -g pane-active-border-style "fg=%s"`, c["ultraviolet"]),
		fmt.Sprintf(`set -g message-style "bg=%s,fg=%s"`, c["penumbra"], c["plasma"]),
		fmt.Sprintf(`set -g mode-style "bg=%s,fg=%s"`, v.Sel, c["starlight"]),
		fmt.Sprintf(`set -g display-panes-active-colour "%s"`, c["plasma"]),
		fmt.Sprintf(`set -g display-panes-colour "%s"`, c["ash"]),
		fmt.Sprintf(`set -g clock-mode-colour "%s"`, c["ultraviolet"]),
	}
	return strings.Join(lines, "\n") + "\n"
}

// RenderZellij renders a Zellij KDL theme.
func RenderZellij(tm *TokenMap, v Variant) string {
	c := v.C
	comp := func(name, base, bg, e0, e1, e2, e3 string) string {
		return fmt.Sprintf(
			"        %s {\n            base %s\n            background %s\n            emphasis_0 %s\n            emphasis_1 %s\n            emphasis_2 %s\n            emphasis_3 %s\n        }\n",
			name, RGB(base), RGB(bg), RGB(e0), RGB(e1), RGB(e2), RGB(e3),
		)
	}
	fg, bg, sf := c["starlight"], c["umbra"], c["penumbra"]
	uv, pl, io, co := c["ultraviolet"], c["plasma"], c["ion"], c["corona"]

	var b strings.Builder
	b.WriteString(comp("text_unselected", fg, bg, co, io, c["ok"], pl))
	b.WriteString(comp("text_selected", fg, v.Sel, co, io, c["ok"], pl))
	b.WriteString(comp("ribbon_unselected", c["ash"], sf, c["error"], fg, io, pl))
	b.WriteString(comp("ribbon_selected", bg, uv, c["error"], co, io, pl))
	b.WriteString(comp("table_title", uv, bg, co, io, c["ok"], pl))
	b.WriteString(comp("table_cell_unselected", fg, bg, co, io, c["ok"], pl))
	b.WriteString(comp("table_cell_selected", fg, v.Sel, co, io, c["ok"], pl))
	b.WriteString(comp("list_unselected", fg, bg, co, io, c["ok"], pl))
	b.WriteString(comp("list_selected", fg, v.Sel, co, io, c["ok"], pl))
	b.WriteString(comp("frame_unselected", c["dusk"], bg, co, io, c["ok"], pl))
	b.WriteString(comp("frame_selected", uv, bg, co, io, c["ok"], pl))
	b.WriteString(comp("frame_highlight", pl, bg, co, io, c["ok"], uv))
	b.WriteString(comp("exit_code_success", c["ok"], bg, co, io, c["ok"], pl))
	b.WriteString(comp("exit_code_error", c["error"], bg, co, io, c["ok"], pl))

	players := []string{
		uv, pl, io, co, c["ok"], c["error"], c["link"],
		v.Bright["magenta"], v.Bright["cyan"], v.Bright["blue"],
	}
	b.WriteString("        multiplayer_user_colors {\n")
	for i, p := range players {
		fmt.Fprintf(&b, "            player_%d %s\n", i+1, RGB(p))
	}
	b.WriteString("        }\n")

	return fmt.Sprintf("// %s\nthemes {\n    %s {\n%s    }\n}\n", tm.Header, v.Name, b.String())
}

// RenderBtop renders a btop .theme file.
func RenderBtop(tm *TokenMap, v Variant) string {
	c := v.C
	type kv struct{ k, val string }
	keys := []kv{
		{"main_bg", c["umbra"]}, {"main_fg", c["starlight"]}, {"title", c["starlight"]}, {"hi_fg", c["plasma"]},
		{"selected_bg", v.Sel}, {"selected_fg", c["starlight"]}, {"inactive_fg", c["ash"]},
		{"graph_text", c["ash"]}, {"meter_bg", c["dusk"]}, {"proc_misc", c["ion"]},
		{"cpu_box", c["ultraviolet"]}, {"mem_box", c["ok"]}, {"net_box", c["plasma"]}, {"proc_box", c["ion"]},
		{"div_line", c["dusk"]},
		{"temp_start", c["ok"]}, {"temp_mid", c["corona"]}, {"temp_end", c["error"]},
		{"cpu_start", c["ultraviolet"]}, {"cpu_mid", c["plasma"]}, {"cpu_end", c["corona"]},
		{"free_start", c["ok"]}, {"free_mid", c["ok"]}, {"free_end", c["ion"]},
		{"cached_start", c["link"]}, {"cached_mid", c["link"]}, {"cached_end", c["ion"]},
		{"available_start", c["ion"]}, {"available_mid", c["ion"]}, {"available_end", c["ok"]},
		{"used_start", c["corona"]}, {"used_mid", c["plasma"]}, {"used_end", c["error"]},
		{"download_start", c["ion"]}, {"download_mid", c["link"]}, {"download_end", c["ultraviolet"]},
		{"upload_start", c["plasma"]}, {"upload_mid", c["corona"]}, {"upload_end", c["error"]},
		{"process_start", c["ultraviolet"]}, {"process_mid", c["plasma"]}, {"process_end", c["corona"]},
	}
	var b strings.Builder
	b.WriteString("# " + tm.Header + "\n")
	for _, item := range keys {
		fmt.Fprintf(&b, "theme[%s]=%q\n", item.k, item.val)
	}
	return b.String()
}

// RenderNvim renders the single multi-variant Neovim Lua colorscheme.
func RenderNvim(tm *TokenMap) string {
	var tables, term []string
	for _, v := range tm.OrderedVariants() {
		parts := make([]string, 0, len(CoreNames)+3)
		for _, k := range CoreNames {
			parts = append(parts, fmt.Sprintf("%s = %q", k, v.C[k]))
		}
		parts = append(parts,
			fmt.Sprintf("sel = %q", v.Sel),
			fmt.Sprintf("cursor = %q", v.Cursor),
			fmt.Sprintf("kind = %q", v.Kind),
		)
		tables = append(tables, "  "+v.Key+" = { "+strings.Join(parts, ", ")+" },")

		tvals := make([]string, 0, 16)
		for _, n := range tm.ANSIOrder {
			tvals = append(tvals, fmt.Sprintf("%q", v.ANSI[n]))
		}
		for _, n := range tm.ANSIOrder {
			tvals = append(tvals, fmt.Sprintf("%q", v.Bright[n]))
		}
		term = append(term, "  "+v.Key+" = { "+strings.Join(tvals, ", ")+" },")
	}

	return fmt.Sprintf(`-- %s
-- Umbra for Neovim. Variants: umbra, void, lux (set vim.g.umbra_variant before :colorscheme umbra).
local variants = {
%s
}
local terminal = {
%s
}
local name = vim.g.umbra_variant
if not variants[name] then name = "umbra" end
local c = variants[name]
vim.cmd("highlight clear")
if vim.fn.exists("syntax_on") == 1 then vim.cmd("syntax reset") end
vim.o.background = c.kind == "light" and "light" or "dark"
vim.g.colors_name = "umbra"
local function hi(group, spec) vim.api.nvim_set_hl(0, group, spec) end
hi("Normal", { fg = c.starlight, bg = c.umbra })
hi("NormalFloat", { fg = c.starlight, bg = c.penumbra })
hi("FloatBorder", { fg = c.dusk, bg = c.penumbra })
hi("CursorLine", { bg = c.penumbra })
hi("CursorLineNr", { fg = c.ultraviolet, bold = true })
hi("LineNr", { fg = c.ash })
hi("Visual", { bg = c.sel })
hi("Search", { fg = c.umbra, bg = c.corona })
hi("IncSearch", { fg = c.umbra, bg = c.plasma })
hi("Cursor", { fg = c.umbra, bg = c.cursor })
hi("Pmenu", { fg = c.starlight, bg = c.penumbra })
hi("PmenuSel", { fg = c.starlight, bg = c.sel })
hi("StatusLine", { fg = c.starlight, bg = c.penumbra })
hi("StatusLineNC", { fg = c.ash, bg = c.penumbra })
hi("WinSeparator", { fg = c.dusk })
hi("VertSplit", { fg = c.dusk })
hi("Comment", { fg = c.ash, italic = true })
hi("String", { fg = c.ok })
hi("Number", { fg = c.corona })
hi("Constant", { fg = c.corona })
hi("Keyword", { fg = c.ultraviolet })
hi("Statement", { fg = c.ultraviolet })
hi("Function", { fg = c.ion })
hi("Type", { fg = c.link })
hi("Identifier", { fg = c.starlight })
hi("Special", { fg = c.plasma })
hi("PreProc", { fg = c.plasma })
hi("Title", { fg = c.plasma, bold = true })
hi("Underlined", { fg = c.link, underline = true })
hi("Error", { fg = c.error })
hi("ErrorMsg", { fg = c.error })
hi("WarningMsg", { fg = c.corona })
hi("DiagnosticError", { fg = c.error })
hi("DiagnosticWarn", { fg = c.corona })
hi("DiagnosticInfo", { fg = c.ion })
hi("DiagnosticHint", { fg = c.ash })
hi("DiffAdd", { fg = c.ok })
hi("DiffDelete", { fg = c.error })
hi("DiffChange", { fg = c.corona })
for i, color in ipairs(terminal[name]) do vim.g["terminal_color_" .. (i - 1)] = color end
`, tm.Header, strings.Join(tables, "\n"), strings.Join(term, "\n"))
}

// RenderVSCodePackage renders themes/vscode/package.json.
func RenderVSCodePackage(tm *TokenMap) string {
	type themeEntry struct {
		Label   string `json:"label"`
		UITheme string `json:"uiTheme"`
		Path    string `json:"path"`
	}
	type contributes struct {
		Themes []themeEntry `json:"themes"`
	}
	type engines struct {
		VSCode string `json:"vscode"`
	}
	type vscodePkg struct {
		Name        string      `json:"name"`
		DisplayName string      `json:"displayName"`
		Description string      `json:"description"`
		Version     string      `json:"version"`
		Publisher   string      `json:"publisher"`
		License     string      `json:"license"`
		Engines     engines     `json:"engines"`
		Categories  []string    `json:"categories"`
		Contributes contributes `json:"contributes"`
	}

	var entries []themeEntry
	for _, v := range tm.OrderedVariants() {
		uiTheme := "vs-dark"
		if v.Kind == "light" {
			uiTheme = "vs"
		}
		entries = append(entries, themeEntry{
			Label:   v.Label,
			UITheme: uiTheme,
			Path:    fmt.Sprintf("./themes/%s-color-theme.json", v.Name),
		})
	}
	pkg := vscodePkg{
		Name:        "umbra-theme",
		DisplayName: "Umbra",
		Description: "Umbra color themes: umbra, void, lux. " + tm.Header,
		Version:     tm.Version,
		Publisher:   "umbra",
		License:     "MIT",
		Engines:     engines{VSCode: "^1.70.0"},
		Categories:  []string{"Themes"},
		Contributes: contributes{Themes: entries},
	}
	return marshalIndentedJSON(pkg)
}

type orderedKV struct {
	Key string
	Val string
}

type orderedStringMap []orderedKV

func (m orderedStringMap) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, kv := range m {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, err := json.Marshal(kv.Key)
		if err != nil {
			return nil, err
		}
		vb, err := json.Marshal(kv.Val)
		if err != nil {
			return nil, err
		}
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// RenderVSCodeTheme renders themes/vscode/themes/<name>-color-theme.json.
func RenderVSCodeTheme(tm *TokenMap, v Variant) string {
	c := v.C
	sideBg := c["penumbra"]
	if v.Kind == "dark" {
		sideBg = c["void"]
	}
	colors := orderedStringMap{
		{"editor.background", c["umbra"]},
		{"editor.foreground", c["starlight"]},
		{"editor.lineHighlightBackground", c["penumbra"]},
		{"editor.selectionBackground", v.Sel},
		{"editorCursor.foreground", v.Cursor},
		{"editorLineNumber.foreground", c["ash"]},
		{"editorLineNumber.activeForeground", c["ultraviolet"]},
		{"sideBar.background", sideBg},
		{"sideBar.foreground", c["starlight"]},
		{"activityBar.background", sideBg},
		{"activityBar.foreground", c["starlight"]},
		{"activityBarBadge.background", c["plasma"]},
		{"activityBarBadge.foreground", c["umbra"]},
		{"statusBar.background", c["penumbra"]},
		{"statusBar.foreground", c["starlight"]},
		{"titleBar.activeBackground", c["penumbra"]},
		{"titleBar.activeForeground", c["starlight"]},
		{"tab.activeBackground", c["umbra"]},
		{"tab.inactiveBackground", c["penumbra"]},
		{"tab.activeForeground", c["starlight"]},
		{"tab.inactiveForeground", c["ash"]},
		{"focusBorder", c["ultraviolet"]},
		{"panel.border", c["dusk"]},
		{"editorGroup.border", c["dusk"]},
		{"button.background", c["ultraviolet"]},
		{"button.foreground", c["umbra"]},
		{"textLink.foreground", c["link"]},
		{"errorForeground", c["error"]},
		{"terminal.background", c["umbra"]},
		{"terminal.foreground", c["starlight"]},
	}
	for _, n := range tm.ANSIOrder {
		capName := strings.ToUpper(n[:1]) + n[1:]
		colors = append(colors,
			orderedKV{"terminal.ansi" + capName, v.ANSI[n]},
			orderedKV{"terminal.ansiBright" + capName, v.Bright[n]},
		)
	}

	type tokSettings struct {
		Foreground string `json:"foreground"`
		FontStyle  string `json:"fontStyle,omitempty"`
	}
	type tokRule struct {
		Scope    []string    `json:"scope"`
		Settings tokSettings `json:"settings"`
	}
	tok := func(scope []string, fg, style string) tokRule {
		return tokRule{Scope: scope, Settings: tokSettings{Foreground: fg, FontStyle: style}}
	}
	tokenColors := []tokRule{
		tok([]string{"comment"}, c["ash"], "italic"),
		tok([]string{"string"}, c["ok"], ""),
		tok([]string{"constant.numeric", "constant.language", "constant.character"}, c["corona"], ""),
		tok([]string{"keyword", "storage"}, c["ultraviolet"], ""),
		tok([]string{"entity.name.function", "support.function"}, c["ion"], ""),
		tok([]string{"entity.name.type", "entity.name.class", "support.type", "support.class"}, c["link"], ""),
		tok([]string{"entity.name.tag"}, c["plasma"], ""),
		tok([]string{"entity.other.attribute-name"}, c["corona"], ""),
		tok([]string{"variable"}, c["starlight"], ""),
		tok([]string{"invalid"}, c["error"], ""),
		tok([]string{"markup.heading"}, c["plasma"], "bold"),
		tok([]string{"markup.underline.link"}, c["link"], "underline"),
	}

	type vscodeDoc struct {
		Name        string           `json:"name"`
		Type        string           `json:"type"`
		Colors      orderedStringMap `json:"colors"`
		TokenColors []tokRule        `json:"tokenColors"`
	}
	return marshalIndentedJSON(vscodeDoc{
		Name:        v.Label,
		Type:        v.Kind,
		Colors:      colors,
		TokenColors: tokenColors,
	})
}

// RenderHyprland renders themes/hyprland/<name>.conf.
func RenderHyprland(tm *TokenMap, v Variant) string {
	c := v.C
	border := tm.Gradient.ActiveBorder
	lines := []string{"# " + tm.Header}
	for _, k := range CoreNames {
		lines = append(lines, fmt.Sprintf("$umbra_%s = rgb(%s)", k, Bare(c[k])))
	}
	activeLine := fmt.Sprintf("    col.active_border = rgba(%see) rgba(%see) %ddeg",
		Bare(c["ultraviolet"]), Bare(c["plasma"]), border.AngleDeg)
	if v.Kind == "dark" {
		activeLine = fmt.Sprintf("    col.active_border = rgba(%see) rgba(%see) %ddeg",
			Bare(border.From), Bare(border.To), border.AngleDeg)
	}
	lines = append(lines,
		"",
		"general {",
		activeLine,
		fmt.Sprintf("    col.inactive_border = rgba(%saa)", Bare(c["dusk"])),
		"}",
	)
	return strings.Join(lines, "\n") + "\n"
}

// RenderWaybar renders themes/waybar/<name>.css.
func RenderWaybar(tm *TokenMap, v Variant) string {
	c := v.C
	lines := []string{"/* " + tm.Header + " */"}
	for _, k := range CoreNames {
		lines = append(lines, fmt.Sprintf("@define-color umbra_%s %s;", k, c[k]))
	}
	lines = append(lines, fmt.Sprintf("@define-color umbra_selection %s;", v.Sel))
	return strings.Join(lines, "\n") + "\n"
}

// RenderZsh renders themes/shell/colors*.zsh.
func RenderZsh(tm *TokenMap, v Variant) string {
	return fmt.Sprintf(`# %s
# Umbra colors for zsh tools (Phase 1, ADR 0013). Loaded by ~/.zshrc after fzf.zsh.

export FZF_DEFAULT_OPTS="${FZF_DEFAULT_OPTS:-} --color=%s"
export BAT_THEME="%s"
ZSH_AUTOSUGGEST_HIGHLIGHT_STYLE="fg=%s"
`, tm.Header, FZFColors(v), BatName(v), v.Bright["black"])
}

// RenderFish renders themes/shell/colors*.fish.
func RenderFish(tm *TokenMap, v Variant) string {
	bareC := make(map[string]string, len(v.C))
	for k, val := range v.C {
		bareC[k] = Bare(val)
	}
	muted := Bare(v.Bright["black"])
	sel := Bare(v.Sel)
	lines := []string{
		"# " + tm.Header,
		"# Umbra colors for fish (theme only, ADR 0004; Phase 1, ADR 0013).",
		"",
		"set -g fish_color_normal " + bareC["starlight"],
		"set -g fish_color_command " + bareC["ion"],
		"set -g fish_color_keyword " + bareC["ultraviolet"],
		"set -g fish_color_quote " + bareC["ok"],
		"set -g fish_color_redirection " + bareC["plasma"],
		"set -g fish_color_end " + bareC["corona"],
		"set -g fish_color_error " + bareC["error"],
		"set -g fish_color_param " + bareC["starlight"],
		"set -g fish_color_comment " + bareC["ash"],
		"set -g fish_color_operator " + bareC["plasma"],
		"set -g fish_color_escape " + bareC["ion"],
		"set -g fish_color_autosuggestion " + muted,
		"set -g fish_color_selection --background=" + sel,
		"set -g fish_color_search_match --background=" + sel,
		"set -g fish_color_cancel " + bareC["error"],
		"set -g fish_pager_color_prefix " + bareC["ultraviolet"],
		"set -g fish_pager_color_completion " + bareC["starlight"],
		"set -g fish_pager_color_description " + bareC["ash"],
		"set -g fish_pager_color_progress " + bareC["ion"],
		"",
		fmt.Sprintf(`set -gx FZF_DEFAULT_OPTS "$FZF_DEFAULT_OPTS --color=%s"`, FZFColors(v)),
		fmt.Sprintf(`set -gx BAT_THEME "%s"`, BatName(v)),
	}
	return strings.Join(lines, "\n") + "\n"
}

// RenderBat renders themes/bat/Umbra*.tmTheme (XML plist).
func RenderBat(tm *TokenMap, v Variant) string {
	c := v.C
	setting := func(name, scope, fg, style string) string {
		parts := []string{
			fmt.Sprintf("\t\t\t<key>name</key>\n\t\t\t<string>%s</string>", name),
			fmt.Sprintf("\t\t\t<key>scope</key>\n\t\t\t<string>%s</string>", scope),
			"\t\t\t<key>settings</key>\n\t\t\t<dict>",
		}
		if fg != "" {
			parts = append(parts, fmt.Sprintf("\t\t\t\t<key>foreground</key>\n\t\t\t\t<string>%s</string>", fg))
		}
		if style != "" {
			parts = append(parts, fmt.Sprintf("\t\t\t\t<key>fontStyle</key>\n\t\t\t\t<string>%s</string>", style))
		}
		parts = append(parts, "\t\t\t</dict>")
		return "\t\t<dict>\n" + strings.Join(parts, "\n") + "\n\t\t</dict>"
	}

	scopes := []struct{ name, scope, fg, style string }{
		{"Comment", "comment", c["ash"], "italic"},
		{"String", "string", c["ok"], ""},
		{"Number, constant", "constant.numeric, constant.language, constant.character", c["corona"], ""},
		{"Keyword, storage", "keyword, storage", c["ultraviolet"], ""},
		{"Function", "entity.name.function, support.function", c["ion"], ""},
		{"Type, class", "entity.name.type, entity.name.class, support.type, support.class", c["link"], ""},
		{"Tag", "entity.name.tag", c["plasma"], ""},
		{"Attribute", "entity.other.attribute-name", c["corona"], ""},
		{"Variable", "variable", c["starlight"], ""},
		{"Invalid", "invalid", c["error"], ""},
		{"Heading", "markup.heading", c["plasma"], "bold"},
		{"Inserted", "markup.inserted", c["ok"], ""},
		{"Deleted", "markup.deleted", c["error"], ""},
		{"Changed", "markup.changed", c["corona"], ""},
		{"Link", "markup.underline.link", c["link"], "underline"},
	}

	generalPairs := []struct{ k, val string }{
		{"background", c["umbra"]},
		{"foreground", c["starlight"]},
		{"caret", v.Cursor},
		{"selection", v.Sel},
		{"lineHighlight", c["penumbra"]},
		{"gutterForeground", c["ash"]},
	}
	var genLines []string
	for _, g := range generalPairs {
		genLines = append(genLines, fmt.Sprintf("\t\t\t\t<key>%s</key>\n\t\t\t\t<string>%s</string>", g.k, g.val))
	}
	var bodyLines []string
	for _, s := range scopes {
		bodyLines = append(bodyLines, setting(s.name, s.scope, s.fg, s.style))
	}

	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!-- %s -->
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>name</key>
	<string>%s</string>
	<key>settings</key>
	<array>
		<dict>
			<key>settings</key>
			<dict>
%s
			</dict>
		</dict>
%s
	</array>
</dict>
</plist>
`, tm.Header, BatName(v), strings.Join(genLines, "\n"), strings.Join(bodyLines, "\n"))
}

// RenderStarship renders Starship prompt config for a variant.
func RenderStarship(tm *TokenMap, v Variant) string {
	var palLines []string
	for _, name := range CoreNames {
		palLines = append(palLines, fmt.Sprintf("%s = %q", name, v.C[name]))
	}
	return fmt.Sprintf(`# %s
# Umbra prompt (Phase 1, ADR 0013); colors come from the palette below.
"$schema" = 'https://starship.rs/config-schema.json'

palette = "umbra"
add_newline = true
command_timeout = 500

format = """
[╭─](ultraviolet)$username$hostname$directory$git_branch$git_status$nodejs$python$rust$docker_context$kubernetes
[╰─](ultraviolet)$character"""
right_format = """$cmd_duration"""

[character]
success_symbol = "[➜](bold plasma)"
error_symbol = "[✗](bold error)"
vimcmd_symbol = "[←](bold ion)"

[username]
style_user = "ion"
style_root = "bold error"
format = "[$user]($style)@"

[hostname]
ssh_only = true
style = "ash"
format = "[$hostname]($style) "

[directory]
style = "bold starlight"
read_only_style = "error"
truncation_length = 3
format = "[$path]($style)[$read_only]($read_only_style) "

[git_branch]
style = "ultraviolet"
format = "[$symbol$branch]($style) "

[git_status]
style = "corona"
format = "([$all_status$ahead_behind]($style) )"

[nodejs]
style = "ok"
format = "[$symbol($version)]($style) "

[python]
style = "corona"
format = "[$symbol$pyenv_prefix($version)]($style) "

[rust]
style = "error"
format = "[$symbol($version)]($style) "

[docker_context]
style = "link"
format = "[$symbol$context]($style) "

[kubernetes]
disabled = false
style = "plasma"
format = '[$symbol$context( \($namespace\))]($style) '

[cmd_duration]
style = "ash"
min_time = 2000
format = "[$duration]($style)"

[palettes.umbra]
%s
`, tm.Header, strings.Join(palLines, "\n"))
}

// RenderGoTokens renders gofmt-aligned Go token tables for umbra-setup / tui.
func RenderGoTokens(tm *TokenMap, gradients bool) string {
	out := []string{
		"// Code generated by themes/generate.py from brand/tokens/umbra.json. DO NOT EDIT.",
		"",
		"package theme",
		"",
		"// Roles maps variant → role → hex (brand/tokens/umbra.json `variants`).",
		"var Roles = map[string]map[string]string{",
	}
	maxRole := 0
	for _, r := range RoleOrder {
		if len(r) > maxRole {
			maxRole = len(r)
		}
	}
	w := maxRole + 3
	for _, v := range tm.OrderedVariants() {
		out = append(out, fmt.Sprintf("\t%q: {", v.Key))
		for _, r := range RoleOrder {
			label := fmt.Sprintf("%q:", r)
			pad := strings.Repeat(" ", w-len(label))
			out = append(out, fmt.Sprintf("\t\t%s%s %q,", label, pad, v.Roles[r]))
		}
		out = append(out, "\t},")
	}
	out = append(out,
		"}",
		"",
		"// ANSI maps variant → the 16 terminal colors, normal 0–7 then bright 8–15.",
		"var ANSI = map[string][16]string{",
	)
	maxKey := 0
	for _, k := range VariantOrder {
		if len(k) > maxKey {
			maxKey = len(k)
		}
	}
	kw := maxKey + 3
	for _, v := range tm.OrderedVariants() {
		vals := make([]string, 0, 16)
		for _, n := range tm.ANSIOrder {
			vals = append(vals, fmt.Sprintf("%q", v.ANSI[n]))
		}
		for _, n := range tm.ANSIOrder {
			vals = append(vals, fmt.Sprintf("%q", v.Bright[n]))
		}
		label := fmt.Sprintf("%q:", v.Key)
		pad := strings.Repeat(" ", kw-len(label))
		out = append(out, fmt.Sprintf("\t%s%s {%s},", label, pad, strings.Join(vals, ", ")))
	}
	out = append(out, "}")

	if gradients {
		border := tm.Gradient.ActiveBorder
		corona := make([]string, 0, len(tm.Gradient.Corona))
		for _, h := range tm.Gradient.Corona {
			corona = append(corona, fmt.Sprintf("%q", h))
		}
		out = append(out,
			"",
			"// Gradients are the map's `gradient` stops (dark values; lux builds its own from roles).",
			"var Gradients = map[string][]string{",
			fmt.Sprintf("\t\"activeBorder\": {%q, %q},", border.From, border.To),
			fmt.Sprintf("\t\"corona\":       {%s},", strings.Join(corona, ", ")),
			"}",
			"",
			"// ActiveBorderAngle is gradient.activeBorder.angleDeg.",
			fmt.Sprintf("const ActiveBorderAngle = %d", border.AngleDeg),
		)
	}
	return strings.Join(out, "\n") + "\n"
}

// RenderThemeReadme renders themes/omarchy/umbra/README.md.
func RenderThemeReadme(tm *TokenMap) string {
	var colorRows strings.Builder
	for _, n := range CoreNames {
		p := tm.Palette[n]
		fmt.Fprintf(&colorRows, "| %s | `%s` | %s |\n", n, p.Value, p.Role)
	}
	return fmt.Sprintf(`<!-- %s -->
# Umbra · Omarchy theme

*%s* The Umbra palette for [Omarchy](https://learn.omacom.io): deep violet-black surfaces, an ultraviolet accent, plasma and ion highlights.

## Install

`+"```sh"+`
omarchy theme install %s
omarchy theme set umbra
`+"```"+`

Or from the Omarchy menu: Install > Style > Theme, then paste the repo URL. `+"`omarchy theme install`"+` clones this repo into `+"`~/.config/omarchy/themes/umbra`"+` and applies it, so `+"`omarchy theme set umbra`"+` is only needed to switch back to it later.

## Screenshot

![Umbra on Omarchy](preview.png)

TODO-OPERATOR: `+"`preview.png`"+` is a placeholder until a real screenshot is taken (16:9, a terminal and an editor, the theme's own wallpaper, no cursor, notifications or personal data).

## Files

| File | Purpose |
|---|---|
| `+"`colors.toml`"+` | the core keys Omarchy renders every app config from |
| `+"`icons.theme`"+` | icon theme name |
| `+"`backgrounds/umbra-glitch.png`, `backgrounds/umbra-penumbra.png`"+` | wallpapers, %d×%d (16:9) |
| `+"`preview.png`"+` | screenshot for the theme menu and omarchy.org |
| `+"`scripts/verify.sh`"+` | layout check (`+"`bash scripts/verify.sh`"+`) |

## Colors

| name | hex | role |
|---|---|---|
%s
Every file is generated from Umbra's brand tokens by `+"`themes/generate.py`"+` in the Umbra repo; edits here are overwritten.

## License

- `+"`colors.toml`"+`, `+"`icons.theme`"+`, `+"`README.md`"+`, `+"`scripts/`"+`: MIT.
- `+"`backgrounds/`"+`, `+"`preview.png`"+`: CC BY 4.0.

See [LICENSE](LICENSE).
`, tm.Header, tm.Tagline, OmarchyThemeURL, WallWidth, WallHeight, colorRows.String())
}

// RenderThemeLicense renders themes/omarchy/umbra/LICENSE.
func RenderThemeLicense() string {
	return `MIT License

Copyright (c) 2026 Robertcl795

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

---

The images in ` + "`backgrounds/`" + ` and ` + "`preview.png`" + ` are licensed under the
Creative Commons Attribution 4.0 International License (CC BY 4.0), not MIT:
https://creativecommons.org/licenses/by/4.0/
Attribution: "Umbra" by Robertcl795.
`
}

func marshalIndentedJSON(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	// Match Python json.dumps(ensure_ascii=True) for non-ASCII runes (e.g. em-dash \u2014).
	var out strings.Builder
	for _, r := range buf.String() {
		if r > 0x7f {
			fmt.Fprintf(&out, "\\u%04x", r)
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}
