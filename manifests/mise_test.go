package manifests_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/manifests"
)

type toolSpec struct {
	MisePkg string   `json:"mise_pkg"`
	Targets []string `json:"targets"`
}

func catalog(t *testing.T) []toolSpec {
	t.Helper()
	b, err := manifests.FS.ReadFile("tools.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct{ Tools []toolSpec }
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c.Tools
}

// name and request the way mise.toml writes them: "node@lts" -> node = "lts".
func request(pkg string) (string, string) {
	if i := strings.LastIndex(pkg, "@"); i > 0 {
		return pkg[:i], pkg[i+1:]
	}
	return pkg, "latest"
}

// mise.toml is what scripts/mise-lock.sh locks, and tools.json is what the engine installs:
// they must name the same tools with the same requests, in the same order.
func TestMiseTomlMatchesTheToolCatalog(t *testing.T) {
	b, err := manifests.FS.ReadFile("mise.toml")
	if err != nil {
		t.Fatal(err)
	}
	var got, want []string
	inTools := false
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "["):
			inTools = line == "[tools]"
		case inTools:
			k, v, _ := strings.Cut(line, "=")
			got = append(got, strings.Trim(strings.TrimSpace(k), `"`)+"="+strings.Trim(strings.TrimSpace(v), `"`))
		}
	}
	for _, tool := range catalog(t) {
		n, r := request(tool.MisePkg)
		want = append(want, n+"="+r)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("mise.toml [tools]:\n  %v\ntools.json mise_pkg:\n  %v", got, want)
	}
}

// The platforms `scripts/mise-lock.sh` locks, by the targets a tool declares.
var platformsByTarget = map[string][]string{
	"linux-native": {"linux-x64", "linux-arm64"},
	"wsl":          {"linux-x64", "linux-arm64"},
	"omarchy":      {"linux-x64", "linux-arm64"},
	"macos":        {"macos-x64", "macos-arm64"},
	"windows":      {"windows-x64"},
}

// ADR 0060: once mise.lock is generated it must lock every tool, and a tool locked by URL
// must have a URL for every platform it targets; otherwise `mise install --locked` fails there.
// A lock with no tools is the placeholder before the first `scripts/mise-lock.sh`.
func TestMiseLockIsComplete(t *testing.T) {
	b, err := manifests.FS.ReadFile("mise.lock")
	if err != nil {
		t.Fatal(err)
	}
	lock, err := providers.ParseMiseLock(b)
	if err != nil {
		t.Fatal(err)
	}
	if lock.Version() == "" {
		t.Fatal("mise.lock has no lockfile_version")
	}
	if len(lock.Tools()) == 0 {
		t.Skip("mise.lock is not generated yet: run scripts/mise-lock.sh")
	}
	tools := catalog(t)
	names := map[string]bool{}
	for _, tool := range tools {
		name, _ := request(tool.MisePkg)
		names[name] = true
		if !lock.Has(name) {
			t.Errorf("%s is not in mise.lock: run scripts/mise-lock.sh", name)
			continue
		}
		have := lock.Platforms(name)
		if len(have) == 0 {
			continue // a backend that locks only the version (rust)
		}
		targets := tool.Targets
		if len(targets) == 0 {
			targets = []string{"linux-native", "macos", "windows"}
		}
		for _, target := range targets {
			for _, p := range platformsByTarget[target] {
				if !slices.Contains(have, p) {
					t.Errorf("mise.lock has no %s URL for %s", p, name)
				}
			}
		}
	}
	for _, name := range lock.Tools() {
		if !names[name] {
			t.Errorf("mise.lock has %s, which mise.toml no longer asks for", name)
		}
	}
}
