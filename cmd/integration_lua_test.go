package cmd

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// testLuaProject checks a generated lua project with its real toolchain: luacheck, StyLua, luarocks lint,
// the busted specs, and the rock installed by `luarocks make` (no network: the only dependency is Lua).
func testLuaProject(t *testing.T) {
	requireTools(t, "lua", "luarocks", "busted", "luacheck", "stylua")
	check := func(t *testing.T, dir, name string) {
		t.Helper()
		rockspec := strings.ToLower(name) + "-dev-1.rockspec"
		runIn(t, dir, "luacheck", "src", "spec", "bin")
		runIn(t, dir, "stylua", "--check", "src", "spec", "bin")
		runIn(t, dir, "luarocks", "lint", rockspec)
		if out := runIn(t, dir, "busted", "-o", "TAP"); !strings.Contains(out, "1..4") {
			t.Errorf("%s: busted did not run the 4 generated specs:\n%s", name, out)
		}
		// The rockspec's modules and bin entries must point at real files: install the rock into a
		// project-local tree and run the command LuaRocks wrote for it.
		runIn(t, dir, "luarocks", "make", "--tree", "lua_modules", rockspec)
		if got := runIn(t, dir, filepath.Join(dir, "lua_modules", "bin", name), "Ada"); got != "Hello, Ada!\n" {
			t.Errorf("%s: the installed command printed %q", name, got)
		}
	}

	dir := genType(t, "lua", "sample-app")
	check(t, dir, "sample-app")
	// -s and --no-print-directory keep the output exact, also when the tests themselves run under make.
	if _, err := exec.LookPath("make"); err != nil {
		t.Log("make not installed; skipped make run")
	} else if got := runIn(t, dir, "make", "-s", "--no-print-directory", "run"); got != "Hello, world!\n" {
		t.Errorf("make run printed %q", got)
	}
	makeCheck(t, dir)

	// The specs must really check something: break the greeting and expect busted to fail.
	replaceInFile(t, filepath.Join(dir, "src", "sample_app.lua"), "Hello, ", "Howdy, ")
	mustFail(t, dir, "busted")

	// Mixed case and dots (the rock is lowercased, the command keeps its spelling), a Lua keyword, a
	// busted global and a name equal to a file busted's module path looks for must all still work.
	for _, name := range []string{"My.Cool-App", "end", "assert", "init", "spec"} {
		check(t, genType(t, "lua", name), name)
	}

	// Free text goes into the rockspec as a Lua string literal: quotes, backslashes, a long-bracket
	// closer and a control byte followed by a digit must leave it loadable.
	desc := "Says \"hi\" \\ back ]] --\x012"
	d := genType(t, "lua", "quoted", "--description", desc, "--author", `O"Brien \ Co`)
	check(t, d, "quoted")
	// Load the rockspec into its own table on any Lua: setfenv on 5.1/LuaJIT, load's env argument on 5.2+.
	probe := `local t, f = {}, io.open("quoted-dev-1.rockspec"):read("*a")
if setfenv then f = setfenv(assert(loadstring(f)), t) else f = assert(load(f, "rockspec", "t", t)) end
f() io.write(t.description.summary, "|", t.description.maintainer)`
	out := runIn(t, d, "lua", "-e", probe)
	if want := desc + `|O"Brien \ Co`; out != want {
		t.Errorf("rockspec summary|maintainer = %q, want %q", out, want)
	}
}
