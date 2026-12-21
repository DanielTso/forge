// Package writesafety exhaustively checks scaffold.Write, the single write path of forge new/init/add and
// the MCP new_project/add_components tools, against every pre-existing filesystem state in a bounded
// universe. It lives under .claude/ so `go test ./...` and golangci-lint skip it; run it with
// .claude/skills/write-safety/scripts/check.sh.
package writesafety

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/DanielTso/forge/internal/scaffold"
)

// kind is what sits at a path before forge runs.
type kind int

const (
	absent kind = iota
	regular
	directory
	symFile     // symlink to a regular file outside the project
	symDir      // symlink to an empty directory outside the project
	symDirWithB // symlink to an outside directory that already holds a file named b
	dangling    // symlink to a missing target
	junDir      // Windows junction to an empty directory outside the project
	junDirWithB // Windows junction to an outside directory that already holds a file named b
)

var kindNames = map[kind]string{
	absent: "absent", regular: "regular file", directory: "directory", symFile: "symlink to outside file",
	symDir: "symlink to outside dir", symDirWithB: "symlink to outside dir holding b", dangling: "dangling symlink",
	junDir: "junction to outside dir", junDirWithB: "junction to outside dir holding b",
}

func (k kind) symlink() bool  { return k >= symFile && k <= dangling }
func (k kind) junction() bool { return k >= junDir }

// state is one pre-existing filesystem layout over the universe CLAUDE.md, a, d, d/b.
type state struct{ claude, a, d, db kind }

func (s state) String() string {
	out := fmt.Sprintf("CLAUDE.md=%s, a=%s, d=%s", kindNames[s.claude], kindNames[s.a], kindNames[s.d])
	if s.d == directory {
		out += ", d/b=" + kindNames[s.db]
	}
	return out
}

func (s state) needsSymlinks() bool {
	return s.claude.symlink() || s.a.symlink() || s.d.symlink() || (s.d == directory && s.db.symlink())
}

func (s state) needsJunctions() bool {
	return s.claude.junction() || s.a.junction() || s.d.junction() || (s.d == directory && s.db.junction())
}

// The universe: every kind at CLAUDE.md and a; d is any kind, and when d is a directory, d/b is any kind.
// symDirWithB and junDirWithB only matter at d (only d has a child in the file list).
func states() []state {
	top := []kind{absent, regular, directory, symFile, symDir, dangling, junDir}
	var out []state
	for _, c := range top {
		for _, a := range top {
			for _, d := range []kind{absent, regular, symDir, symDirWithB, dangling, junDir, junDirWithB} {
				out = append(out, state{c, a, d, absent})
			}
			for _, db := range top {
				out = append(out, state{c, a, directory, db})
			}
		}
	}
	return out
}

// files mirrors what Render/RenderComponent hand to Write: a KeepExisting CLAUDE.md, a top-level file and
// a nested one. Write sees Render's sorted order from new/init, and component order (unsorted) from add.
func files(order string) []scaffold.File {
	list := []scaffold.File{
		{Path: "CLAUDE.md", Content: []byte("forge CLAUDE.md\n"), Mode: 0o644, KeepExisting: true},
		{Path: "a", Content: []byte("forge a\n"), Mode: 0o644},
		{Path: "d/b", Content: []byte("#!/bin/sh\nforge b\n"), Mode: 0o755},
	}
	if order == "reversed" {
		slices.Reverse(list)
	}
	return list
}

// entry is one node of a snapshot, read without following symlinks.
type entry struct {
	typ, hash, link string
	perm            fs.FileMode
}

// snapshot records every node under root (project and outside dir), keyed by slash path. A symlink or
// junction (ModeIrregular) is recorded as a link with its target and never read or descended into.
func snapshot(t *testing.T, root string) map[string]entry {
	t.Helper()
	snap := map[string]entry{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if rel == "." {
			return nil
		}
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		e := entry{perm: info.Mode().Perm()}
		switch {
		case info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0:
			e.typ = "link"
			e.link, _ = os.Readlink(p)
			if d.IsDir() {
				snap[filepath.ToSlash(rel)] = e
				return fs.SkipDir
			}
		case info.IsDir():
			e.typ = "dir"
		default:
			e.typ = "file"
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(b)
			e.hash = hex.EncodeToString(sum[:8])
		}
		snap[filepath.ToSlash(rel)] = e
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return snap
}

func mustDo(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// junction creates a Windows directory junction at link pointing to target.
func junction(t *testing.T, target, link string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J %s %s: %v: %s", link, target, err, out)
	}
}

// build creates root/outside (link targets) and root/proj laid out as s.
func build(t *testing.T, root string, s state) (proj string) {
	t.Helper()
	out := filepath.Join(root, "outside")
	proj = filepath.Join(root, "proj")
	mustDo(t, os.MkdirAll(filepath.Join(out, "dir"), 0o755))
	mustDo(t, os.MkdirAll(filepath.Join(out, "dirb"), 0o755))
	mustDo(t, os.WriteFile(filepath.Join(out, "file"), []byte("outside file\n"), 0o644))
	mustDo(t, os.WriteFile(filepath.Join(out, "dirb", "b"), []byte("outside b\n"), 0o644))
	mustDo(t, os.MkdirAll(proj, 0o755))
	place := func(rel string, k kind) {
		p := filepath.Join(proj, filepath.FromSlash(rel))
		switch k {
		case absent:
		case regular:
			mustDo(t, os.WriteFile(p, []byte("user "+rel+"\n"), 0o600))
		case directory:
			mustDo(t, os.Mkdir(p, 0o755))
		case symFile:
			mustDo(t, os.Symlink(filepath.Join(out, "file"), p))
		case symDir:
			mustDo(t, os.Symlink(filepath.Join(out, "dir"), p))
		case symDirWithB:
			mustDo(t, os.Symlink(filepath.Join(out, "dirb"), p))
		case dangling:
			mustDo(t, os.Symlink(filepath.Join(out, "missing"), p))
		case junDir:
			junction(t, filepath.Join(out, "dir"), p)
		case junDirWithB:
			junction(t, filepath.Join(out, "dirb"), p)
		}
	}
	place("CLAUDE.md", s.claude)
	place("a", s.a)
	place("d", s.d)
	if s.d == directory {
		place("d/b", s.db)
	}
	return proj
}

// violation is one property broken in one run, told in the code's terms.
type violation struct{ property, run, detail string }

// check runs Write once and returns every property it breaks.
func check(t *testing.T, s state, force bool, order string) []violation {
	root := t.TempDir()
	proj := build(t, root, s)
	pre := snapshot(t, root)
	err := scaffold.Write(proj, files(order), force)
	post := snapshot(t, root)

	run := fmt.Sprintf("pre-existing %s; Write(force=%v, %s order) returned %v", s, force, order, err)
	var vs []violation
	add := func(prop, format string, args ...any) {
		vs = append(vs, violation{prop, run, fmt.Sprintf(format, args...)})
	}
	changed := diff(pre, post)

	// P1 all-or-nothing: a failed Write leaves the disk exactly as it found it, with or without --force.
	if err != nil && len(changed) > 0 {
		add("P1 all-or-nothing", "failed but changed: %s", strings.Join(changed, ", "))
	}
	// P2 no clobber: without --force, nothing that existed before is altered or removed.
	if !force {
		for p, e := range pre {
			if q, ok := post[p]; !ok || q != e {
				add("P2 no clobber", "pre-existing proj/outside node %s was altered (%+v -> %+v)", p, e, q)
			}
		}
	}
	// P3 containment: nothing outside the project directory changes, with or without --force.
	for _, p := range changed {
		if strings.HasPrefix(p, "outside/") {
			add("P3 containment", "wrote outside the project: %s", p)
		}
	}
	// P4 keep CLAUDE.md: an existing CLAUDE.md (of any kind) is left as it is, also with --force.
	if e, ok := pre["proj/CLAUDE.md"]; ok && post["proj/CLAUDE.md"] != e {
		add("P4 keep CLAUDE.md", "existing CLAUDE.md changed (%+v -> %+v)", e, post["proj/CLAUDE.md"])
	}
	// P5 force scope: --force may replace only regular files at paths forge writes; every other
	// pre-existing node (directories, symlinks, anything at other paths) is unchanged.
	if force {
		for p, e := range pre {
			replaceable := e.typ == "file" && (p == "proj/a" || p == "proj/d/b")
			if q, ok := post[p]; !replaceable && (!ok || q != e) {
				add("P5 force scope", "--force altered non-replaceable node %s (%+v -> %+v)", p, e, q)
			}
		}
	}
	// P6 no litter: no .forge-* temp file survives, whether Write succeeded or not.
	for p := range post {
		if strings.HasPrefix(filepath.Base(p), ".forge-") {
			add("P6 no litter", "temp file left behind: %s", p)
		}
	}
	// P7 complete on success: a nil error means every file forge meant to write is there, exactly.
	if err == nil {
		for _, f := range files(order) {
			got := post["proj/"+f.Path]
			if f.KeepExisting {
				if _, existed := pre["proj/"+f.Path]; existed {
					continue
				}
			}
			sum := sha256.Sum256(f.Content)
			if got.typ != "file" || got.hash != hex.EncodeToString(sum[:8]) {
				add("P7 complete on success", "returned nil but %s is %+v, not forge's content", f.Path, got)
			} else if runtime.GOOS != "windows" && got.perm != f.Mode {
				add("P7 complete on success", "returned nil but %s has mode %v, want %v", f.Path, got.perm, f.Mode)
			}
		}
	}
	return vs
}

// diff lists the paths added, removed or altered between two snapshots, sorted.
func diff(pre, post map[string]entry) []string {
	var out []string
	for p, e := range pre {
		if q, ok := post[p]; !ok {
			out = append(out, p+" (removed)")
		} else if q != e {
			out = append(out, p+" (altered)")
		}
	}
	for p := range post {
		if _, ok := pre[p]; !ok {
			out = append(out, p+" (added)")
		}
	}
	sort.Strings(out)
	return out
}

func symlinksWork(t *testing.T) bool {
	d := t.TempDir()
	return os.Symlink(filepath.Join(d, "x"), filepath.Join(d, "l")) == nil
}

func TestWriteSafety(t *testing.T) {
	canLink := symlinksWork(t)
	if !canLink && os.Getenv("WRITE_SAFETY_REQUIRE_SYMLINKS") == "1" {
		t.Fatal("symlinks cannot be created here, and WRITE_SAFETY_REQUIRE_SYMLINKS=1")
	}
	canJunction := runtime.GOOS == "windows"
	var all []violation
	runs, skipped, noJunction, junctionStates := 0, 0, 0, 0
	for _, s := range states() {
		if s.needsSymlinks() && !canLink {
			skipped++
			continue
		}
		if s.needsJunctions() {
			if !canJunction {
				noJunction++
				continue
			}
			junctionStates++
		}
		for _, force := range []bool{false, true} {
			for _, order := range []string{"sorted", "reversed"} {
				runs++
				all = append(all, check(t, s, force, order)...)
			}
		}
	}
	t.Logf("%s/%s: %d runs over %d states (x force x order), %d with junctions; %d states skipped (no symlink privilege); %d states skipped (junctions need windows)",
		runtime.GOOS, runtime.GOARCH, runs, len(states())-skipped-noJunction, junctionStates, skipped, noJunction)

	byProp := map[string][]violation{}
	for _, v := range all {
		byProp[v.property] = append(byProp[v.property], v)
	}
	props := make([]string, 0, len(byProp))
	for p := range byProp {
		props = append(props, p)
	}
	sort.Strings(props)
	for _, p := range props {
		vs := byProp[p]
		var b strings.Builder
		fmt.Fprintf(&b, "%s: %d violation(s). First counterexamples:", p, len(vs))
		for i, v := range vs {
			if i == 3 {
				break
			}
			fmt.Fprintf(&b, "\n  - %s\n    %s", v.run, v.detail)
		}
		t.Error(b.String())
	}
	if len(all) == 0 {
		t.Logf("all properties hold")
	}
}
