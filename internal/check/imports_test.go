package check

import (
	"reflect"
	"testing"
)

func specs(t *testing.T, lang, src string) []Import {
	t.Helper()
	got := ParseImports(lang, []byte(src))
	for i := range got {
		got[i].Text = ""
	}
	return got
}

func TestLangOf(t *testing.T) {
	cases := map[string]string{
		"a.ts": "js", "a.tsx": "js", "a.js": "js", "a.jsx": "js", "a.mjs": "js", "a.cjs": "js",
		"a.mts": "js", "a.cts": "js", "dir/main.go": "go", "x/y.py": "python",
		"a.md": "", "Makefile": "", "a.d.ts.map": "",
	}
	for in, want := range cases {
		if got := LangOf(in); got != want {
			t.Errorf("LangOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseImportsJS(t *testing.T) {
	cases := []struct {
		name, src string
		want      []Import
	}{
		{"from", "import a from './a'\nimport {b} from \"../b\"\n", []Import{{Line: 1, Spec: "./a"}, {Line: 2, Spec: "../b"}}},
		{"side effect", "import './style.css'\n", []Import{{Line: 1, Spec: "./style.css"}}},
		{"export from", "export * from './a'\nexport { x } from './b'\nexport * as ns from './c'\n",
			[]Import{{Line: 1, Spec: "./a"}, {Line: 2, Spec: "./b"}, {Line: 3, Spec: "./c"}}},
		{"require and dynamic", "const a = require('./a')\nconst b = await import(\"./b\")\n",
			[]Import{{Line: 1, Spec: "./a"}, {Line: 2, Spec: "./b"}}},
		{"multi-line", "import {\n  a,\n  b,\n} from '@/lib/x'\n", []Import{{Line: 4, Spec: "@/lib/x"}}},
		{"import type skipped", "import type { X } from \"a\"\nexport type { Y } from 'b'\nimport c from 'c'\n", []Import{{Line: 3, Spec: "c"}}},
		{"default named type", "import type from 'x'\n", []Import{{Line: 1, Spec: "x"}}},
		{"line comment", "// import a from './a'\nimport b from './b' // import c from './c'\n", []Import{{Line: 2, Spec: "./b"}}},
		{"block comment", "/*\nimport a from './a'\nrequire('./z')\n*/\nimport b from './b'\n", []Import{{Line: 5, Spec: "./b"}}},
		{"in string", "const s = \"import a from './a'\"\nconst t = \"require('./t')\"\nconst u = `import('./u')`\n", nil},
		{"template with expr skipped", "const m = await import(`./x/${n}`)\n", nil},
		{"jsx apostrophe", "const x = <p>don't</p>\nimport a from './a'\n", []Import{{Line: 2, Spec: "./a"}}},
		{"member and $ calls", "obj.require('./o')\n$import('./d')\nfoo_require('./f')\n", nil},
		{"type-only import()", "type A = typeof import('./ty')\ntype X = import('./x').Y\nlet v: import('./v').V\n", nil},
		{"real calls kept", "const m = await import('./real')\nconst r = require('./real')\nconst t: T = await import('./t')\n",
			[]Import{{Line: 1, Spec: "./real"}, {Line: 2, Spec: "./real"}, {Line: 3, Spec: "./t"}}},
		{"call starts line after type", "type A = string\nrequire('./a')\n", []Import{{Line: 2, Spec: "./a"}}},
		{"call starts line after colon", "case 'a':\nrequire('./b')\n", []Import{{Line: 2, Spec: "./b"}}},
		{"call at file start", "require('dotenv').config()\n", []Import{{Line: 1, Spec: "dotenv"}}},
		{"space before paren", "import x from './x'\nconst a = require \n ('./a')\n", []Import{{Line: 1, Spec: "./x"}, {Line: 3, Spec: "./a"}}},
		{"not an import", "const important = 1\nexport const from_x = 2\n", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := specs(t, "js", c.src); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestParseImportsGo(t *testing.T) {
	src := "package x\n\nimport \"fmt\"\nimport al \"a/b\"\n\nimport (\n\t\"os\"\n\t// \"commented\"\n\tfoo \"c/d\"\n\t_ \"e/f\"\n\t. \"g/h\"\n)\n\nvar s = \"import \\\"nope\\\"\"\n"
	want := []Import{
		{Line: 3, Spec: "fmt"}, {Line: 4, Spec: "a/b"}, {Line: 7, Spec: "os"},
		{Line: 9, Spec: "c/d"}, {Line: 10, Spec: "e/f"}, {Line: 11, Spec: "g/h"},
	}
	if got := specs(t, "go", src); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := specs(t, "go", "/*\nimport \"x\"\n*/\nimport \"y\"\n"); !reflect.DeepEqual(got, []Import{{Line: 4, Spec: "y"}}) {
		t.Errorf("block comment: got %+v", got)
	}
}

func TestParseImportsPython(t *testing.T) {
	cases := []struct {
		name, src string
		want      []Import
	}{
		{"import", "import a.b\nimport c.d as e\nimport f, g as h\n",
			[]Import{{Line: 1, Spec: "a.b"}, {Line: 2, Spec: "c.d"}, {Line: 3, Spec: "f"}, {Line: 3, Spec: "g"}}},
		{"from", "from a.b import c\nfrom x import (\n    y,\n)\n", []Import{{Line: 1, Spec: "a.b"}, {Line: 2, Spec: "x"}}},
		{"relative", "from .x import y\nfrom ..shared import x\nfrom .. import y\nfrom . import z\n",
			[]Import{{Line: 1, Spec: ".x"}, {Line: 2, Spec: "..shared"}, {Line: 3, Spec: ".."}, {Line: 4, Spec: "."}}},
		{"comment", "# import a\nimport b  # import c\n", []Import{{Line: 2, Spec: "b"}}},
		{"docstring", "\"\"\"\nimport a\nfrom b import c\n\"\"\"\nimport d\n", []Import{{Line: 5, Spec: "d"}}},
		{"string", "s = 'import a'\nt = \"from a import b\"\n", nil},
		{"indented", "def f():\n    import lazy\n", []Import{{Line: 2, Spec: "lazy"}}},
		{"continuation", "import a, \\\n    b\n", []Import{{Line: 1, Spec: "a"}}},
		{"not import", "importer = 1\n", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := specs(t, "python", c.src); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestParseImportsText(t *testing.T) {
	got := ParseImports("js", []byte("import {\r\n  a,\r\n} from './x'  \r\n"))
	if len(got) != 1 || got[0].Text != "} from './x'" || got[0].Line != 3 {
		t.Errorf("got %+v", got)
	}
	if got := ParseImports("", []byte("import a")); got != nil {
		t.Errorf("unknown lang: %+v", got)
	}
}
