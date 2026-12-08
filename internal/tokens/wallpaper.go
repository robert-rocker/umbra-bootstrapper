package tokens

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"regexp"
	"strings"
)

const (
	// WallWidth and WallHeight are the 4K 16:9 Omarchy wallpaper dimensions.
	WallWidth  = 3840
	WallHeight = 2160
	// StampKey is the PNG tEXt key storing the SHA-256 of the source SVG.
	StampKey = "umbra:source-sha256"
	// PlaceholderKey marks the placeholder preview.png.
	PlaceholderKey = "umbra:placeholder"
)

var (
	pngMagic      = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	titleTagRe    = regexp.MustCompile(`\s*<title>.*?</title>`)
	hexColorRe    = regexp.MustCompile(`#[0-9A-Fa-f]{6}\b`)
	wallpaperKind = []string{"penumbra", "glitch"}
)

// WallpaperSpec identifies one generated Omarchy wallpaper PNG.
type WallpaperSpec struct {
	RelPath  string
	LogoName string
	Variant  Variant
}

// Wallpapers returns the canonical list of 6 Omarchy wallpaper PNG specs.
func Wallpapers(tm *TokenMap) []WallpaperSpec {
	var out []WallpaperSpec
	for _, v := range tm.OrderedVariants() {
		for _, kind := range wallpaperKind {
			out = append(out, WallpaperSpec{
				RelPath:  fmt.Sprintf("%s/backgrounds/%s-%s.png", OmarchyDir(v), v.Name, kind),
				LogoName: kind,
				Variant:  v,
			})
		}
	}
	return out
}

// PreviewPath returns the relative path of the Omarchy preview PNG.
func PreviewPath() string {
	return OmarchyThemeDir + "/preview.png"
}

// WallpaperSVG renders the 4K SVG source for a wallpaper variant from raw brand logo SVG bytes.
func WallpaperSVG(tm *TokenMap, name string, v Variant, logoSVG []byte) (string, error) {
	body, err := extractLogoBody(string(logoSVG))
	if err != nil {
		return "", err
	}

	c := v.C
	u := tm.Resolved["umbra"]
	scale := 10
	extra := ""
	if name != "penumbra" {
		scale = 11
		cuts := []int{63, 67, 76, 84, 91, 97}
		y0 := WallHeight/2 - 60*scale
		var eb strings.Builder
		for _, cy := range cuts {
			fmt.Fprintf(&eb, `<rect x="0" y="%d" width="%d" height="2" fill="%s" opacity=".6"/>`,
				y0+cy*scale, WallWidth, c["dusk"])
		}
		extra = eb.String()
	}

	size := 120 * scale
	x := (WallWidth - size) / 2
	y := (WallHeight - size) / 2

	swap := make(map[string]string)
	for _, k := range CoreNames {
		if u.C[k] != c[k] {
			swap[strings.ToUpper(u.C[k])] = c[k]
		}
	}
	logo := hexColorRe.ReplaceAllStringFunc(body, func(match string) string {
		if repl, ok := swap[strings.ToUpper(match)]; ok {
			return repl
		}
		return match
	})

	return fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">`+"\n"+
			"<!-- %s -->\n"+
			`<defs><radialGradient id="bg" cx=".5" cy=".5" r=".75">`+
			`<stop offset="0" stop-color="%s"/><stop offset="1" stop-color="%s"/>`+
			`</radialGradient></defs>`+"\n"+
			`<rect width="%d" height="%d" fill="url(#bg)"/>`+"\n%s\n"+
			`<g transform="translate(%d %d) scale(%d)">`+"\n%s\n</g>\n</svg>\n",
		WallWidth, WallHeight, WallWidth, WallHeight,
		tm.Header,
		c["umbra"], c["void"],
		WallWidth, WallHeight, extra,
		x, y, scale, logo,
	), nil
}

// PreviewSVG renders the placeholder preview SVG.
func PreviewSVG(tm *TokenMap) string {
	c := tm.Resolved["umbra"].C
	return fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" width="1600" height="900" viewBox="0 0 1600 900">`+"\n"+
			`<rect width="1600" height="900" fill="%s"/>`+"\n"+
			`<rect x="40" y="40" width="1520" height="820" fill="none" stroke="%s" stroke-width="4"/>`+"\n"+
			`<text x="800" y="430" fill="%s" font-family="%s, monospace" font-size="56" text-anchor="middle">TODO-OPERATOR</text>`+"\n"+
			`<text x="800" y="510" fill="%s" font-family="%s, monospace" font-size="32" text-anchor="middle">Placeholder: replace with a real Omarchy screenshot</text>`+"\n"+
			"</svg>\n",
		c["void"], c["dusk"], c["starlight"], tm.Font.Mono, c["ash"], tm.Font.Mono,
	)
}

// PNGInfo summarizes dimensions and tEXt metadata chunks from a PNG byte stream.
type PNGInfo struct {
	Width  int
	Height int
	Text   map[string]string
}

// ParsePNGInfo parses IHDR dimensions and tEXt chunks from raw PNG bytes.
func ParsePNGInfo(data []byte) (*PNGInfo, error) {
	if len(data) < 8 || !bytes.Equal(data[:8], pngMagic) {
		return nil, fmt.Errorf("not a PNG file")
	}
	i := 8
	var info PNGInfo
	info.Text = make(map[string]string)
	sawIHDR := false
	for i+8 <= len(data) {
		n := int(binary.BigEndian.Uint32(data[i : i+4]))
		chunkType := string(data[i+4 : i+8])
		start := i + 8
		end := start + n
		if end+4 > len(data) {
			return nil, fmt.Errorf("truncated PNG chunk %q", chunkType)
		}
		payload := data[start:end]
		if !sawIHDR {
			if chunkType != "IHDR" || len(payload) < 8 {
				return nil, fmt.Errorf("expected IHDR chunk first, got %q", chunkType)
			}
			info.Width = int(binary.BigEndian.Uint32(payload[0:4]))
			info.Height = int(binary.BigEndian.Uint32(payload[4:8]))
			sawIHDR = true
		} else if chunkType == "tEXt" {
			if nul := bytes.IndexByte(payload, 0); nul >= 0 {
				info.Text[string(payload[:nul])] = string(payload[nul+1:])
			}
		}
		i = end + 4
	}
	if !sawIHDR {
		return nil, fmt.Errorf("missing IHDR chunk")
	}
	return &info, nil
}

// StampPNG inserts a tEXt chunk immediately after IHDR in raw PNG bytes.
func StampPNG(pngData []byte, key, value string) ([]byte, error) {
	if len(pngData) < 33 || !bytes.Equal(pngData[:8], pngMagic) {
		return nil, fmt.Errorf("invalid PNG data")
	}
	body := append([]byte(key), 0)
	body = append(body, []byte(value)...)
	typeAndBody := append([]byte("tEXt"), body...)
	crc := crc32.ChecksumIEEE(typeAndBody)

	var chunk bytes.Buffer
	_ = binary.Write(&chunk, binary.BigEndian, uint32(len(body)))
	chunk.Write(typeAndBody)
	_ = binary.Write(&chunk, binary.BigEndian, crc)

	ihdrEnd := 8 + 12 + 13
	out := make([]byte, 0, len(pngData)+chunk.Len())
	out = append(out, pngData[:ihdrEnd]...)
	out = append(out, chunk.Bytes()...)
	out = append(out, pngData[ihdrEnd:]...)
	return out, nil
}

// CheckWallpaperPNG verifies a wallpaper PNG matches 16:9 >= 3840x2160 and its SVG source hash.
// Returns an empty string when up-to-date, or a short stale reason otherwise.
func CheckWallpaperPNG(tm *TokenMap, name string, v Variant, logoSVG, pngData []byte) string {
	if len(pngData) == 0 {
		return "missing"
	}
	info, err := ParsePNGInfo(pngData)
	if err != nil {
		return "invalid PNG"
	}
	if info.Width*9 != info.Height*16 || info.Width < WallWidth {
		return fmt.Sprintf("%dx%d is not 16:9 at %dx%d or more", info.Width, info.Height, WallWidth, WallHeight)
	}
	svg, err := WallpaperSVG(tm, name, v, logoSVG)
	if err != nil {
		return "svg error: " + err.Error()
	}
	sum := sha256.Sum256([]byte(svg))
	want := hex.EncodeToString(sum[:])
	if info.Text[StampKey] != want {
		return "rendered from an older source"
	}
	return ""
}

// CheckPreviewPNG verifies preview.png exists and is a valid PNG.
func CheckPreviewPNG(pngData []byte) string {
	if len(pngData) == 0 {
		return "missing"
	}
	if _, err := ParsePNGInfo(pngData); err != nil {
		return "invalid PNG"
	}
	return ""
}

func extractLogoBody(svg string) (string, error) {
	svgIdx := strings.Index(svg, "<svg")
	if svgIdx < 0 {
		return "", fmt.Errorf("missing <svg> start tag")
	}
	openEnd := strings.Index(svg[svgIdx:], ">")
	if openEnd < 0 {
		return "", fmt.Errorf("malformed <svg> start tag")
	}
	closeIdx := strings.LastIndex(svg, "</svg>")
	if closeIdx < 0 {
		return "", fmt.Errorf("missing </svg> closing tag")
	}
	inner := svg[svgIdx+openEnd+1 : closeIdx]
	inner = titleTagRe.ReplaceAllString(inner, "")
	return strings.TrimSpace(inner), nil
}
