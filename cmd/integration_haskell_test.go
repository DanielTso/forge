package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// cabalPackageRe finds the package and executable name in a generated cabal file.
var cabalPackageRe = regexp.MustCompile(`(?m)^executable (\S+)$`)

// testHaskellProject checks a generated haskell project with its real toolchain: HLint, Ormolu, cabal
// check, a warning-free build (-Werror), the hspec tests and the command. hspec comes from Hackage, so
// the first run needs the network (cabal update); later runs reuse the cabal store.
func testHaskellProject(t *testing.T) {
	requireTools(t, "ghc", "cabal", "hlint", "ormolu")
	check := func(t *testing.T, dir string) string {
		t.Helper()
		cabalFiles, _ := filepath.Glob(filepath.Join(dir, "*.cabal"))
		if len(cabalFiles) != 1 {
			t.Fatalf("want one .cabal file, got %v", cabalFiles)
		}
		b, err := os.ReadFile(cabalFiles[0])
		if err != nil {
			t.Fatal(err)
		}
		m := cabalPackageRe.FindSubmatch(b)
		if m == nil {
			t.Fatalf("no executable in %s", cabalFiles[0])
		}
		exe := string(m[1])
		hsFiles, _ := filepath.Glob(filepath.Join(dir, "*", "*.hs"))
		runIn(t, dir, "hlint", "src", "app", "test")
		runIn(t, dir, "ormolu", append([]string{"--mode", "check"}, hsFiles...)...)
		runIn(t, dir, "cabal", "check")
		// -Werror: the starter must build without a single warning under the cabal file's -Wall set.
		if out := runIn(t, dir, "cabal", "test", "all", "--ghc-options=-Werror", "--test-show-details=direct"); !strings.Contains(out, "4 examples, 0 failures") {
			t.Errorf("%s: hspec did not run the 4 generated tests:\n%s", exe, out)
		}
		if got := runIn(t, dir, "cabal", "run", "-v0", "--ghc-options=-Werror", "exe:"+exe, "--", "Ada"); got != "Hello, Ada!\n" {
			t.Errorf("%s: the command printed %q", exe, got)
		}
		return exe
	}

	dir := genType(t, "haskell", "sample-app")
	check(t, dir)
	if _, err := exec.LookPath("make"); err != nil {
		t.Log("make not installed; skipped make run")
	} else if got := runIn(t, dir, "make", "-s", "--no-print-directory", "run"); got != "Hello, world!\n" {
		t.Errorf("make run printed %q", got)
	}
	makeCheck(t, dir)

	// The tests must really check something: break the greeting and expect them to fail.
	replaceInFile(t, filepath.Join(dir, "src", "SampleApp.hs"), "Hello, ", "Howdy, ")
	mustFail(t, dir, "cabal", "test", "all")

	// Dots and mixed case become a valid Cabal name (My-Cool-App, module MyCoolApp); Haskell keywords
	// and names like test/spec stay usable as package and executable names.
	// Ormolu sorts imports, so the templates order the library's import by name: names on either side
	// of System.Environment and Test.Hspec, and prefixes of them, must all come out formatted.
	for name, want := range map[string]string{
		"My.Cool-App": "My-Cool-App", "where": "where", "test": "test", "spec": "spec", "a": "a",
		"system": "system", "systemd": "systemd", "tester": "tester", "zeta": "zeta",
	} {
		if got := check(t, genType(t, "haskell", name)); got != want {
			t.Errorf("%s: executable %q, want %q", name, got, want)
		}
	}

	// Without a license, cabal check (which requires one) is left out of make check and CI.
	makeCheck(t, genType(t, "haskell", "unlicensed", "--license", "none"))

	// Free text goes into the cabal file, which has no escapes: quotes, backslashes, a comment marker
	// (also at the start, where a line of its own would be a comment), a leading brace and a line break
	// must leave it parseable, with the text as cabal reads it.
	d := genType(t, "haskell", "quoted", "--description", "{-- Says \"hi\" \\ back -- }\nagain", "--author", `O"Brien \ Co`)
	check(t, d)
	probe := filepath.Join(t.TempDir(), "probe.hs")
	if err := os.WriteFile(probe, []byte(cabalProbe), 0o600); err != nil {
		t.Fatal(err)
	}
	out := runIn(t, d, "cabal", "-v0", "run", probe, "--", "quoted.cabal")
	text := `-- Says "hi" \ back -- } again`
	if want := text + "|" + text + "\n.\nSee README.md for usage.|" + `O"Brien \ Co`; out != want {
		t.Errorf("cabal file synopsis|description|author = %q, want %q", out, want)
	}
}

// cabalProbe is a cabal script that prints a cabal file's synopsis, description and author as Cabal
// parses them.
const cabalProbe = `{- cabal:
build-depends: base, bytestring, Cabal-syntax
-}
import qualified Data.ByteString as B
import Distribution.PackageDescription.Parsec (parseGenericPackageDescription, runParseResult)
import Distribution.Types.GenericPackageDescription (packageDescription)
import Distribution.Types.PackageDescription (author, description, synopsis)
import Distribution.Utils.ShortText (fromShortText)
import System.Environment (getArgs)

main :: IO ()
main = do
  [f] <- getArgs
  bs <- B.readFile f
  case snd (runParseResult (parseGenericPackageDescription bs)) of
    Left (_, errs) -> error (show errs)
    Right g ->
      let p = packageDescription g
       in putStr (fromShortText (synopsis p) ++ "|" ++ fromShortText (description p) ++ "|" ++ fromShortText (author p))
`
