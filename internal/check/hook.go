package check

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// hookEvent is the part of a Claude Code PostToolUse event the hook reads.
type hookEvent struct {
	Cwd       string `json:"cwd"`
	ToolInput struct {
		FilePath string `json:"file_path"`
	} `json:"tool_input"`
}

// RunHook reads a Claude Code PostToolUse event from stdin and writes the new
// violations in the edited file to stderr. It returns 2 when it wrote any (the
// code that shows stderr to Claude) and 0 otherwise. Nothing else is ever
// returned: another non-zero code would show the user a "hook failed" notice,
// so an unreadable event, a missing file or a panic all end in 0.
func RunHook(stdin io.Reader, stderr io.Writer) (code int) {
	defer func() {
		if recover() != nil {
			code = 0
		}
	}()
	var ev hookEvent
	if err := json.NewDecoder(io.LimitReader(stdin, 4<<20)).Decode(&ev); err != nil {
		return 0
	}
	file := ev.ToolInput.FilePath
	if file == "" {
		return 0
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(ev.Cwd, file)
	}
	file = filepath.Clean(file)
	if !filepath.IsAbs(file) {
		return 0
	}
	dir, ok := hookProjectDir(filepath.Dir(file))
	if !ok {
		return 0
	}
	rel, err := filepath.Rel(dir, file)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return 0
	}
	rel = filepath.ToSlash(rel)

	p, err := OpenProject(dir)
	if err != nil {
		fmt.Fprintf(stderr, "forge check: %v\n", err)
		return 2
	}
	defer func() { _ = p.Close() }()
	if p.Rules.Ignored(rel) || !IsSource(rel) {
		return 0
	}
	now, err := readRegular(p.Root, rel)
	if err != nil {
		return 0
	}
	vs := p.CheckFile(rel, now, nil, false)
	if len(vs) == 0 {
		return 0 // a clean file needs no baseline, so no git process
	}
	base, found := BaselineFor(dir, "HEAD", rel)
	var msgs []string
	for _, v := range p.CheckFile(rel, now, base, found) {
		if !v.Existing {
			msgs = append(msgs, Format(v))
		}
	}
	if len(msgs) == 0 {
		return 0
	}
	fmt.Fprintln(stderr, strings.Join(msgs, "\n\n"))
	return 2
}

// hookProjectDir walks up from dir to the nearest directory holding the rules file.
func hookProjectDir(dir string) (string, bool) {
	for {
		if info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(RulesPath))); err == nil && info.Mode().IsRegular() {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
