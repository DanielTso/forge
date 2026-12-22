package check

import (
	"fmt"
	"strings"
)

// Format renders v as the message Claude reads: what is wrong, where, how to
// fix it and one line on why the rule exists. A rule with no line (size) has no line row.
func Format(v Violation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "forge check: %s %s", v.File, v.Problem)
	if v.Line > 0 {
		fmt.Fprintf(&b, "\n  line %d: %s", v.Line, v.Text)
	}
	fmt.Fprintf(&b, "\n  fix: %s\n  why: %s", v.Fix, v.Why)
	return b.String()
}
