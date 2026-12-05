package scaffold

import (
	"sort"
	"strings"
	"testing"
)

func renderKotlin(t *testing.T, o Options) map[string]File {
	t.Helper()
	if err := o.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	files, err := Render(o)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	for _, f := range files {
		if strings.Contains(string(f.Content), "<%") || strings.Contains(string(f.Content), "%>") {
			t.Errorf("%s has unrendered template delimiters", f.Path)
		}
	}
	return paths(files)
}

func TestKotlinTemplateFiles(t *testing.T) {
	m := renderKotlin(t, Options{Name: "my-proj", Module: "example.com/me/my-proj", Type: "kotlin", Author: "Jane Doe", Year: 2026})

	want := []string{
		".editorconfig", ".github/workflows/ci.yml", ".gitignore", "CHANGELOG.md", "LICENSE", "Makefile", "README.md",
		"build.gradle.kts", "docs/architecture.md", "gradle.properties", "settings.gradle.kts",
		"src/main/kotlin/com/example/myproj/App.kt", "src/test/kotlin/com/example/myproj/AppTest.kt",
	}
	var got []string
	for p := range m {
		if strings.HasPrefix(p, "src/") || p == "build.gradle.kts" || p == "settings.gradle.kts" || p == "gradle.properties" || p == "Makefile" || p == ".github/workflows/ci.yml" {
			got = append(got, p)
		}
	}
	sort.Strings(got)
	for _, p := range want {
		if _, ok := m[p]; !ok {
			t.Errorf("missing rendered file %s (have %v)", p, got)
		}
	}
	if len(got) != 7 {
		t.Errorf("kotlin-specific files = %v, want 7", got)
	}

	get := func(p string) string { return string(m[p].Content) }
	if s := get("settings.gradle.kts"); !strings.Contains(s, `rootProject.name = "my-proj"`) || !strings.Contains(s, "foojay-resolver-convention") {
		t.Errorf("settings.gradle.kts:\n%s", s)
	}
	b := get("build.gradle.kts")
	for _, w := range []string{`kotlin("jvm") version "2.4.21"`, "org.jlleitschuh.gradle.ktlint", "jvmToolchain(25)", `mainClass = "com.example.myproj.AppKt"`, "useJUnitPlatform()", "junit-platform-launcher"} {
		if !strings.Contains(b, w) {
			t.Errorf("build.gradle.kts missing %q:\n%s", w, b)
		}
	}
	if !strings.Contains(get("src/main/kotlin/com/example/myproj/App.kt"), "package com.example.myproj\n") {
		t.Error("App.kt has the wrong package line")
	}
	if strings.Contains(get("src/main/kotlin/com/example/myproj/App.kt"), "@file:Suppress") {
		t.Error("App.kt should not suppress ktlint for a plain package")
	}

	// make check and CI run the same checks: ktlint and the tests, through `gradle check`.
	if !strings.Contains(get(".github/workflows/ci.yml"), "run: gradle check") || !strings.Contains(get("Makefile"), "check") {
		t.Error("CI should run gradle check")
	}
	for _, w := range []string{"ktlintFormat", "ktlintCheck", "installDist", "$(GRADLE)"} {
		if !strings.Contains(get("Makefile"), w) {
			t.Errorf("Makefile missing %q", w)
		}
	}
	ci := get(".github/workflows/ci.yml")
	for _, w := range []string{"actions/checkout@v7", "actions/setup-java@v6", "gradle/actions/setup-gradle@v6", `java-version: "25"`, `gradle-version: "9.9.3"`} {
		if !strings.Contains(ci, w) {
			t.Errorf("ci.yml missing %q", w)
		}
	}
}

func TestKotlinShadowNamesRender(t *testing.T) {
	for _, name := range []string{"kotlin", "app", "test", "main", "greet"} {
		t.Run(name, func(t *testing.T) {
			m := renderKotlin(t, Options{Name: name, Type: "kotlin"})
			if _, ok := m["src/main/kotlin/com/example/"+name+"/App.kt"]; !ok {
				t.Errorf("App.kt not rendered under com/example/%s", name)
			}
		})
	}
}

// A GitHub user whose name starts with a digit gives a package segment with a "_" prefix, which
// ktlint's package-name rule rejects unless the file suppresses it.
func TestKotlinDigitPackageSuppressesKtlint(t *testing.T) {
	m := renderKotlin(t, Options{Name: "digit-app", Module: "github.com/1user/x", Type: "kotlin"})
	for _, p := range []string{"src/main/kotlin/io/github/_1user/digitapp/App.kt", "src/test/kotlin/io/github/_1user/digitapp/AppTest.kt"} {
		f, ok := m[p]
		if !ok {
			t.Fatalf("missing %s", p)
		}
		if !strings.HasPrefix(string(f.Content), "@file:Suppress(\"ktlint:standard:package-name\")\n\npackage io.github._1user.digitapp\n") {
			t.Errorf("%s should start with the ktlint suppression:\n%s", p, f.Content)
		}
	}

	// Ordinary github users get no suppression.
	m = renderKotlin(t, Options{Name: "app", Module: "github.com/me/app", Type: "kotlin"})
	if s := string(m["src/main/kotlin/io/github/me/app/App.kt"].Content); !strings.HasPrefix(s, "package io.github.me.app\n") {
		t.Errorf("unexpected App.kt header:\n%s", s)
	}
}

func TestKotlinRoundTripDetect(t *testing.T) {
	o := Options{Name: "kt-demo", Module: "example.com/me/kt-demo", Type: "kotlin"}
	m := renderKotlin(t, o)
	var files []File
	for _, f := range m {
		files = append(files, f)
	}
	dir := t.TempDir()
	if err := Write(dir, files, false); err != nil {
		t.Fatal(err)
	}
	det, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	if det.Type != "kotlin" || det.Name != "kt-demo" || det.JavaVersion != DefaultJavaVersion {
		t.Errorf("Detect = %+v, want kotlin kt-demo JDK %s", det, DefaultJavaVersion)
	}
}

// An older JDK flows into the build, CI and Dockerfile (forge add dockerfile in a JDK 21 project).
func TestKotlinJavaVersionFlows(t *testing.T) {
	m := renderKotlin(t, Options{Name: "old-app", Type: "kotlin", JavaVersion: "21"})
	if !strings.Contains(string(m["build.gradle.kts"].Content), "jvmToolchain(21)") {
		t.Error("build.gradle.kts should use jvmToolchain(21)")
	}
	if !strings.Contains(string(m[".github/workflows/ci.yml"].Content), `java-version: "21"`) {
		t.Error("ci.yml should use java-version 21")
	}

	o := Options{Name: "old-app", Type: "kotlin", JavaVersion: "21"}
	if err := o.Normalize(); err != nil {
		t.Fatal(err)
	}
	c, err := LookupComponent("dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	files, err := RenderComponent(o, c)
	if err != nil {
		t.Fatal(err)
	}
	var df string
	for _, f := range files {
		if f.Path == "Dockerfile" {
			df = string(f.Content)
		}
	}
	for _, w := range []string{"FROM gradle:9.9.3-jdk21 AS build", "FROM eclipse-temurin:21-jre", `ENTRYPOINT ["/app/bin/old-app"]`, "/src/build/install/old-app", "USER 65534"} {
		if !strings.Contains(df, w) {
			t.Errorf("Dockerfile missing %q:\n%s", w, df)
		}
	}
}
