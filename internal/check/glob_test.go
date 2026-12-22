package check

import "testing"

func TestMatch(t *testing.T) {
	cases := []struct {
		pat, rel string
		want     bool
	}{
		{"**/logic.ts", "src/modules/trips/logic.ts", true},
		{"**/logic.ts", "logic.ts", true},
		{"src/modules/*", "src/modules/trips", true},
		{"src/modules/*", "src/modules/trips/ui.tsx", false},
		{"src/db/**", "src/db/schema/users.ts", true},
		{"src/db/**", "src/dbx/a.ts", false},
		{"**/node_modules/**", "web/node_modules/x/y.js", true},
		{"**/node_modules/**", "node_modules/x.js", true},
		{"**", "a/b/c", true},
		{"**/*.pb.go", "api/v1/x.pb.go", true},
		{"**/*.pb.go", "api/v1/x.go", false},
		{"**/*.generated.*", "a/b.generated.ts", true},
		{"a/**/b", "a/b", true},
		{"a/**/b", "a/x/y/b", true},
		{"a/**/b", "a/x/y/c", false},
		{"src/?.ts", "src/a.ts", true},
		{"src/?.ts", "src/ab.ts", false},
		{"src/modules/*", "src/modules", false},
		{"src/db/**", "src/db", true},
	}
	for _, c := range cases {
		if got := Match(c.pat, c.rel); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.pat, c.rel, got, c.want)
		}
	}
}
