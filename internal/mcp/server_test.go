package mcp_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/DanielTso/forge/internal/mcp"
)

type rpcResp struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type toolCallResult struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	IsError bool `json:"isError"`
}

func runSession(t *testing.T, lines ...string) []rpcResp {
	t.Helper()
	in := strings.NewReader(strings.Join(lines, "\n") + "\n")
	var out bytes.Buffer
	srv := mcp.NewServer("0.7.0-test")
	if err := srv.Serve(in, &out); err != nil {
		t.Fatalf("Serve returned error: %v", err)
	}
	raw := strings.TrimSpace(out.String())
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, "\n")
	resps := make([]rpcResp, 0, len(parts))
	for i, line := range parts {
		var r rpcResp
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("response line %d is not valid JSON: %v\nline: %s", i, err, line)
		}
		resps = append(resps, r)
	}
	return resps
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

func TestMCPSession(t *testing.T) {
	projDir := filepath.Join(t.TempDir(), "demo-app")

	reqs := []string{
		// 1. initialize
		mustJSON(t, map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "initialize",
			"params": map[string]any{
				"protocolVersion": "2024-11-05",
				"clientInfo":      map[string]any{"name": "test-client", "version": "1.0"},
			},
		}),
		// 2. notifications/initialized (must produce NO response)
		mustJSON(t, map[string]any{
			"jsonrpc": "2.0",
			"method":  "notifications/initialized",
		}),
		// 3. ping
		mustJSON(t, map[string]any{
			"jsonrpc": "2.0",
			"id":      2,
			"method":  "ping",
		}),
		// 4. tools/list
		mustJSON(t, map[string]any{
			"jsonrpc": "2.0",
			"id":      3,
			"method":  "tools/list",
		}),
		// 5. list_types
		mustJSON(t, map[string]any{
			"jsonrpc": "2.0",
			"id":      4,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      "list_types",
				"arguments": map[string]any{},
			},
		}),
		// 6. new_project dry_run: true
		mustJSON(t, map[string]any{
			"jsonrpc": "2.0",
			"id":      5,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "new_project",
				"arguments": map[string]any{
					"dir":     projDir,
					"name":    "demo-app",
					"type":    "go-cli",
					"dry_run": true,
				},
			},
		}),
		// 7. new_project dry_run: false
		mustJSON(t, map[string]any{
			"jsonrpc": "2.0",
			"id":      6,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "new_project",
				"arguments": map[string]any{
					"dir":     projDir,
					"name":    "demo-app",
					"type":    "go-cli",
					"module":  "github.com/example/demo-app",
					"dry_run": false,
				},
			},
		}),
		// 8. doctor on created project
		mustJSON(t, map[string]any{
			"jsonrpc": "2.0",
			"id":      7,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "doctor",
				"arguments": map[string]any{
					"dir": projDir,
				},
			},
		}),
		// 9. add_components (dockerfile)
		mustJSON(t, map[string]any{
			"jsonrpc": "2.0",
			"id":      8,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "add_components",
				"arguments": map[string]any{
					"dir":        projDir,
					"components": []string{"dockerfile"},
				},
			},
		}),
		// 10. upgrade dry_run: true
		mustJSON(t, map[string]any{
			"jsonrpc": "2.0",
			"id":      9,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "upgrade",
				"arguments": map[string]any{
					"dir":     projDir,
					"dry_run": true,
				},
			},
		}),
		// 11. unknown tool -> isError: true
		mustJSON(t, map[string]any{
			"jsonrpc": "2.0",
			"id":      10,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      "does_not_exist",
				"arguments": map[string]any{},
			},
		}),
		// 12. unknown method -> -32601
		mustJSON(t, map[string]any{
			"jsonrpc": "2.0",
			"id":      11,
			"method":  "no/such/method",
		}),
		// 13. invalid JSON -> -32700
		"{not valid json",
	}

	resps := runSession(t, reqs...)
	// 13 requests minus 1 notification = 12 responses.
	if len(resps) != 12 {
		t.Fatalf("expected 12 responses, got %d", len(resps))
	}

	// 1. initialize
	{
		r := resps[0]
		if r.Error != nil {
			t.Fatalf("initialize error: %+v", r.Error)
		}
		if string(r.ID) != "1" {
			t.Fatalf("initialize id = %s, want 1", r.ID)
		}
		var initRes struct {
			ProtocolVersion string         `json:"protocolVersion"`
			Capabilities    map[string]any `json:"capabilities"`
			ServerInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"serverInfo"`
		}
		if err := json.Unmarshal(r.Result, &initRes); err != nil {
			t.Fatalf("unmarshal initialize result: %v", err)
		}
		if initRes.ProtocolVersion != "2024-11-05" {
			t.Errorf("protocolVersion = %q, want 2024-11-05", initRes.ProtocolVersion)
		}
		if initRes.ServerInfo.Name != "forge" || initRes.ServerInfo.Version != "0.7.0-test" {
			t.Errorf("unexpected serverInfo: %+v", initRes.ServerInfo)
		}
		if _, ok := initRes.Capabilities["tools"]; !ok {
			t.Errorf("capabilities missing tools: %+v", initRes.Capabilities)
		}
	}

	// 2. ping (id 2 — confirms notifications/initialized produced no response)
	{
		r := resps[1]
		if string(r.ID) != "2" || r.Error != nil {
			t.Fatalf("ping response unexpected: id=%s err=%+v", r.ID, r.Error)
		}
		if string(r.Result) != "{}" {
			t.Errorf("ping result = %s, want {}", r.Result)
		}
	}

	// 3. tools/list
	{
		r := resps[2]
		if r.Error != nil {
			t.Fatalf("tools/list error: %+v", r.Error)
		}
		var listRes struct {
			Tools []struct {
				Name        string         `json:"name"`
				Description string         `json:"description"`
				InputSchema map[string]any `json:"inputSchema"`
			} `json:"tools"`
		}
		if err := json.Unmarshal(r.Result, &listRes); err != nil {
			t.Fatalf("unmarshal tools/list: %v", err)
		}
		wantTools := []string{"list_types", "doctor", "check", "new_project", "add_components", "upgrade"}
		if len(listRes.Tools) != len(wantTools) {
			t.Fatalf("tools/list count = %d, want %d", len(listRes.Tools), len(wantTools))
		}
		found := map[string]bool{}
		for _, tool := range listRes.Tools {
			found[tool.Name] = true
			if tool.Description == "" {
				t.Errorf("tool %q missing description", tool.Name)
			}
			if tool.InputSchema["type"] != "object" {
				t.Errorf("tool %q inputSchema.type = %v, want object", tool.Name, tool.InputSchema["type"])
			}
		}
		for _, name := range wantTools {
			if !found[name] {
				t.Errorf("tools/list missing expected tool %q", name)
			}
		}
	}

	// 4. list_types
	{
		tc := decodeToolResult(t, resps[3])
		if tc.IsError {
			t.Fatalf("list_types returned isError: %s", tc.Content[0].Text)
		}
		var payload struct {
			Types      []map[string]any `json:"types"`
			Components []map[string]any `json:"components"`
			Licenses   []string         `json:"licenses"`
		}
		if err := json.Unmarshal([]byte(tc.Content[0].Text), &payload); err != nil {
			t.Fatalf("unmarshal list_types payload: %v", err)
		}
		if len(payload.Types) == 0 || len(payload.Components) == 0 || len(payload.Licenses) == 0 {
			t.Errorf("expected non-empty types/components/licenses, got %d/%d/%d",
				len(payload.Types), len(payload.Components), len(payload.Licenses))
		}
	}

	// 5. new_project dry_run: true (should have reported files without writing)
	{
		tc := decodeToolResult(t, resps[4])
		if tc.IsError {
			t.Fatalf("new_project dry_run returned isError: %s", tc.Content[0].Text)
		}
		var payload struct {
			DryRun  bool     `json:"dry_run"`
			Written bool     `json:"written"`
			Files   []string `json:"files"`
		}
		if err := json.Unmarshal([]byte(tc.Content[0].Text), &payload); err != nil {
			t.Fatalf("unmarshal new_project dry_run: %v", err)
		}
		if !payload.DryRun || payload.Written || len(payload.Files) == 0 {
			t.Errorf("unexpected dry_run payload: %+v", payload)
		}
		// Like forge new, new_project writes the check component too.
		if !slices.Contains(payload.Files, ".forge/check.json") || !slices.Contains(payload.Files, ".github/workflows/forge-check.yml") {
			t.Errorf("new_project files lack the check component: %v", payload.Files)
		}
	}

	// 6. new_project dry_run: false (files exist on disk)
	{
		tc := decodeToolResult(t, resps[5])
		if tc.IsError {
			t.Fatalf("new_project write returned isError: %s", tc.Content[0].Text)
		}
		if _, err := os.Stat(filepath.Join(projDir, "go.mod")); err != nil {
			t.Errorf("expected go.mod to exist after new_project: %v", err)
		}
	}

	// 7. doctor
	{
		tc := decodeToolResult(t, resps[6])
		if tc.IsError {
			t.Fatalf("doctor returned isError: %s", tc.Content[0].Text)
		}
		var report struct {
			Type       string   `json:"type"`
			Missing    []string `json:"missing"`
			Compatible []any    `json:"compatible"`
		}
		if err := json.Unmarshal([]byte(tc.Content[0].Text), &report); err != nil {
			t.Fatalf("unmarshal doctor report: %v", err)
		}
		if report.Type != "go-cli" {
			t.Errorf("doctor type = %q, want go-cli", report.Type)
		}
		if len(report.Compatible) == 0 {
			t.Errorf("doctor compatible components empty")
		}
	}

	// 8. add_components (dockerfile)
	{
		tc := decodeToolResult(t, resps[7])
		if tc.IsError {
			t.Fatalf("add_components returned isError: %s", tc.Content[0].Text)
		}
		if _, err := os.Stat(filepath.Join(projDir, "Dockerfile")); err != nil {
			t.Errorf("expected Dockerfile to exist after add_components: %v", err)
		}
	}

	// 9. upgrade dry_run: true
	{
		tc := decodeToolResult(t, resps[8])
		if tc.IsError {
			t.Fatalf("upgrade returned isError: %s", tc.Content[0].Text)
		}
		var upg struct {
			DryRun      bool `json:"dry_run"`
			Applied     bool `json:"applied"`
			Workflows   int  `json:"workflows"`
			Dockerfiles int  `json:"dockerfiles"`
		}
		if err := json.Unmarshal([]byte(tc.Content[0].Text), &upg); err != nil {
			t.Fatalf("unmarshal upgrade payload: %v", err)
		}
		if !upg.DryRun || upg.Applied {
			t.Errorf("expected dry_run=true, applied=false, got %+v", upg)
		}
		if upg.Workflows == 0 || upg.Dockerfiles == 0 {
			t.Errorf("expected workflows>0 and dockerfiles>0, got %+v", upg)
		}
	}

	// 10. unknown tool -> isError: true
	{
		tc := decodeToolResult(t, resps[9])
		if !tc.IsError {
			t.Errorf("expected isError=true for unknown tool")
		}
	}

	// 11. unknown method -> -32601
	{
		r := resps[10]
		if r.Error == nil || r.Error.Code != -32601 {
			t.Errorf("expected -32601 for unknown method, got %+v", r.Error)
		}
	}

	// 12. invalid JSON -> -32700
	{
		r := resps[11]
		if r.Error == nil || r.Error.Code != -32700 {
			t.Errorf("expected -32700 for invalid JSON, got %+v", r.Error)
		}
	}
}

func TestNewProjectDryRunWritesNothingAndRefusesOverwrite(t *testing.T) {
	projDir := filepath.Join(t.TempDir(), "isolated")

	// Dry run must not create the directory or any files.
	resps := runSession(t, mustJSON(t, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "new_project",
			"arguments": map[string]any{
				"dir":     projDir,
				"name":    "isolated",
				"type":    "generic",
				"dry_run": true,
			},
		},
	}))
	if len(resps) != 1 {
		t.Fatalf("expected 1 response, got %d", len(resps))
	}
	if _, err := os.Stat(projDir); !os.IsNotExist(err) {
		t.Fatalf("dry_run created %s (err=%v)", projDir, err)
	}

	// Write once, then attempt overwrite without force (must fail with isError: true),
	// then overwrite with force: true (must succeed).
	resps = runSession(t,
		mustJSON(t, map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "new_project",
				"arguments": map[string]any{
					"dir":  projDir,
					"name": "isolated",
					"type": "generic",
				},
			},
		}),
		mustJSON(t, map[string]any{
			"jsonrpc": "2.0",
			"id":      2,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "new_project",
				"arguments": map[string]any{
					"dir":  projDir,
					"name": "isolated",
					"type": "generic",
				},
			},
		}),
		mustJSON(t, map[string]any{
			"jsonrpc": "2.0",
			"id":      3,
			"method":  "tools/call",
			"params": map[string]any{
				"name": "new_project",
				"arguments": map[string]any{
					"dir":   projDir,
					"name":  "isolated",
					"type":  "generic",
					"force": true,
				},
			},
		}),
	)
	if len(resps) != 3 {
		t.Fatalf("expected 3 responses, got %d", len(resps))
	}
	if decodeToolResult(t, resps[0]).IsError {
		t.Fatalf("initial new_project failed unexpectedly")
	}
	if !decodeToolResult(t, resps[1]).IsError {
		t.Errorf("expected overwrite without force to return isError=true")
	}
	if decodeToolResult(t, resps[2]).IsError {
		t.Errorf("expected overwrite with force=true to succeed")
	}
}

func decodeToolResult(t *testing.T, r rpcResp) toolCallResult {
	t.Helper()
	if r.Error != nil {
		t.Fatalf("unexpected JSON-RPC error: %+v", r.Error)
	}
	var tc toolCallResult
	if err := json.Unmarshal(r.Result, &tc); err != nil {
		t.Fatalf("unmarshal toolCallResult: %v\nraw: %s", err, r.Result)
	}
	if len(tc.Content) == 0 {
		t.Fatalf("toolCallResult has empty content")
	}
	return tc
}

func callTool(t *testing.T, name string, id int, args map[string]any) string {
	t.Helper()
	return mustJSON(t, map[string]any{
		"jsonrpc": "2.0", "id": id, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	})
}

func TestReleaseComponentOverMCP(t *testing.T) {
	goDir := t.TempDir()
	// An existing repo with main at the root, not under cmd/.
	for name, body := range map[string]string{
		"go.mod":  "module example.com/tool\n\ngo 1.24\n",
		"main.go": "package main\n\nfunc main() {}\n",
	} {
		if err := os.WriteFile(filepath.Join(goDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pyDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(pyDir, "pyproject.toml"), []byte("[project]\nname = \"pyapp\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	resps := runSession(t,
		callTool(t, "list_types", 1, map[string]any{}),
		callTool(t, "add_components", 2, map[string]any{"dir": goDir, "components": []string{"release"}}),
		callTool(t, "add_components", 3, map[string]any{"dir": pyDir, "components": []string{"release"}}),
	)
	if len(resps) != 3 {
		t.Fatalf("got %d responses, want 3", len(resps))
	}

	var payload struct {
		Components []struct {
			Name  string   `json:"name"`
			Types []string `json:"types"`
		} `json:"components"`
	}
	tc := decodeToolResult(t, resps[0])
	if err := json.Unmarshal([]byte(tc.Content[0].Text), &payload); err != nil {
		t.Fatal(err)
	}
	var types []string
	for _, c := range payload.Components {
		if c.Name == "release" {
			types = c.Types
		}
	}
	if strings.Join(types, ",") != "go-cli,go-service,go-web,rust" {
		t.Errorf("list_types release types = %v", types)
	}

	if tc := decodeToolResult(t, resps[1]); tc.IsError {
		t.Fatalf("add_components release returned isError: %s", tc.Content[0].Text)
	}
	gr, err := os.ReadFile(filepath.Join(goDir, ".goreleaser.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gr), "main: .\n") || !strings.Contains(string(gr), "binary: tool\n") {
		t.Errorf(".goreleaser.yaml should build the root package as tool:\n%s", gr)
	}
	if _, err := os.Stat(filepath.Join(goDir, ".github", "workflows", "release.yml")); err != nil {
		t.Errorf("release.yml not written: %v", err)
	}

	tc = decodeToolResult(t, resps[2])
	if !tc.IsError || !strings.Contains(tc.Content[0].Text, "does not apply to project type") {
		t.Errorf("python release should be refused, got isError=%v %v", tc.IsError, tc.Content)
	}
	if _, err := os.Stat(filepath.Join(pyDir, ".github")); err == nil {
		t.Error("refused add_components wrote files")
	}
}

func TestAddComponentsRefusesReleaseWithOtherGoReleaserConfig(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":          "module example.com/tool\n\ngo 1.24\n",
		"main.go":         "package main\n\nfunc main() {}\n",
		".goreleaser.yml": "version: 2\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	resps := runSession(t,
		callTool(t, "add_components", 1, map[string]any{"dir": dir, "components": []string{"release"}}),
		callTool(t, "add_components", 2, map[string]any{"dir": dir, "components": []string{"release"}, "force": true}),
		callTool(t, "add_components", 3, map[string]any{"dir": dir, "components": []string{"release"}, "dry_run": true}),
	)
	if len(resps) != 3 {
		t.Fatalf("got %d responses, want 3", len(resps))
	}
	for i, r := range resps {
		tc := decodeToolResult(t, r)
		if !tc.IsError || !strings.Contains(tc.Content[0].Text, `component \"release\" is already set up here: .goreleaser.yml exists`) {
			t.Errorf("call %d: want an already-set-up refusal, got isError=%v %s", i+1, tc.IsError, tc.Content[0].Text)
		}
	}
	for _, p := range []string{".goreleaser.yaml", filepath.Join(".github", "workflows", "release.yml")} {
		if _, err := os.Stat(filepath.Join(dir, p)); err == nil {
			t.Errorf("refused add_components wrote %s", p)
		}
	}
}

func TestDemoComponentOverMCP(t *testing.T) {
	goDir := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":  "module example.com/tool\n\ngo 1.24\n",
		"main.go": "package main\n\nfunc main() {}\n",
	} {
		if err := os.WriteFile(filepath.Join(goDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pyDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(pyDir, "pyproject.toml"), []byte("[project]\nname = \"pyapp\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	resps := runSession(t,
		callTool(t, "list_types", 1, map[string]any{}),
		callTool(t, "add_components", 2, map[string]any{"dir": goDir, "components": []string{"demo"}, "dry_run": true}),
		callTool(t, "add_components", 3, map[string]any{"dir": goDir, "components": []string{"demo"}}),
		callTool(t, "add_components", 4, map[string]any{"dir": pyDir, "components": []string{"demo"}}),
	)
	if len(resps) != 4 {
		t.Fatalf("got %d responses, want 4", len(resps))
	}

	var list struct {
		Components []struct {
			Name  string   `json:"name"`
			Types []string `json:"types"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(decodeToolResult(t, resps[0]).Content[0].Text), &list); err != nil {
		t.Fatal(err)
	}
	var types []string
	for _, c := range list.Components {
		if c.Name == "demo" {
			types = c.Types
		}
	}
	if strings.Join(types, ",") != "go-cli,rust" {
		t.Errorf("list_types demo types = %v", types)
	}

	type addResult struct {
		Files     []string `json:"files"`
		NextSteps []string `json:"next_steps"`
		Written   bool     `json:"written"`
	}
	decode := func(raw rpcResp) addResult {
		tc := decodeToolResult(t, raw)
		if tc.IsError {
			t.Fatalf("add_components demo returned isError: %s", tc.Content[0].Text)
		}
		var r addResult
		if err := json.Unmarshal([]byte(tc.Content[0].Text), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	dry := decode(resps[1])
	if dry.Written || len(dry.NextSteps) == 0 {
		t.Errorf("dry run: written=%v next_steps=%v", dry.Written, dry.NextSteps)
	}

	added := decode(resps[2])
	if !added.Written || !slices.Contains(added.Files, "docs/demo/linux.tape") || !slices.Contains(added.Files, ".github/workflows/demo.yml") {
		t.Errorf("added = %+v", added)
	}
	if !strings.Contains(strings.Join(added.NextSteps, "\n"), "gh workflow run demo.yml") {
		t.Errorf("next_steps = %v", added.NextSteps)
	}
	body, err := os.ReadFile(filepath.Join(goDir, "docs", "demo", "body.tape"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "go run . -version") {
		t.Errorf("body.tape should run the root package:\n%s", body)
	}

	tc := decodeToolResult(t, resps[3])
	if !tc.IsError || !strings.Contains(tc.Content[0].Text, "does not apply to project type") {
		t.Errorf("python demo should be refused, got isError=%v %v", tc.IsError, tc.Content)
	}
	if _, err := os.Stat(filepath.Join(pyDir, "docs")); err == nil {
		t.Error("refused add_components wrote files")
	}
}

func TestAddComponentsOmitsNextStepsWhenNone(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte("[project]\nname = \"pyapp\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	resps := runSession(t, callTool(t, "add_components", 1, map[string]any{"dir": dir, "components": []string{"editorconfig"}}))
	tc := decodeToolResult(t, resps[0])
	if tc.IsError {
		t.Fatalf("isError: %s", tc.Content[0].Text)
	}
	if strings.Contains(tc.Content[0].Text, "next_steps") {
		t.Errorf("a component without next steps should not return the field: %s", tc.Content[0].Text)
	}
}

func TestMCPCheckTool(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".forge"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".forge", "check.json"), []byte(`{"maxLines":3}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	resp := runSession(t,
		mustJSON(t, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}),
		callTool(t, "check", 2, map[string]any{"dir": dir}),
		callTool(t, "check", 3, map[string]any{}),
		callTool(t, "check", 4, map[string]any{"dir": dir, "base": "origin/mian"}),
	)
	if !strings.Contains(string(resp[0].Result), `"name":"check"`) {
		t.Errorf("tools/list lacks check: %s", resp[0].Result)
	}
	tc := decodeToolResult(t, resp[1])
	if tc.IsError {
		t.Fatalf("check errored: %s", tc.Content[0].Text)
	}
	var rep struct {
		Violations []struct {
			Rule string `json:"rule"`
		} `json:"violations"`
	}
	if err := json.Unmarshal([]byte(tc.Content[0].Text), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Violations) != 1 || rep.Violations[0].Rule != "size" {
		t.Errorf("want one size violation, got %s", tc.Content[0].Text)
	}
	if !decodeToolResult(t, resp[2]).IsError {
		t.Error("missing dir should be an error")
	}
	if bad := decodeToolResult(t, resp[3]); !bad.IsError || !strings.Contains(bad.Content[0].Text, `unknown base ref \"origin/mian\"`) {
		t.Errorf("unknown base should be a tool error, got %+v", bad)
	}
}
