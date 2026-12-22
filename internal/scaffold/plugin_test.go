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
		Plugins []struct{ Name, Source string } `json:"plugins"`
	}
	readJSON(t, filepath.Join(root, ".claude-plugin", "marketplace.json"), &market)
	if len(market.Plugins) != 1 || market.Plugins[0].Name != "forge" {
		t.Fatalf("marketplace plugins = %+v, want one named forge", market.Plugins)
	}
	pluginDir := filepath.Join(root, filepath.FromSlash(market.Plugins[0].Source))
	if fi, err := os.Stat(pluginDir); err != nil || !fi.IsDir() {
		t.Fatalf("marketplace source %q is not a directory: %v", market.Plugins[0].Source, err)
	}

	var manifest struct{ Name, Version string }
	readJSON(t, filepath.Join(pluginDir, ".claude-plugin", "plugin.json"), &manifest)
	if manifest.Name != market.Plugins[0].Name {
		t.Errorf("plugin.json name %q != marketplace name %q", manifest.Name, market.Plugins[0].Name)
	}
	if manifest.Version != ForgeActionVersion {
		t.Errorf("plugin.json version %q != ForgeActionVersion %q", manifest.Version, ForgeActionVersion)
	}

	var hooks struct {
		Hooks map[string][]struct {
			Hooks []struct{ Command string } `json:"hooks"`
		} `json:"hooks"`
	}
	readJSON(t, filepath.Join(pluginDir, "hooks", "hooks.json"), &hooks)
	found := false
	for _, group := range hooks.Hooks["PostToolUse"] {
		for _, h := range group.Hooks {
			found = found || strings.Contains(h.Command, "forge check --hook")
		}
	}
	if !found {
		t.Error("hooks.json has no PostToolUse command containing \"forge check --hook\"")
	}
}
