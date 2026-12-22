// Package mcp implements a zero-dependency stdio Model Context Protocol (MCP) server for forge.
package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/DanielTso/forge/internal/check"
	"github.com/DanielTso/forge/internal/scaffold"
)

const (
	jsonRPCVersion  = "2.0"
	protocolVersion = "2024-11-05"

	errCodeParseError     = -32700
	errCodeMethodNotFound = -32601
	errCodeInvalidParams  = -32602
)

// Server serves forge's scaffolding, diagnostics, and upgrade tools over MCP stdio JSON-RPC 2.0.
type Server struct {
	Version string
}

// NewServer constructs an MCP Server reporting the given forge version.
func NewServer(version string) *Server {
	return &Server{Version: version}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type callToolResult struct {
	Content []textContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

type toolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// Serve reads newline-delimited JSON-RPC 2.0 messages from in and writes responses to out until EOF.
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	reader := bufio.NewReader(in)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}

		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			if resp := s.handleLine(trimmed); resp != nil {
				if writeErr := writeResponse(out, resp); writeErr != nil {
					return writeErr
				}
			}
		}

		if errors.Is(err, io.EOF) {
			return nil
		}
	}
}

func writeResponse(out io.Writer, resp *rpcResponse) error {
	data, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = out.Write(data)
	return err
}

func (s *Server) handleLine(line []byte) *rpcResponse {
	var req rpcRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return &rpcResponse{
			JSONRPC: jsonRPCVersion,
			ID:      json.RawMessage("null"),
			Error: &rpcError{
				Code:    errCodeParseError,
				Message: "Parse error",
			},
		}
	}

	if isNotification(req) {
		return nil
	}

	switch req.Method {
	case "initialize":
		return &rpcResponse{
			JSONRPC: jsonRPCVersion,
			ID:      req.ID,
			Result:  s.handleInitialize(req.Params),
		}
	case "ping":
		return &rpcResponse{
			JSONRPC: jsonRPCVersion,
			ID:      req.ID,
			Result:  map[string]any{},
		}
	case "tools/list":
		return &rpcResponse{
			JSONRPC: jsonRPCVersion,
			ID:      req.ID,
			Result: map[string]any{
				"tools": toolDefinitions(),
			},
		}
	case "tools/call":
		return s.handleToolsCall(req.ID, req.Params)
	default:
		return &rpcResponse{
			JSONRPC: jsonRPCVersion,
			ID:      req.ID,
			Error: &rpcError{
				Code:    errCodeMethodNotFound,
				Message: fmt.Sprintf("Method not found: %s", req.Method),
			},
		}
	}
}

func isNotification(req rpcRequest) bool {
	if strings.HasPrefix(req.Method, "notifications/") {
		return true
	}
	id := bytes.TrimSpace(req.ID)
	return len(id) == 0 || bytes.Equal(id, []byte("null"))
}

func (s *Server) handleInitialize(rawParams json.RawMessage) map[string]any {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(rawParams) > 0 {
		_ = json.Unmarshal(rawParams, &params)
	}
	proto := protocolVersion
	if params.ProtocolVersion != "" {
		proto = params.ProtocolVersion
	}
	return map[string]any{
		"protocolVersion": proto,
		"capabilities": map[string]any{
			"tools": map[string]any{},
		},
		"serverInfo": map[string]any{
			"name":    "forge",
			"version": s.Version,
		},
	}
}

func (s *Server) handleToolsCall(id json.RawMessage, rawParams json.RawMessage) *rpcResponse {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil || params.Name == "" {
		return &rpcResponse{
			JSONRPC: jsonRPCVersion,
			ID:      id,
			Error: &rpcError{
				Code:    errCodeInvalidParams,
				Message: "Invalid params: tool name is required",
			},
		}
	}

	result := s.dispatchTool(params.Name, params.Arguments)
	return &rpcResponse{
		JSONRPC: jsonRPCVersion,
		ID:      id,
		Result:  result,
	}
}

func (s *Server) dispatchTool(name string, rawArgs json.RawMessage) callToolResult {
	var (
		payload any
		err     error
	)

	switch name {
	case "list_types":
		payload, err = toolListTypes()
	case "doctor":
		payload, err = toolDoctor(rawArgs)
	case "check":
		payload, err = toolCheck(rawArgs)
	case "new_project":
		payload, err = toolNewProject(rawArgs)
	case "add_components":
		payload, err = toolAddComponents(rawArgs)
	case "upgrade":
		payload, err = toolUpgrade(rawArgs)
	default:
		err = fmt.Errorf("unknown tool %q", name)
	}

	if err != nil {
		return toolError(err)
	}
	return toolJSON(payload)
}

func toolJSON(v any) callToolResult {
	b, err := json.Marshal(v)
	if err != nil {
		return toolError(err)
	}
	return callToolResult{
		Content: []textContent{{Type: "text", Text: string(b)}},
	}
}

func toolError(err error) callToolResult {
	b, _ := json.Marshal(map[string]string{"error": err.Error()})
	return callToolResult{
		Content: []textContent{{Type: "text", Text: string(b)}},
		IsError: true,
	}
}

func decodeArgs(raw json.RawMessage, dst any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}

func toolListTypes() (any, error) {
	type projectTypeInfo struct {
		ID          string   `json:"id"`
		Lang        string   `json:"lang,omitempty"`
		Description string   `json:"description"`
		NextSteps   []string `json:"next_steps,omitempty"`
	}
	type componentInfo struct {
		Name         string   `json:"name"`
		Description  string   `json:"description"`
		ExcludeTypes []string `json:"exclude_types,omitempty"`
		Types        []string `json:"types,omitempty"`
	}

	rawTypes := scaffold.Types()
	types := make([]projectTypeInfo, len(rawTypes))
	for i, t := range rawTypes {
		types[i] = projectTypeInfo{
			ID:          t.ID,
			Lang:        t.Lang,
			Description: t.Description,
			NextSteps:   t.NextSteps,
		}
	}

	rawComps := scaffold.Components()
	comps := make([]componentInfo, len(rawComps))
	for i, c := range rawComps {
		comps[i] = componentInfo{
			Name:         c.Name,
			Description:  c.Description,
			ExcludeTypes: c.ExcludeTypes,
			Types:        c.Types,
		}
	}

	return map[string]any{
		"types":      types,
		"components": comps,
		"licenses":   scaffold.Licenses(),
	}, nil
}

func toolDoctor(rawArgs json.RawMessage) (any, error) {
	var args struct {
		Dir  string `json:"dir"`
		Type string `json:"type"`
	}
	if err := decodeArgs(rawArgs, &args); err != nil {
		return nil, err
	}
	if args.Dir == "" {
		return nil, errors.New("dir is required")
	}
	return scaffold.Diagnose(args.Dir, args.Type)
}

func toolNewProject(rawArgs json.RawMessage) (any, error) {
	var args struct {
		Dir         string `json:"dir"`
		Name        string `json:"name"`
		Type        string `json:"type"`
		Module      string `json:"module"`
		Description string `json:"description"`
		Author      string `json:"author"`
		License     string `json:"license"`
		DryRun      bool   `json:"dry_run"`
		Force       bool   `json:"force"`
	}
	if err := decodeArgs(rawArgs, &args); err != nil {
		return nil, err
	}
	if args.Dir == "" {
		return nil, errors.New("dir is required")
	}
	if args.Name == "" {
		return nil, errors.New("name is required")
	}
	if args.Type == "" {
		return nil, errors.New("type is required")
	}

	opts := scaffold.Options{
		Name:        args.Name,
		Type:        args.Type,
		Module:      args.Module,
		Description: args.Description,
		Author:      args.Author,
		License:     args.License,
	}
	if err := opts.Normalize(); err != nil {
		return nil, err
	}
	if err := opts.CheckNewProject(); err != nil {
		return nil, err
	}

	files, err := scaffold.RenderNew(opts)
	if err != nil {
		return nil, err
	}

	paths := filePaths(files)
	if args.DryRun {
		conflicts, err := scaffold.Conflicts(args.Dir, files)
		if err != nil {
			return nil, err
		}
		if conflicts == nil {
			conflicts = []string{}
		}
		return map[string]any{
			"dir":       args.Dir,
			"name":      opts.Name,
			"type":      opts.Type,
			"files":     paths,
			"conflicts": conflicts,
			"dry_run":   true,
			"written":   false,
		}, nil
	}

	if err := scaffold.Write(args.Dir, files, args.Force); err != nil {
		return nil, err
	}

	return map[string]any{
		"dir":     args.Dir,
		"name":    opts.Name,
		"type":    opts.Type,
		"files":   paths,
		"dry_run": false,
		"written": true,
	}, nil
}

func toolAddComponents(rawArgs json.RawMessage) (any, error) {
	var args struct {
		Dir        string   `json:"dir"`
		Components []string `json:"components"`
		Type       string   `json:"type"`
		Name       string   `json:"name"`
		Module     string   `json:"module"`
		Author     string   `json:"author"`
		License    string   `json:"license"`
		DryRun     bool     `json:"dry_run"`
		Force      bool     `json:"force"`
	}
	if err := decodeArgs(rawArgs, &args); err != nil {
		return nil, err
	}
	if args.Dir == "" {
		return nil, errors.New("dir is required")
	}
	if len(args.Components) == 0 {
		return nil, errors.New("components must contain at least one component name")
	}

	comps := make([]scaffold.Component, 0, len(args.Components))
	for _, name := range args.Components {
		c, err := scaffold.LookupComponent(name)
		if err != nil {
			return nil, err
		}
		comps = append(comps, c)
	}

	det, err := scaffold.Detect(args.Dir)
	if err != nil {
		return nil, err
	}

	absDir, err := filepath.Abs(args.Dir)
	if err != nil {
		absDir = args.Dir
	}

	opts := scaffold.Options{
		Type:               firstNonEmpty(args.Type, det.Type),
		Name:               firstNonEmpty(args.Name, det.Name, filepath.Base(absDir)),
		Module:             firstNonEmpty(args.Module, det.Module),
		GoVersion:          det.GoVersion,
		DotnetVersion:      det.DotnetVersion,
		DotnetWorkspace:    det.DotnetWorkspace,
		RubyVersion:        det.RubyVersion,
		JavaVersion:        det.JavaVersion,
		DjangoWSGI:         det.DjangoWSGI,
		LuaRockspec:        det.LuaRockspec,
		HaskellExe:         det.HaskellExe,
		HaskellNoExe:       det.HaskellNoExe,
		HaskellPackageDirs: det.HaskellPackageDirs,
		OCamlExe:           det.OCamlExe,
		OCamlNoExe:         det.OCamlNoExe,
		NimBin:             det.NimBin,
		NimNoBin:           det.NimNoBin,
		NimBinDir:          det.NimBinDir,
		OdinSrc:            det.OdinSrc,
		OdinTests:          det.OdinTests,
		OdinNoTests:        det.OdinNoTests,
		OdinNoMain:         det.OdinNoMain,
		GoMain:             det.GoMain,
		Author:             args.Author,
		License:            args.License,
	}
	if err := opts.Normalize(); err != nil {
		return nil, err
	}

	var files []scaffold.File
	seen := map[string]bool{}
	for _, c := range comps {
		rendered, err := scaffold.RenderComponent(opts, c)
		if err != nil {
			return nil, err
		}
		if err := scaffold.CheckNotSetUp(args.Dir, c); err != nil {
			return nil, err
		}
		for _, f := range rendered {
			if !seen[f.Path] {
				seen[f.Path] = true
				files = append(files, f)
			}
		}
	}

	paths := filePaths(files)
	// Files the user already has and forge never overwrites (CLAUDE.md) are reported as kept, not written.
	kept := nonNil(scaffold.Kept(args.Dir, files))
	if args.DryRun {
		conflicts, err := scaffold.Conflicts(args.Dir, files)
		if err != nil {
			return nil, err
		}
		if conflicts == nil {
			conflicts = []string{}
		}
		result := map[string]any{
			"dir":        args.Dir,
			"type":       opts.Type,
			"components": args.Components,
			"files":      slices.DeleteFunc(paths, func(p string) bool { return slices.Contains(kept, p) }),
			"conflicts":  conflicts,
			"kept":       kept,
			"notes":      keptNotes(args.Dir, kept),
			"dry_run":    true,
			"written":    false,
		}
		if steps := scaffold.NextSteps(comps); len(steps) > 0 {
			result["next_steps"] = steps
		}
		return result, nil
	}

	if err := scaffold.Write(args.Dir, files, args.Force); err != nil {
		return nil, err
	}

	result := map[string]any{
		"dir":        args.Dir,
		"type":       opts.Type,
		"components": args.Components,
		"files":      slices.DeleteFunc(paths, func(p string) bool { return slices.Contains(kept, p) }),
		"kept":       kept,
		"notes":      keptNotes(args.Dir, kept),
		"dry_run":    false,
		"written":    true,
	}
	if steps := scaffold.NextSteps(comps); len(steps) > 0 {
		result["next_steps"] = steps
	}
	return result, nil
}

// keptNotes says what to do about each kept file, e.g. add @AGENTS.md to an existing CLAUDE.md.
func keptNotes(dir string, kept []string) []string {
	notes := []string{}
	for _, p := range kept {
		if n := scaffold.KeptNote(dir, p); n != "" {
			notes = append(notes, n)
		}
	}
	return notes
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func toolCheck(rawArgs json.RawMessage) (any, error) {
	var args struct {
		Dir  string `json:"dir"`
		Base string `json:"base"`
		All  bool   `json:"all"`
	}
	if err := decodeArgs(rawArgs, &args); err != nil {
		return nil, err
	}
	if args.Dir == "" {
		return nil, errors.New("dir is required")
	}
	rules := check.DefaultRules("")
	if det, err := scaffold.Detect(args.Dir); err == nil {
		rules = check.DefaultRules(det.Type)
	}
	base, note, err := check.ResolveBase(args.Dir, args.Base)
	if err != nil {
		return nil, err
	}
	report, err := check.CheckProject(args.Dir, check.Options{
		Base:     base,
		All:      args.All,
		Defaults: &rules,
	})
	report.Note = note
	return report, err
}

func toolUpgrade(rawArgs json.RawMessage) (any, error) {
	var args struct {
		Dir    string `json:"dir"`
		DryRun bool   `json:"dry_run"`
	}
	if err := decodeArgs(rawArgs, &args); err != nil {
		return nil, err
	}
	if args.Dir == "" {
		return nil, errors.New("dir is required")
	}

	plan, err := scaffold.PlanUpgrade(args.Dir)
	if err != nil {
		return nil, err
	}

	applied := false
	if !args.DryRun && len(plan.Changes) > 0 {
		if err := scaffold.ApplyUpgrade(args.Dir, plan); err != nil {
			return nil, err
		}
		applied = true
	}

	type upgradeChange struct {
		File   string `json:"file"`
		Line   int    `json:"line"`
		Action string `json:"action"`
		From   string `json:"from"`
		To     string `json:"to"`
	}
	changes := make([]upgradeChange, len(plan.Changes))
	for i, c := range plan.Changes {
		changes[i] = upgradeChange(c)
	}
	advisories := plan.Advisories
	if advisories == nil {
		advisories = []string{}
	}
	suggestions := plan.Suggestions
	if suggestions == nil {
		suggestions = []string{}
	}

	return map[string]any{
		"dir":         args.Dir,
		"workflows":   plan.Workflows,
		"dockerfiles": plan.Dockerfiles,
		"changes":     changes,
		"advisories":  advisories,
		"suggestions": suggestions,
		"dry_run":     args.DryRun,
		"applied":     applied,
	}, nil
}

func filePaths(files []scaffold.File) []string {
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	return paths
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func toolDefinitions() []toolDefinition {
	return []toolDefinition{
		{
			Name:        "list_types",
			Description: "List all supported forge project types, addable components, and bundled licenses.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "doctor",
			Description: "Audit an existing project directory for missing compatible components and outdated CI/Dockerfile versions (read-only).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dir": map[string]any{
						"type":        "string",
						"description": "Path to the project directory to audit.",
					},
					"type": map[string]any{
						"type":        "string",
						"description": "Optional project type ID override (e.g. go-cli, python, rust).",
					},
				},
				"required": []string{"dir"},
			},
		},
		{
			Name:        "check",
			Description: "Report new file-size and import-rule violations in a project against its .forge/check.json rules (read-only). Existing debt is marked existing and never counts as new.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dir": map[string]any{
						"type":        "string",
						"description": "Path to the project directory to check.",
					},
					"base": map[string]any{
						"type":        "string",
						"description": "Optional git ref to compare against (default HEAD). An unknown ref is an error.",
					},
					"all": map[string]any{
						"type":        "boolean",
						"description": "If true, check every file instead of only the changed ones.",
					},
				},
				"required": []string{"dir"},
			},
		},
		{
			Name:        "new_project",
			Description: "Scaffold a new project in a directory using forge templates. Refuses to overwrite existing files unless force is true.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dir": map[string]any{
						"type":        "string",
						"description": "Target directory to write the scaffolded project into.",
					},
					"name": map[string]any{
						"type":        "string",
						"description": "Project name (e.g. my-tool).",
					},
					"type": map[string]any{
						"type":        "string",
						"description": "Project type ID (see list_types).",
					},
					"module": map[string]any{
						"type":        "string",
						"description": "Optional Go module path (or github.com/<user>/<repo> for the Java/Kotlin package or the PHP Composer vendor).",
					},
					"description": map[string]any{
						"type":        "string",
						"description": "Optional short project description.",
					},
					"author": map[string]any{
						"type":        "string",
						"description": "Optional author / copyright holder.",
					},
					"license": map[string]any{
						"type":        "string",
						"description": "Optional license ID (default MIT, or 'none').",
					},
					"dry_run": map[string]any{
						"type":        "boolean",
						"description": "If true, list files that would be generated without writing anything.",
					},
					"force": map[string]any{
						"type":        "boolean",
						"description": "If true, allow overwriting existing files.",
					},
				},
				"required": []string{"dir", "name", "type"},
			},
		},
		{
			Name:        "add_components",
			Description: "Add one or more standard components (e.g. ci, dockerfile, dependabot, license, release, demo) to an existing project directory.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dir": map[string]any{
						"type":        "string",
						"description": "Path to the existing project directory.",
					},
					"components": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "Component names to add (see list_types).",
					},
					"type": map[string]any{
						"type":        "string",
						"description": "Optional project type ID override (defaults to detected type).",
					},
					"name": map[string]any{
						"type":        "string",
						"description": "Optional project name override.",
					},
					"module": map[string]any{
						"type":        "string",
						"description": "Optional Go module path override.",
					},
					"author": map[string]any{
						"type":        "string",
						"description": "Optional author / copyright holder.",
					},
					"license": map[string]any{
						"type":        "string",
						"description": "Optional license ID (default MIT).",
					},
					"dry_run": map[string]any{
						"type":        "boolean",
						"description": "If true, preview files without writing anything.",
					},
					"force": map[string]any{
						"type":        "boolean",
						"description": "If true, allow overwriting existing files.",
					},
				},
				"required": []string{"dir", "components"},
			},
		},
		{
			Name:        "upgrade",
			Description: "Inspect and optionally update outdated GitHub Actions pins, safe tool versions, and Dockerfile base images in a project directory.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"dir": map[string]any{
						"type":        "string",
						"description": "Path to the project directory to inspect or upgrade.",
					},
					"dry_run": map[string]any{
						"type":        "boolean",
						"description": "If true, report planned changes without modifying files.",
					},
				},
				"required": []string{"dir"},
			},
		},
	}
}
