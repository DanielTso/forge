package scaffold

import (
	"slices"
	"strings"
	"testing"
)

func TestRubyTemplate(t *testing.T) {
	o := newOpts(t, "ruby")
	files, err := Render(o)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	m := paths(files)
	get := func(p string) string {
		t.Helper()
		f, ok := m[p]
		if !ok {
			t.Fatalf("missing rendered file %s", p)
		}
		return string(f.Content)
	}

	t.Run("file list", func(t *testing.T) {
		for _, p := range []string{
			"my_proj.gemspec", "Gemfile", "Rakefile", ".rubocop.yml", "Makefile",
			"lib/my_proj.rb", "lib/my_proj/version.rb", "exe/my-proj",
			"test/test_helper.rb", "test/my_proj_test.rb",
			".github/workflows/ci.yml", "docs/architecture.md", "README.md", ".gitignore",
		} {
			get(p)
		}
		if _, ok := m["Gemfile.lock"]; ok {
			t.Error("a Gemfile.lock must not be shipped")
		}
	})

	t.Run("exe is executable", func(t *testing.T) {
		f := m["exe/my-proj"]
		if !strings.HasPrefix(string(f.Content), "#!/usr/bin/env ruby\n") || f.Mode&0o111 == 0 {
			t.Errorf("exe/my-proj: mode %v, content %q", f.Mode, f.Content)
		}
	})

	t.Run("every ruby file is frozen-string", func(t *testing.T) {
		for p, f := range m {
			isRuby := strings.HasSuffix(p, ".rb") || strings.HasSuffix(p, ".gemspec") ||
				p == "Gemfile" || p == "Rakefile" || p == "exe/my-proj"
			if isRuby && !strings.Contains(string(f.Content), "# frozen_string_literal: true") {
				t.Errorf("%s lacks the frozen_string_literal comment", p)
			}
		}
	})

	t.Run("gemspec", func(t *testing.T) {
		g := get("my_proj.gemspec")
		for _, want := range []string{
			`spec.name = "my_proj"`, `required_ruby_version = ">= 3.2"`, `rubygems_mfa_required"] = "true"`,
			`spec.bindir = "exe"`, `spec.executables = ["my-proj"]`, "Dir[",
		} {
			if !strings.Contains(g, want) {
				t.Errorf("gemspec lacks %q:\n%s", want, g)
			}
		}
		if strings.Contains(g, "ls-files") {
			t.Error("gemspec must not shell out to version control (projects may have none, Docker has no .git)")
		}
	})

	t.Run("lint and test wired into Makefile and CI", func(t *testing.T) {
		for _, p := range []string{"Makefile", ".github/workflows/ci.yml"} {
			s := get(p)
			for _, want := range []string{"bundle exec rubocop", "bundle exec rake test"} {
				if !strings.Contains(s, want) {
					t.Errorf("%s lacks %q", p, want)
				}
			}
		}
	})

	t.Run("CI uses the Ruby version", func(t *testing.T) {
		ci := get(".github/workflows/ci.yml")
		for _, want := range []string{`ruby-version: "` + DefaultRubyVersion + `"`, "bundler-cache: true", "actions/checkout@v7"} {
			if !strings.Contains(ci, want) {
				t.Errorf("ci.yml lacks %q", want)
			}
		}
	})

	t.Run("no unrendered delimiters", func(t *testing.T) {
		for p, f := range m {
			if strings.Contains(string(f.Content), "<%") || strings.Contains(string(f.Content), "%>") {
				t.Errorf("%s has an unrendered template delimiter", p)
			}
		}
	})
}

func TestRubyShadowNames(t *testing.T) {
	cases := []struct{ name, snake, pascal string }{
		{"greeter", "greeter", "Greeter"},
		{"version", "version", "Version"},
		{"test", "test", "Test"},
		{"my.tool", "my_tool", "MyTool"},
		{"string-utils", "string_utils", "StringUtils"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := Options{Name: tc.name, Module: "example.com/me/" + tc.name, Type: "ruby", Author: "Jane Doe", Year: 2026}
			if err := o.Normalize(); err != nil {
				t.Fatal(err)
			}
			if err := o.CheckNewProject(); err != nil {
				t.Fatalf("CheckNewProject: %v", err)
			}
			files, err := Render(o)
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			m := paths(files)
			for _, p := range []string{
				tc.snake + ".gemspec", "lib/" + tc.snake + ".rb", "lib/" + tc.snake + "/version.rb",
				"exe/" + tc.name, "test/" + tc.snake + "_test.rb",
			} {
				if _, ok := m[p]; !ok {
					t.Errorf("missing %s", p)
				}
			}
			if lib := string(m["lib/"+tc.snake+".rb"].Content); !strings.Contains(lib, "module "+tc.pascal+"\n") {
				t.Errorf("lib/%s.rb lacks module %s:\n%s", tc.snake, tc.pascal, lib)
			}
			if !strings.Contains(string(m["exe/"+tc.name].Content), tc.pascal+".greet(ARGV.first)") {
				t.Errorf("exe/%s does not call %s.greet", tc.name, tc.pascal)
			}
		})
	}
}

func TestRubyRoundTripDetect(t *testing.T) {
	o := newOpts(t, "ruby")
	files, err := Render(o)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := Write(dir, files, false); err != nil {
		t.Fatal(err)
	}
	det, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	if det.Type != "ruby" || det.Name != "my-proj" {
		t.Errorf("Detect = %+v, want ruby named my-proj", det)
	}
}

// An older Ruby version flows into the CI workflow and the Dockerfile.
func TestRubyVersionFlowsIntoCIAndDockerfile(t *testing.T) {
	o := Options{Name: "old-app", Module: "example.com/me/old-app", Type: "ruby", RubyVersion: "3.3", Year: 2026}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	files, err := Render(o)
	if err != nil {
		t.Fatal(err)
	}
	if ci := string(paths(files)[".github/workflows/ci.yml"].Content); !strings.Contains(ci, `ruby-version: "3.3"`) {
		t.Errorf("ci.yml does not use Ruby 3.3:\n%s", ci)
	}

	c, err := LookupComponent("dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	dfiles, err := RenderComponent(o, c)
	if err != nil {
		t.Fatal(err)
	}
	got := paths(dfiles)
	df := string(got["Dockerfile"].Content)
	for _, want := range []string{"FROM ruby:3.3-slim", "lib/old_app/version.rb", `"exe/old-app"`, "BUNDLE_WITHOUT=development:test"} {
		if !strings.Contains(df, want) {
			t.Errorf("Dockerfile lacks %q:\n%s", want, df)
		}
	}
	if !strings.Contains(df, "USER ") {
		t.Errorf("Dockerfile does not drop root:\n%s", df)
	}
	ign, ok := got[".dockerignore"]
	if !ok {
		t.Fatal("missing .dockerignore")
	}
	var ignore []string
	for _, l := range strings.Split(string(ign.Content), "\n") {
		ignore = append(ignore, strings.TrimSpace(l))
	}
	for _, needed := range []string{"lib", "lib/", "exe", "exe/", "Gemfile", "*.gemspec"} {
		if slices.Contains(ignore, needed) {
			t.Errorf(".dockerignore excludes %q, which the build needs", needed)
		}
	}
}
