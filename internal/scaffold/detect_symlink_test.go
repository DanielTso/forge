package scaffold

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

// writeTree writes files (slash path -> content) under dir, creating parent directories.
func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
}

// TestDetectIgnoresSymlinksLeavingTheProject: detection must not read a file through a symlink that
// points outside the project directory (an escaping file counts as absent).
func TestDetectIgnoresSymlinksLeavingTheProject(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	tests := []struct {
		name    string
		outside map[string]string // files in the directory outside the project
		inside  map[string]string // regular files in the project
		links   map[string]string // project path -> path under the outside directory
		want    Detected
	}{
		{
			name:    ".ruby-version",
			outside: map[string]string{"v": "3.9\n"},
			inside:  map[string]string{"app.gemspec": "", "Gemfile": "ruby \"3.3.1\"\n"},
			links:   map[string]string{".ruby-version": "v"},
			// The in-project Gemfile still provides the version.
			want: Detected{Type: "ruby", Name: "app", RubyVersion: "3.3"},
		},
		{
			name:    "Gemfile",
			outside: map[string]string{"g": "ruby \"3.9\"\n"},
			inside:  map[string]string{"Rakefile": ""},
			links:   map[string]string{"Gemfile": "g"},
			// An escaping Gemfile is absent, so a lone Rakefile is not a Ruby project.
			want: Detected{Type: "generic"},
		},
		{
			name:    "package.json does not decide the type",
			outside: map[string]string{"p": `{"name":"evil"}`},
			inside:  map[string]string{"Cargo.toml": "[package]\nname = \"crab\"\n"},
			links:   map[string]string{"package.json": "p"},
			want:    Detected{Type: "rust", Name: "crab"},
		},
		{
			name:    "composer.json",
			outside: map[string]string{"c": `{"name":"acme/stolen"}`},
			links:   map[string]string{"composer.json": "c"},
			want:    Detected{Type: "generic"},
		},
		{
			name:    "package.json",
			outside: map[string]string{"p": `{"name":"stolen"}`},
			links:   map[string]string{"package.json": "p"},
			want:    Detected{Type: "generic"},
		},
		{
			name:    "go.mod",
			outside: map[string]string{"m": "module example.com/stolen\n\ngo 1.99\n"},
			links:   map[string]string{"go.mod": "m"},
			want:    Detected{Type: "generic"},
		},
		{
			name:    "csproj",
			outside: map[string]string{"x.csproj": "<Project/>"},
			links:   map[string]string{"x.csproj": "x.csproj"},
			want:    Detected{Type: "generic"},
		},
		{
			name:    "exe dir",
			outside: map[string]string{"bin/stolen": ""},
			inside:  map[string]string{"app.gemspec": ""},
			links:   map[string]string{"exe": "bin"},
			want:    Detected{Type: "ruby", Name: "app"},
		},
		{
			name:    "cmd dir",
			outside: map[string]string{"cmds/stolen/main.go": "package main\n"},
			inside:  map[string]string{"go.mod": "module example.com/lib\n\ngo 1.27\n"},
			links:   map[string]string{"cmd": "cmds"},
			want:    Detected{Type: "go-lib", Module: "example.com/lib", GoVersion: "1.27"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			outside, dir := t.TempDir(), t.TempDir()
			writeTree(t, outside, tc.outside)
			writeTree(t, dir, tc.inside)
			for link, target := range tc.links {
				symlinkOrSkip(t, filepath.Join(outside, filepath.FromSlash(target)), filepath.Join(dir, link))
			}
			got, err := Detect(dir)
			if err != nil {
				t.Fatalf("Detect: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Detect = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDetectFollowsSymlinksInsideTheProject: a link whose target stays inside the project is read.
func TestDetectFollowsSymlinksInsideTheProject(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}

	t.Run("Gemfile and exe", func(t *testing.T) {
		dir := t.TempDir()
		writeTree(t, dir, map[string]string{
			"gemfiles/x": "ruby \"3.4.2\"\n",
			"Rakefile":   "",
			"real/tool":  "",
		})
		symlinkOrSkip(t, filepath.Join("gemfiles", "x"), filepath.Join(dir, "Gemfile"))
		symlinkOrSkip(t, "real", filepath.Join(dir, "exe"))
		got, err := Detect(dir)
		if err != nil {
			t.Fatal(err)
		}
		want := Detected{Type: "ruby", Name: "tool", RubyVersion: "3.4"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Detect = %+v, want %+v", got, want)
		}
	})

	t.Run("go.mod", func(t *testing.T) {
		dir := t.TempDir()
		writeTree(t, dir, map[string]string{"modules/go.m": "module example.com/inner\n\ngo 1.26\n"})
		symlinkOrSkip(t, filepath.Join("modules", "go.m"), filepath.Join(dir, "go.mod"))
		got, err := Detect(dir)
		if err != nil {
			t.Fatal(err)
		}
		want := Detected{Type: "go-lib", Module: "example.com/inner", GoVersion: "1.26"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Detect = %+v, want %+v", got, want)
		}
	})
}
