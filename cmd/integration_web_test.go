package cmd

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// vitestPassedRe reads Vitest's summary line, e.g. "      Tests  6 passed (6)".
var vitestPassedRe = regexp.MustCompile(`(?m)^\s*Tests\s+(\d+) passed`)

// pytestPassedRe reads pytest's summary, e.g. "6 passed in 0.30s".
var pytestPassedRe = regexp.MustCompile(`(?m)\b(\d+) passed\b`)

// nextEnv runs Next.js without its anonymous telemetry, as the generated CI does, and without colours
// (GitHub Actions makes Vitest colour its summary).
func nextEnv() []string { return append(os.Environ(), "NEXT_TELEMETRY_DISABLED=1", "NO_COLOR=1") }

// ansiRe matches terminal colour codes, removed before reading test summaries.
var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func runInEnv(t *testing.T, dir string, env []string, name string, args ...string) string {
	t.Helper()
	c := exec.Command(name, args...)
	c.Dir = dir
	c.Env = env
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v failed: %v\n%s", name, args, err, out)
	}
	return string(out)
}

// testNextjsProject checks a generated Next.js app with the real toolchain, as its CI does: ESLint with
// the Next.js rules, next typegen + tsc, Vitest (jsdom), and a production build.
func testNextjsProject(t *testing.T) {
	for _, tool := range []string{"node", "npm"} {
		if _, err := exec.LookPath(tool); err != nil {
			missingTool(t, tool+" not installed")
		}
	}
	env := nextEnv()
	dir := genType(t, "nextjs", "sample-app")
	runInEnv(t, dir, env, "npm", "install", "--no-audit", "--no-fund")
	runInEnv(t, dir, env, "npm", "run", "lint")
	runInEnv(t, dir, env, "npm", "run", "typecheck")
	out := runInEnv(t, dir, env, "npm", "test")
	if m := vitestPassedRe.FindStringSubmatch(ansiRe.ReplaceAllString(out, "")); m == nil || m[1] != "6" {
		t.Errorf("npm test did not pass the 6 generated tests:\n%s", out)
	}
	out = runInEnv(t, dir, env, "npm", "run", "build")
	for _, route := range []string{"/api/greeting", "/healthz"} {
		if !regexp.MustCompile(`(?m)\s` + regexp.QuoteMeta(route) + `$`).MatchString(out) {
			t.Errorf("next build did not list route %s:\n%s", route, out)
		}
	}
	makeCheck(t, dir)

	// The tests must really check something: break the greeting and expect npm test to fail.
	replaceInFile(t, filepath.Join(dir, "lib", "greeting.ts"), "Hello, ", "Howdy, ")
	c := exec.Command("npm", "test")
	c.Dir, c.Env = dir, env
	if out, err := c.CombinedOutput(); err == nil {
		t.Fatalf("npm test passed with a broken greeting:\n%s", out)
	}

	// Names that differ from the npm name or look like the app's own folders must still give a working app.
	for _, name := range []string{"app", "my.app", "MyShop"} {
		t.Run(name, func(t *testing.T) {
			d := genType(t, "nextjs", name)
			runInEnv(t, d, env, "npm", "install", "--no-audit", "--no-fund")
			runInEnv(t, d, env, "npm", "run", "lint")
			runInEnv(t, d, env, "npm", "run", "typecheck")
			runInEnv(t, d, env, "npm", "test")
		})
	}
}

// testFastAPIProject checks a generated FastAPI app the way a user starts it: make install (a .venv with
// the app and its dev tools), then make check (ruff, mypy with the pydantic plugin, pytest).
func testFastAPIProject(t *testing.T) {
	for _, tool := range []string{"python3", "make"} {
		if _, err := exec.LookPath(tool); err != nil {
			missingTool(t, tool+" not installed")
		}
	}
	dir := genType(t, "fastapi", "sample-api")
	runIn(t, dir, "make", "install")
	makeCheck(t, dir)
	py := filepath.Join(dir, ".venv", "bin", "python")
	out := runIn(t, dir, py, "-m", "pytest", "-q")
	if m := pytestPassedRe.FindStringSubmatch(ansiRe.ReplaceAllString(out, "")); m == nil || m[1] != "6" {
		t.Errorf("pytest did not pass the 6 generated tests:\n%s", out)
	}
	// fastapi run must find the app through [tool.fastapi] in pyproject.toml and serve it.
	serveAndGet(t, dir, filepath.Join(dir, ".venv", "bin", "fastapi"), "/healthz", `{"status":"ok"}`, "run", "--host", "127.0.0.1", "--port")

	// The tests must really check something: break the greeting and expect pytest to fail.
	replaceInFile(t, filepath.Join(dir, "src", "sample_api", "greeting.py"), "Hello, ", "Howdy, ")
	mustFail(t, dir, py, "-m", "pytest", "-q")

	// Names that look like the app's modules or test folder, or need converting, must still work.
	for _, name := range []string{"app", "main", "tests", "my.api"} {
		t.Run(name, func(t *testing.T) {
			d := genType(t, "fastapi", name)
			runIn(t, d, "make", "install")
			makeCheck(t, d)
		})
	}
}

func testDjangoProject(t *testing.T) {
	for _, tool := range []string{"python3", "make"} {
		if _, err := exec.LookPath(tool); err != nil {
			missingTool(t, tool+" not installed")
		}
	}
	dir := genType(t, "django", "sample-site")
	runIn(t, dir, "make", "install")
	makeCheck(t, dir) // also runs manage.py check and the missing-migrations check
	py := filepath.Join(dir, ".venv", "bin", "python")
	out := runIn(t, dir, py, "-m", "pytest", "-q")
	if m := pytestPassedRe.FindStringSubmatch(ansiRe.ReplaceAllString(out, "")); m == nil || m[1] != "8" {
		t.Errorf("pytest did not pass the 8 generated tests:\n%s", out)
	}
	// Prepare as the Dockerfile does: static files with hashed names, and the database.
	runIn(t, dir, py, "manage.py", "collectstatic", "--noinput")
	runIn(t, dir, py, "manage.py", "migrate", "--noinput")

	// gunicorn, as in the Dockerfile, must refuse the development secret key and serve with a real one.
	gunicorn := filepath.Join(dir, ".venv", "bin", "gunicorn")
	check := exec.Command(gunicorn, "--check-config", "sample_site.wsgi")
	check.Dir, check.Env = dir, djangoEnv("DJANGO_DEBUG=0")
	if out, err := check.CombinedOutput(); err == nil || !strings.Contains(string(out), "DJANGO_SECRET_KEY is not set") {
		t.Errorf("gunicorn did not refuse the development secret key (%v):\n%s", err, out)
	}
	serveAndGetEnv(t, dir, djangoEnv("DJANGO_DEBUG=0", "DJANGO_SECRET_KEY=integration-test-"+strings.Repeat("k", 40)),
		gunicorn, "/?name=Ada", "Hello, Ada!", "sample_site.wsgi", "--bind")

	// The tests must really check something: break the greeting and expect pytest to fail.
	replaceInFile(t, filepath.Join(dir, "sample_site", "greeting.py"), "Hello, ", "Howdy, ")
	mustFail(t, dir, py, "-m", "pytest", "-q")

	// Names that look like the app's modules, or need converting, must still work.
	for _, name := range []string{"app", "views", "my.site", "my-very-long-django-project-nm"} {
		t.Run(name, func(t *testing.T) {
			d := genType(t, "django", name)
			runIn(t, d, "make", "install")
			makeCheck(t, d)
		})
	}
}

// checkGoWebServer builds a generated go-web project, serves it (ADDR picks the port), and checks the
// htmx fragment and the embedded htmx file. Then it breaks the greeting and expects go test to fail.
func checkGoWebServer(t *testing.T, goBin, proj string) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "server")
	runIn(t, proj, goBin, "build", "-o", bin, "./cmd/sample-app")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	var log strings.Builder
	c := exec.Command(bin)
	c.Env, c.Stdout, c.Stderr = append(os.Environ(), "ADDR="+addr), &log, &log
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = c.Process.Kill()
		_ = c.Wait()
	})
	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(30 * time.Second)
	for {
		res, err := client.Get("http://" + addr + "/healthz")
		if err == nil {
			_ = res.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("go-web server did not start: %v\n%s", err, log.String())
		}
		time.Sleep(100 * time.Millisecond)
	}
	for path, want := range map[string]string{
		"/greeting?name=Ada":         `<p role="status">Hello, Ada!</p>`,
		"/static/htmx-2.0.11.min.js": "var htmx=function()",
	} {
		res, err := client.Get("http://" + addr + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK || !strings.Contains(string(body), want) {
			t.Errorf("GET %s = %d, want 200 containing %q", path, res.StatusCode, want)
		}
	}

	// The tests must really check something: break the greeting and expect go test to fail.
	replaceInFile(t, filepath.Join(proj, "internal", "greeting", "greeting.go"), `"Hello, "`, `"Howdy, "`)
	mustFail(t, proj, goBin, "test", "./...")
}

// djangoEnv is forge's environment without any DJANGO_* variable the developer exported, plus extra.
func djangoEnv(extra ...string) []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "DJANGO_") })
	return append(env, extra...)
}

// serveAndGet starts a server (cmdName args... <free port>) in dir, waits until path answers, and checks the
// body contains want. The server is stopped at the end of the test.
func serveAndGet(t *testing.T, dir, cmdName, path, want string, args ...string) {
	t.Helper()
	serveAndGetEnv(t, dir, nil, cmdName, path, want, args...)
}

// serveAndGetEnv is serveAndGet with the server's environment (nil: forge's own).
func serveAndGetEnv(t *testing.T, dir string, env []string, cmdName, path, want string, args ...string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()

	var log strings.Builder
	portArg := strconv.Itoa(port)
	if args[len(args)-1] == "--bind" {
		portArg = "127.0.0.1:" + portArg // gunicorn takes host:port
	}
	c := exec.Command(cmdName, append(args, portArg)...)
	c.Dir, c.Stdout, c.Stderr, c.Env = dir, &log, &log, env
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = c.Process.Kill()
		_ = c.Wait()
	})
	url := fmt.Sprintf("http://127.0.0.1:%d%s", port, path)
	client := &http.Client{Timeout: 2 * time.Second} // a stalled attempt must not outlive the deadline
	deadline := time.Now().Add(30 * time.Second)
	for {
		res, err := client.Get(url)
		if err == nil {
			body, _ := io.ReadAll(res.Body)
			_ = res.Body.Close()
			if res.StatusCode != http.StatusOK || !strings.Contains(string(body), want) {
				t.Fatalf("GET %s = %d %q, want 200 containing %q\nserver log:\n%s", path, res.StatusCode, body, want, log.String())
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not answer %s within 30s: %v\nserver log:\n%s", url, err, log.String())
		}
		time.Sleep(200 * time.Millisecond)
	}
}
