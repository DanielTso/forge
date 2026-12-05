package scaffold

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCppTemplate(t *testing.T) {
	files, err := Render(newOpts(t, "cpp"))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	m := paths(files)
	get := func(p string) string {
		t.Helper()
		f, ok := m[p]
		if !ok {
			t.Fatalf("missing %s", p)
		}
		return string(f.Content)
	}

	t.Run("test does not use assert", func(t *testing.T) {
		src := get("tests/greeter_test.cpp")
		for _, bad := range []string{"assert(", "<cassert>"} {
			if strings.Contains(src, bad) {
				t.Errorf("tests/greeter_test.cpp contains %q (compiled out under NDEBUG)", bad)
			}
		}
	})

	t.Run("presets set configuration", func(t *testing.T) {
		var p struct {
			BuildPresets []map[string]any `json:"buildPresets"`
			TestPresets  []map[string]any `json:"testPresets"`
		}
		if err := json.Unmarshal([]byte(get("CMakePresets.json")), &p); err != nil {
			t.Fatalf("CMakePresets.json is not valid JSON: %v", err)
		}
		if len(p.BuildPresets) == 0 || len(p.TestPresets) == 0 {
			t.Fatal("missing build or test presets")
		}
		if _, ok := p.BuildPresets[0]["configuration"]; !ok {
			t.Error("buildPresets[0] has no configuration")
		}
		if _, ok := p.TestPresets[0]["configuration"]; !ok {
			t.Error("testPresets[0] has no configuration")
		}
	})

	t.Run("format check wired in", func(t *testing.T) {
		for _, p := range []string{"Makefile", ".github/workflows/ci.yml"} {
			if !strings.Contains(get(p), "clang-format --dry-run --Werror") {
				t.Errorf("%s lacks the clang-format check", p)
			}
		}
	})
}
