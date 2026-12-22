package check

import (
	"bytes"
	"path"
	"regexp"
	"sort"
	"strings"
)

// Import is one import statement found in a source file.
type Import struct {
	Line int    // 1-based line holding the module specifier
	Spec string // module specifier as written
	Text string // trimmed source line, for messages
}

// LangOf names the import dialect of a file by extension: "js", "go",
// "python", or "" when the file is not read.
func LangOf(rel string) string {
	switch strings.ToLower(path.Ext(rel)) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts":
		return "js"
	case ".go":
		return "go"
	case ".py":
		return "python"
	}
	return ""
}

// ParseImports lists the imports of src. It reads line by line with comments
// and string bodies masked out; it is not a parser, so exotic syntax can be
// missed but commented-out code is never reported.
func ParseImports(lang string, src []byte) []Import {
	var f func(*scan) []Import
	var m maskStyle
	switch lang {
	case "js":
		f, m = scanJS, maskStyle{lineComment: "//", block: true, quotes: "'\"`", multi: "`"}
	case "go":
		f, m = scanGo, maskStyle{lineComment: "//", block: true, quotes: "'\"`", multi: "`"}
	case "python":
		f, m = scanPython, maskStyle{lineComment: "#", quotes: "'\"", triple: true}
	default:
		return nil
	}
	s := &scan{src: src, masked: mask(src, m)}
	s.lines = bytes.Split(src, []byte("\n"))
	s.starts = lineStarts(src)
	return f(s)
}

type scan struct {
	src, masked []byte
	lines       [][]byte
	starts      []int
}

func lineStarts(b []byte) []int {
	starts := []int{0}
	for i, c := range b {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// lineAt returns the 1-based line of byte offset off.
func (s *scan) lineAt(off int) int {
	return sort.Search(len(s.starts), func(i int) bool { return s.starts[i] > off })
}

func (s *scan) imp(line int, spec string) Import {
	return Import{Line: line, Spec: spec, Text: strings.TrimSpace(string(s.lines[line-1]))}
}

type maskStyle struct {
	lineComment string
	block       bool   // /* */ comments
	quotes      string // string delimiters
	multi       string // delimiters whose strings may span lines
	triple      bool   // Python triple-quoted strings
}

// mask returns src with comments blanked and string bodies replaced by 'x',
// keeping every byte offset and newline in place. Quote characters stay.
func mask(src []byte, st maskStyle) []byte {
	out := bytes.Clone(src)
	blank := func(from, to int, c byte) {
		for i := from; i < to; i++ {
			if out[i] != '\n' {
				out[i] = c
			}
		}
	}
	for i := 0; i < len(src); {
		switch {
		case bytes.HasPrefix(src[i:], []byte(st.lineComment)):
			end := bytes.IndexByte(src[i:], '\n')
			if end < 0 {
				end = len(src) - i
			}
			blank(i, i+end, ' ')
			i += end
		case st.block && bytes.HasPrefix(src[i:], []byte("/*")):
			end := bytes.Index(src[i+2:], []byte("*/"))
			end = ifElse(end < 0, len(src), i+2+end+2)
			blank(i, end, ' ')
			i = end
		case strings.IndexByte(st.quotes, src[i]) >= 0:
			q := src[i]
			if st.triple && bytes.HasPrefix(src[i:], bytes.Repeat([]byte{q}, 3)) {
				end := bytes.Index(src[i+3:], bytes.Repeat([]byte{q}, 3))
				end = ifElse(end < 0, len(src), i+3+end)
				blank(i+3, end, 'x')
				i = min(end+3, len(src))
				continue
			}
			j := i + 1
			for j < len(src) && src[j] != q {
				if src[j] == '\\' && q != '`' && j+1 < len(src) && src[j+1] != '\n' {
					j++
				} else if src[j] == '\\' && q == '`' && j+1 < len(src) {
					j++
				} else if src[j] == '\n' && strings.IndexByte(st.multi, q) < 0 {
					break
				}
				j++
			}
			j = min(j, len(src))
			blank(i+1, j, 'x')
			i = min(j+1, len(src))
		default:
			i++
		}
	}
	return out
}

func ifElse(c bool, a, b int) int {
	if c {
		return a
	}
	return b
}

var (
	jsStatic = regexp.MustCompile("(?m)(?:^|[;}])[ \\t]*(import|export)\\b(\\s+type\\b(?:\\s*from\\b)?)?" +
		"(?:[\\w$\\s{},*]*?\\bfrom)?\\s*(['\"])(x*)['\"]")
	jsCall = regexp.MustCompile("(^|[^\\w$.])(?:require|import)\\s*\\(\\s*(['\"`])(x*)['\"`]\\s*[,)]")
	// jsTypePos matches what precedes an import( on its line when it is a type, not a call.
	jsTypePos = regexp.MustCompile(`(?:\btypeof|\bkeyof|\bextends|[:<|&])\s*$|^\s*(?:export\s+)?(?:declare\s+)?type\s+\w`)
)

func scanJS(s *scan) []Import {
	type hit struct{ off, end int }
	var hits []hit
	for _, m := range jsStatic.FindAllSubmatchIndex(s.masked, -1) {
		// m[4:6] is the optional "type" group, m[8:10] the specifier body.
		if m[4] >= 0 && !strings.Contains(string(s.masked[m[4]:m[5]]), "from") {
			continue // import type / export type: no runtime coupling
		}
		hits = append(hits, hit{m[8], m[9]})
	}
	var calls [][]int
	if mayCall(s.masked) {
		calls = jsCall.FindAllSubmatchIndex(s.masked, -1)
	}
	for _, m := range calls {
		// m[3] is where the keyword starts; m[4] the opening quote; m[6:7] the body.
		if s.masked[m[4]] == '`' && bytes.Contains(s.src[m[6]:m[7]], []byte("${")) {
			continue // computed specifier
		}
		ls := s.starts[s.lineAt(m[3])-1]
		if jsTypePos.Match(s.masked[ls:m[3]]) {
			continue // type-only reference
		}
		hits = append(hits, hit{m[6], m[7]})
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].off < hits[j].off })
	var out []Import
	for _, h := range hits {
		out = append(out, s.imp(s.lineAt(h.off), string(s.src[h.off:h.end])))
	}
	return out
}

// mayCall reports whether src has "require" or "import" followed by "(",
// which every jsCall match needs. Most files have none, and that regexp,
// with no literal prefix to search for, was the slowest part of the scan.
func mayCall(src []byte) bool {
	for _, kw := range []string{"require", "import"} {
		for rest := src; ; {
			i := bytes.Index(rest, []byte(kw))
			if i < 0 {
				break
			}
			rest = bytes.TrimLeft(rest[i+len(kw):], " \t\n\f\r\v")
			if len(rest) > 0 && rest[0] == '(' {
				return true
			}
		}
	}
	return false
}

var (
	goSpec  = regexp.MustCompile("^\\s*(?:[\\w.]+\\s+)?([\"`])(x*)[\"`]")
	goOne   = regexp.MustCompile("^\\s*import\\s+(?:[\\w.]+\\s+)?([\"`])(x*)[\"`]")
	goBlock = regexp.MustCompile("^\\s*import\\s*\\(")
)

func scanGo(s *scan) []Import {
	var out []Import
	masked := bytes.Split(s.masked, []byte("\n"))
	inBlock := false
	for i, ml := range masked {
		line := string(ml)
		off := s.starts[i]
		add := func(m []int, base int) {
			out = append(out, s.imp(i+1, string(s.src[off+base+m[4]:off+base+m[5]])))
		}
		if inBlock {
			if m := goSpec.FindStringSubmatchIndex(line); m != nil {
				add(m, 0)
			}
			if strings.Contains(line, ")") {
				inBlock = false
			}
			continue
		}
		if m := goOne.FindStringSubmatchIndex(line); m != nil {
			add(m, 0)
		} else if m := goBlock.FindStringIndex(line); m != nil {
			rest := line[m[1]:]
			if r := goSpec.FindStringSubmatchIndex(rest); r != nil {
				add(r, m[1])
			}
			inBlock = !strings.Contains(rest, ")")
		}
	}
	return out
}

var (
	pyImport = regexp.MustCompile(`^[ \t]*import[ \t]+([^\n;]+)`)
	pyName   = regexp.MustCompile(`^[\w.]+$`)
	pyFrom   = regexp.MustCompile(`^[ \t]*from[ \t]+(\.*[\w.]*)[ \t]+import\b`)
)

func scanPython(s *scan) []Import {
	var out []Import
	for i, ml := range bytes.Split(s.masked, []byte("\n")) {
		line := string(ml)
		if m := pyFrom.FindStringSubmatch(line); m != nil {
			out = append(out, s.imp(i+1, m[1]))
		} else if m := pyImport.FindStringSubmatch(line); m != nil {
			for _, part := range strings.Split(m[1], ",") {
				if f := strings.Fields(part); len(f) > 0 && pyName.MatchString(f[0]) {
					out = append(out, s.imp(i+1, f[0]))
				}
			}
		}
	}
	return out
}
