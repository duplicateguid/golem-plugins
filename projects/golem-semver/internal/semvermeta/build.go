// Package semvermeta contains shared validation for SemVer metadata fields.
package semvermeta

import "strings"

// IsValidBuild reports whether build is a valid SemVer 2.0.0 build-metadata
// string: one or more dot-separated non-empty identifiers, each matching
// [0-9A-Za-z-]+.
func IsValidBuild(build string) bool {
	if build == "" {
		return false
	}
	for _, id := range strings.Split(build, ".") {
		if id == "" || !isBuildIdentifier(id) {
			return false
		}
	}
	return true
}

// IsValidPrerelease reports whether pre is a valid SemVer 2.0.0 pre-release
// string: one or more dot-separated non-empty identifiers, each matching
// [0-9A-Za-z-]+, where a purely numeric identifier must not carry a leading
// zero (so "1" and "0" are valid but "01" is not). It is stricter than
// [IsValidBuild] precisely by that leading-zero rule, matching the SemVer §9
// pre-release grammar versus the §10 build-metadata grammar.
func IsValidPrerelease(pre string) bool {
	if pre == "" {
		return false
	}
	for _, id := range strings.Split(pre, ".") {
		if !isPrereleaseIdentifier(id) {
			return false
		}
	}
	return true
}

// isPrereleaseIdentifier reports whether a single dot-separated component is a
// valid SemVer pre-release identifier: non-empty, drawn from [0-9A-Za-z-], and
// (when purely numeric) free of a leading zero.
func isPrereleaseIdentifier(id string) bool {
	if id == "" || !isBuildIdentifier(id) {
		return false
	}
	if isNumericIdentifier(id) && len(id) > 1 && id[0] == '0' {
		return false
	}
	return true
}

// isNumericIdentifier reports whether id consists solely of ASCII digits.
func isNumericIdentifier(id string) bool {
	for _, c := range id {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func isBuildIdentifier(id string) bool {
	for _, c := range id {
		if !isBuildChar(c) {
			return false
		}
	}
	return true
}

func isBuildChar(c rune) bool {
	return (c >= '0' && c <= '9') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= 'a' && c <= 'z') ||
		c == '-'
}
