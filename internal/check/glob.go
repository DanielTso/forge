package check

import (
	"path"
	"strings"
)

// Match reports whether the slash-separated relative path rel matches pattern.
// A "**" segment matches zero or more whole path segments; "*" and "?" match
// within a single segment, as in path.Match.
func Match(pattern, rel string) bool {
	return matchSegments(strings.Split(pattern, "/"), strings.Split(rel, "/"))
}

func matchSegments(pat, rel []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			rest := pat[1:]
			for i := 0; i <= len(rel); i++ {
				if matchSegments(rest, rel[i:]) {
					return true
				}
			}
			return false
		}
		if len(rel) == 0 {
			return false
		}
		if ok, err := path.Match(pat[0], rel[0]); err != nil || !ok {
			return false
		}
		pat, rel = pat[1:], rel[1:]
	}
	return len(rel) == 0
}
