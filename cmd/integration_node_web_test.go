package cmd

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// Node 22 prints TAP ("# pass 14") when not on a terminal; Node 23+ prints spec ("ℹ pass 14").
var nodeTestCountRe = regexp.MustCompile(`(?m)^(?:# |ℹ )pass (\d+)$`)

// testNodeWebProject checks a generated node-web app with the real Node toolchain: ESLint over the
// backend (Node globals) and the frontend (browser globals), and node --test, which starts the real server.
func testNodeWebProject(t *testing.T) {
	for _, tool := range []string{"node", "npm"} {
		if _, err := exec.LookPath(tool); err != nil {
			missingTool(t, tool+" not installed")
		}
	}
	dir := genType(t, "node-web", "sample-app")
	runIn(t, dir, "npm", "install", "--no-audit", "--no-fund")
	runIn(t, dir, "npm", "run", "lint")
	out := runIn(t, dir, "npm", "test")
	if m := nodeTestCountRe.FindStringSubmatch(out); m == nil || m[1] != "14" {
		t.Errorf("npm test did not pass the 14 generated tests:\n%s", out)
	}
	makeCheck(t, dir)

	// The tests must really check something: break the greeting and expect npm test to fail.
	replaceInFile(t, filepath.Join(dir, "src", "lib", "greeting.js"), "Hello, ", "Howdy, ")
	mustFail(t, dir, "npm", "test")

	// Names that clash with the generated code or npm rules must still give a working app.
	for _, name := range []string{"server", "test", "my.app", "x-web", "MyShop"} {
		t.Run(name, func(t *testing.T) {
			d := genType(t, "node-web", name)
			runIn(t, d, "npm", "install", "--no-audit", "--no-fund")
			runIn(t, d, "npm", "run", "lint")
			runIn(t, d, "npm", "test")
		})
	}
}
