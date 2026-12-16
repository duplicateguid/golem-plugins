package manifest

import "strings"

// MatchGlob reports whether repository-relative path p matches the glob pattern.
//
// The matcher is intentionally small and dependency-free. It supports:
//
//   - "*"  matches any run of characters within a single path segment
//     (it does not cross "/").
//   - "**" matches any number of characters including "/", so it spans
//     multiple path segments.
//   - "?"  matches exactly one non-separator character.
//
// All other characters match literally. Matching is anchored at both ends: the
// whole path must be consumed by the whole pattern. Paths and patterns are
// compared using forward slashes.
func MatchGlob(pattern, p string) bool {
	return matchSegment(pattern, p)
}

// matchSegment implements the anchored recursive glob match. It is written as a
// small state machine over the two strings to keep cognitive complexity low.
func matchSegment(pattern, s string) bool {
	for len(pattern) > 0 {
		switch pattern[0] {
		case '*':
			return matchStar(pattern, s)
		case '?':
			if len(s) == 0 || s[0] == '/' {
				return false
			}
			pattern, s = pattern[1:], s[1:]
		default:
			if len(s) == 0 || s[0] != pattern[0] {
				return false
			}
			pattern, s = pattern[1:], s[1:]
		}
	}
	return len(s) == 0
}

// matchStar handles a "*" or "**" at the head of pattern, delegating the
// remainder back to matchSegment for each candidate split of s.
func matchStar(pattern, s string) bool {
	doubleStar := strings.HasPrefix(pattern, "**")
	if doubleStar {
		pattern = strings.TrimPrefix(pattern, "**")
	} else {
		pattern = pattern[1:]
	}
	// A trailing "**" matches the entire remainder, separators included.
	if doubleStar && pattern == "" {
		return true
	}
	for i := 0; ; i++ {
		if matchSegment(pattern, s[i:]) {
			return true
		}
		if i >= len(s) {
			return false
		}
		// A single "*" must not consume a path separator.
		if !doubleStar && s[i] == '/' {
			return false
		}
	}
}
