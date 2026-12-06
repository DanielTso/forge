package cmd

import (
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestGeneratedDockerfilesBuildAndRun builds the Dockerfile of every project type that has one,
// runs the image, and checks it runs as a non-root user. It needs a working Docker daemon and
// pulls base images, so it is opt-in: set FORGE_DOCKER_TESTS=1 (or run `make test-docker`).
func TestGeneratedDockerfilesBuildAndRun(t *testing.T) {
	if os.Getenv("FORGE_DOCKER_TESTS") != "1" {
		t.Skip("set FORGE_DOCKER_TESTS=1 to run Docker tests")
	}
	if err := exec.Command("docker", "info").Run(); err != nil {
		t.Skipf("docker daemon not reachable: %v", err)
	}

	cases := []struct {
		typ     string
		args    []string // container args
		wantOut string
	}{
		{"go-cli", []string{"-version"}, "dkr-go-cli 1.2.3 (abc1234)"},
		{"python", []string{"Ada"}, "Hello, Ada!"},
		{"node", []string{"Ada"}, "Hello, Ada!"},
		{"rust", []string{"Ada"}, "Hello, Ada!"},
		{"typescript", []string{"Ada"}, "Hello, Ada!"},
		{"deno", []string{"Ada"}, "Hello, Ada!"},
		{"java", []string{"Ada"}, "Hello, Ada!"},
		{"bun", []string{"Ada"}, "Hello, Ada!"},
		{"shell", []string{"Ada"}, "Hello, Ada!"},
		{"csharp", []string{"Ada"}, "Hello, Ada!"},
		{"cpp", []string{"Ada"}, "Hello, Ada!"},
		{"ruby", []string{"Ada"}, "Hello, Ada!"},
		{"php", []string{"Ada"}, "Hello, Ada!"},
		{"kotlin", []string{"Ada"}, "Hello, Ada!"},
		{"swift", []string{"Ada"}, "Hello, Ada!"},
		{"lua", []string{"Ada"}, "Hello, Ada!"},
		{"haskell", []string{"Ada"}, "Hello, Ada!"},
		{"ocaml", []string{"Ada"}, "Hello, Ada!"},
		{"nim", []string{"Ada"}, "Hello, Ada!"},
		{"odin", []string{"Ada"}, "Hello, Ada!"},
	}
	for _, tc := range cases {
		t.Run(tc.typ, func(t *testing.T) {
			name := "dkr-" + tc.typ
			parent := t.TempDir()
			if out, err := run(t, "new", name, "-t", tc.typ, "-o", parent, "--no-git", "-y", "-m", "example.com/"+name); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			dir := filepath.Join(parent, name)
			t.Chdir(dir)
			if out, err := run(t, "add", "dockerfile"); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			if tc.typ == "java" {
				pomPath := filepath.Join(dir, "pom.xml")
				pom, err := os.ReadFile(pomPath)
				if err != nil {
					t.Fatal(err)
				}
				updated := strings.Replace(string(pom), "<version>0.1.0</version>", "<version>0.2.0</version>", 1)
				if updated == string(pom) {
					t.Fatalf("pom.xml did not contain <version>0.1.0</version>")
				}
				if err := os.WriteFile(pomPath, []byte(updated), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			image := "forge-test/" + name
			buildDockerImage(t, dir, image)

			out, err := exec.Command("docker", append([]string{"run", "--rm", image}, tc.args...)...).CombinedOutput()
			if err != nil {
				t.Fatalf("docker run: %v\n%s", err, out)
			}
			if !strings.Contains(string(out), tc.wantOut) {
				t.Errorf("output %q does not contain %q", out, tc.wantOut)
			}

			assertNonRootImage(t, image)
		})
	}

	t.Run("go-service", func(t *testing.T) {
		name := "dkr-go-service"
		parent := t.TempDir()
		if out, err := run(t, "new", name, "-t", "go-service", "-o", parent, "--no-git", "-y", "-m", "example.com/"+name); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		dir := filepath.Join(parent, name)

		// go-service includes a Dockerfile by default; no `forge add dockerfile` needed.
		image := "forge-test/" + name
		buildDockerImage(t, dir, image)

		out, err := exec.Command("docker", "run", "-d", "-p", "127.0.0.1::8080", image).CombinedOutput()
		if err != nil {
			t.Fatalf("docker run: %v\n%s", err, out)
		}
		cid := strings.TrimSpace(string(out))
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", cid).Run() })

		portOut, err := exec.Command("docker", "port", cid, "8080/tcp").CombinedOutput()
		if err != nil {
			t.Fatalf("docker port: %v\n%s", err, portOut)
		}
		line := strings.TrimSpace(strings.Split(strings.TrimSpace(string(portOut)), "\n")[0])
		_, port, err := net.SplitHostPort(line)
		if err != nil {
			t.Fatalf("parse docker port output %q: %v", line, err)
		}

		url := "http://127.0.0.1:" + port + "/healthz"
		client := &http.Client{Timeout: 500 * time.Millisecond}
		var lastErr error
		var status int
		var body string
		for range 30 {
			resp, err := client.Get(url)
			if err != nil {
				lastErr = err
				time.Sleep(100 * time.Millisecond)
				continue
			}
			b, readErr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if readErr != nil {
				lastErr = readErr
				time.Sleep(100 * time.Millisecond)
				continue
			}
			status = resp.StatusCode
			body = strings.TrimSpace(string(b))
			lastErr = nil
			break
		}
		if lastErr != nil {
			logs, _ := exec.Command("docker", "logs", cid).CombinedOutput()
			t.Fatalf("GET %s failed: %v\nlogs:\n%s", url, lastErr, logs)
		}
		if status != http.StatusOK {
			t.Errorf("GET %s status = %d, want %d (body=%q)", url, status, http.StatusOK, body)
		}
		if body != `{"status":"ok"}` {
			t.Errorf("GET %s body = %q, want %q", url, body, `{"status":"ok"}`)
		}

		assertNonRootImage(t, image)
	})

	t.Run("node-web", func(t *testing.T) {
		checkWebImage(t, "node-web", 3000, []webCheck{
			{"/healthz", "application/json", `{"status":"ok"}`},
			{"/api/greeting?name=Ada", "application/json", `{"message":"Hello, Ada!"}`},
			{"/", "text/html", `<form id="greet-form">`},
			{"/js/app.js", "text/javascript", "fetch(`/api/greeting"},
		})
	})

	t.Run("nextjs", func(t *testing.T) {
		checkWebImage(t, "nextjs", 3000, []webCheck{
			{"/healthz", "application/json", `{"status":"ok"}`},
			{"/api/greeting?name=Ada", "application/json", `{"message":"Hello, Ada!"}`},
			{"/", "text/html", "<h1>dkr-nextjs</h1>"},
			{"/robots.txt", "text/plain", "User-agent: *"},
		})
	})

	t.Run("fastapi", func(t *testing.T) {
		checkWebImage(t, "fastapi", 8000, []webCheck{
			{"/healthz", "application/json", `{"status":"ok"}`},
			{"/api/greeting?name=Ada", "application/json", `{"message":"Hello, Ada!"}`},
			{"/openapi.json", "application/json", `"/api/greeting"`},
			{"/docs", "text/html", "swagger-ui"},
		})
	})

	t.Run("go-web", func(t *testing.T) {
		checkWebImage(t, "go-web", 8080, []webCheck{
			{"/healthz", "application/json", `{"status":"ok"}`},
			{"/?name=Ada", "text/html", `Hello, Ada!`},
			{"/greeting?name=Ada", "text/html", `<p role="status">Hello, Ada!</p>`},
			{"/static/htmx-2.0.11.min.js", "text/javascript", "var htmx=function()"},
		})
	})

	t.Run("django", func(t *testing.T) {
		checkWebImage(t, "django", 8000, []webCheck{
			{"/healthz", "application/json", `{"status": "ok"}`},
			{"/api/greeting?name=Ada", "application/json", `{"message": "Hello, Ada!"}`},
			{"/?name=Ada", "text/html", "Hello, Ada!"},
			{"/admin/login/", "text/html", "Django administration"}, // needs the migrated database
			{"/static/dkr_django/style.css", "text/css", "color-scheme"},
		}, "DJANGO_SECRET_KEY=docker-test-"+strings.Repeat("k", 40))
	})
}

// webCheck is one request checkWebImage makes against a running web app image.
type webCheck struct{ path, wantType, wantBody string }

// checkWebImage generates a project of a web type (which includes its Dockerfile by default), builds and
// runs the image with the environment variables env, waits for /healthz on containerPort, then makes
// each check and asserts the image runs as a non-root user.
func checkWebImage(t *testing.T, typ string, containerPort int, checks []webCheck, env ...string) {
	t.Helper()
	name := "dkr-" + typ
	parent := t.TempDir()
	if out, err := run(t, "new", name, "-t", typ, "-o", parent, "--no-git", "-y"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	dir := filepath.Join(parent, name)

	image := "forge-test/" + name
	buildDockerImage(t, dir, image)

	cport := strconv.Itoa(containerPort)
	runArgs := []string{"run", "-d", "-p", "127.0.0.1::" + cport}
	for _, e := range env {
		runArgs = append(runArgs, "-e", e)
	}
	out, err := exec.Command("docker", append(runArgs, image)...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker run: %v\n%s", err, out)
	}
	cid := strings.TrimSpace(string(out))
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", cid).Run() })

	portOut, err := exec.Command("docker", "port", cid, cport+"/tcp").CombinedOutput()
	if err != nil {
		t.Fatalf("docker port: %v\n%s", err, portOut)
	}
	line := strings.TrimSpace(strings.Split(strings.TrimSpace(string(portOut)), "\n")[0])
	_, port, err := net.SplitHostPort(line)
	if err != nil {
		t.Fatalf("parse docker port output %q: %v", line, err)
	}
	base := "http://127.0.0.1:" + port
	client := &http.Client{Timeout: 2 * time.Second}

	// Wait for the server, then make the checks.
	var lastErr error
	for range 150 {
		resp, err := client.Get(base + "/healthz")
		if err == nil {
			_ = resp.Body.Close()
			lastErr = nil
			break
		}
		lastErr = err
		time.Sleep(100 * time.Millisecond)
	}
	if lastErr != nil {
		logs, _ := exec.Command("docker", "logs", cid).CombinedOutput()
		t.Fatalf("server did not start: %v\nlogs:\n%s", lastErr, logs)
	}
	for _, c := range checks {
		resp, err := client.Get(base + c.path)
		if err != nil {
			t.Errorf("GET %s: %v", c.path, err)
			continue
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), c.wantType) || !strings.Contains(string(b), c.wantBody) {
			t.Errorf("GET %s = %d %q %q, want 200 %s containing %q", c.path, resp.StatusCode, resp.Header.Get("Content-Type"), b, c.wantType, c.wantBody)
		}
	}

	assertNonRootImage(t, image)
}

func buildDockerImage(t *testing.T, dir, image string) {
	t.Helper()
	build := exec.Command("docker", "build", "-q", "-t", image,
		"--build-arg", "VERSION=1.2.3", "--build-arg", "COMMIT=abc1234", ".")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("docker build: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", "-f", image).Run() })
}

func assertNonRootImage(t *testing.T, image string) {
	t.Helper()
	user, err := exec.Command("docker", "image", "inspect", "-f", "{{.Config.User}}", image).Output()
	if err != nil {
		t.Fatal(err)
	}
	if u := strings.TrimSpace(string(user)); u == "" || u == "root" || u == "0" {
		t.Errorf("image runs as root (User=%q)", u)
	}
}
