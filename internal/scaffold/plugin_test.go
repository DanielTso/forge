package scaffold

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
}

// TestPluginFilesAgree keeps the Claude Code plugin's three files consistent with each other and with
// the forge release the CI pin installs.
func TestPluginFilesAgree(t *testing.T) {
	root := filepath.Join("..", "..")
	var market struct {
		Plugins []struct{ Name, Source, Description string } `json:"plugins"`
	}
	readJSON(t, filepath.Join(root, ".claude-plugin", "marketplace.json"), &market)
	if len(market.Plugins) != 1 || market.Plugins[0].Name != "forge" {
		t.Fatalf("marketplace plugins = %+v, want one named forge", market.Plugins)
	}
	pluginDir := filepath.Join(root, filepath.FromSlash(market.Plugins[0].Source))
	if fi, err := os.Stat(pluginDir); err != nil || !fi.IsDir() {
		t.Fatalf("marketplace source %q is not a directory: %v", market.Plugins[0].Source, err)
	}

	var manifest struct{ Name, Version, Description string }
	readJSON(t, filepath.Join(pluginDir, ".claude-plugin", "plugin.json"), &manifest)
	if manifest.Name != market.Plugins[0].Name {
		t.Errorf("plugin.json name %q != marketplace name %q", manifest.Name, market.Plugins[0].Name)
	}
	// The hook runs on Edit, Write and MultiEdit, not on every edit a person makes.
	for _, d := range []string{manifest.Description, market.Plugins[0].Description} {
		if !strings.HasPrefix(d, "forge check after each file edit Claude makes") {
			t.Errorf("description %q does not say when the hook runs", d)
		}
	}
	if manifest.Version != ForgeActionVersion {
		t.Errorf("plugin.json version %q != ForgeActionVersion %q", manifest.Version, ForgeActionVersion)
	}

	var hooks struct {
		Hooks map[string][]struct {
			Matcher string                                  `json:"matcher"`
			Hooks   []struct{ Type, Shell, Command string } `json:"hooks"`
		} `json:"hooks"`
	}
	readJSON(t, filepath.Join(pluginDir, "hooks", "hooks.json"), &hooks)
	// An older forge on PATH answers `check --hook` with "unknown command" and
	// exit 1, which Claude Code would show as a hook error on every edit, so
	// the command passes on only RunHook's exit 2 and otherwise exits 0.
	const wantCommand = "command -v forge >/dev/null 2>&1 || exit 0; forge check --hook; [ $? -eq 2 ] && exit 2; exit 0"
	groups := hooks.Hooks["PostToolUse"]
	if len(hooks.Hooks) != 1 || len(groups) != 1 || len(groups[0].Hooks) != 1 {
		t.Fatalf("hooks.json = %+v, want one PostToolUse group with one hook", hooks.Hooks)
	}
	if groups[0].Matcher != "Edit|Write|MultiEdit" {
		t.Errorf("matcher = %q, want %q", groups[0].Matcher, "Edit|Write|MultiEdit")
	}
	if h := groups[0].Hooks[0]; h.Type != "command" || h.Shell != "bash" || h.Command != wantCommand {
		t.Errorf("hook = %+v, want a bash command %q", h, wantCommand)
	}
}

// The check component's workflow pins DanielTso/forge@v<ForgeActionVersion>, so that version must be a
// release: the newest version heading in CHANGELOG.md. Bump both together when preparing a release.
func TestForgeActionVersionIsTheNewestRelease(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("read CHANGELOG.md: %v", err)
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		rest, ok := strings.CutPrefix(line, "## [")
		if !ok || strings.HasPrefix(rest, "Unreleased]") {
			continue
		}
		newest, _, _ := strings.Cut(rest, "]")
		if newest != ForgeActionVersion {
			t.Errorf("CHANGELOG.md's newest release is %s, but ForgeActionVersion is %s", newest, ForgeActionVersion)
		}
		return
	}
	t.Fatal("no release heading found in CHANGELOG.md")
}
