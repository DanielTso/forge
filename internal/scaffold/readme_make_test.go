package scaffold

import (
	"regexp"
	"strings"
	"testing"
)

var (
	docMakeLineRe = regexp.MustCompile(`(?m)^make ([A-Za-z_-]+)\s+#\s*(.*)$`)
	makeTargetRe  = regexp.MustCompile(`(?m)^([A-Za-z_-]+):`)
)

// TestDocumentedMakeTargetsMatchMakefile: every `make <target>  # ...` line in a generated README.md or
// AGENTS.md names a target the project's Makefile defines, and the Rust README describes the release build
// that `make build` really runs (it once said plain `cargo build`).
func TestDocumentedMakeTargetsMatchMakefile(t *testing.T) {
	agents, err := LookupComponent("agents")
	if err != nil {
		t.Fatal(err)
	}
	for _, pt := range Types() {
		t.Run(pt.ID, func(t *testing.T) {
			o := newOpts(t, pt.ID)
			files, err := Render(o)
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			extra, err := RenderComponent(o, agents)
			if err != nil {
				t.Fatalf("RenderComponent(agents): %v", err)
			}
			m := paths(append(files, extra...))
			mk, ok := m["Makefile"]
			if !ok {
				return // generic: no Makefile, and its docs name no make targets
			}
			targets := map[string]bool{}
			for _, tm := range makeTargetRe.FindAllStringSubmatch(string(mk.Content), -1) {
				targets[tm[1]] = true
			}
			for _, doc := range []string{"README.md", "AGENTS.md"} {
				for _, dm := range docMakeLineRe.FindAllStringSubmatch(string(m[doc].Content), -1) {
					if !targets[dm[1]] {
						t.Errorf("%s documents `make %s`, which the Makefile does not define", doc, dm[1])
					}
					if pt.ID == "rust" && dm[1] == "build" && !strings.Contains(dm[2], "--release") {
						t.Errorf("%s says `make build` runs %q, but it builds with --release", doc, dm[2])
					}
				}
			}
		})
	}
}
