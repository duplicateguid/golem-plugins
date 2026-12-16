// Package version models the repository version.yaml document and the
// deterministic SemVer arithmetic performed on it: line-based parsing,
// canonical formatting, conventional-commit bump derivation, numeric bumping,
// SemVer precedence comparison (including prerelease ordering), and support for
// SemVer 2.0.0 build metadata in version.yaml.
//
// All of it is deterministic, so the same inputs always yield the same version
// without any judgement call by a person or a model.
package version

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"udit.ca/golem-semver/internal/semvermeta"
)

// Bump is the magnitude of a SemVer version increment.
type Bump string

const (
	// BumpMajor increments the major component and resets minor/patch.
	BumpMajor Bump = "major"
	// BumpMinor increments the minor component and resets patch.
	BumpMinor Bump = "minor"
	// BumpPatch increments the patch component.
	BumpPatch Bump = "patch"
)

// Version is a parsed version.yaml document. Name is the optional prerelease
// label; an empty Name denotes a final release. Build is the optional SemVer
// 2.0.0 build-metadata string; it does not affect version precedence. TagPrefix
// is the optional per-component git-tag namespace (e.g. "mytool/v"); like Build
// it is metadata that never affects version precedence.
type Version struct {
	Major     int
	Minor     int
	Patch     int
	Name      string
	Build     string
	TagPrefix string
}

// numericKeys are the required integer components, in canonical order.
var numericKeys = []string{"major", "minor", "patch"}

var (
	// keyValueRe matches a flat `key: value` YAML line (comments already stripped).
	keyValueRe = regexp.MustCompile(`^([a-zA-Z]+)\s*:\s*(.*)$`)
	// digitsRe matches a non-negative integer with no sign or fractional part.
	digitsRe = regexp.MustCompile(`^\d+$`)
	// breakingRe matches a BREAKING CHANGE / BREAKING-CHANGE token anywhere in a title.
	breakingRe = regexp.MustCompile(`\bBREAKING[ -]CHANGE\b`)
	// conventionalRe matches the `type(scope)!:` prefix of a conventional commit.
	conventionalRe = regexp.MustCompile(`^([a-zA-Z]+)(?:\(([^)]*)\))?(!)?:`)
)

// minorTypes are the conventional-commit types that imply a minor bump.
// Everything else defaults to patch; a breaking marker overrides to major.
var minorTypes = map[string]bool{"feat": true}

// ParseYAML parses a version.yaml document.
//
// Parsing is intentionally line-based (no YAML dependency): blank lines and
// `#` comments are ignored, surrounding whitespace is tolerated, and only the
// known keys are read. major/minor/patch are required non-negative integers;
// name is optional and empty/absent means "no prerelease".
func ParseYAML(text string) (Version, error) {
	fields := parseYAMLFields(text)

	var v Version
	if err := parseNumericFields(fields, &v); err != nil {
		return Version{}, err
	}
	v.Name = fields["name"]
	v.TagPrefix = fields["tagprefix"]
	build, err := parseBuildMetadata(fields["build"])
	if err != nil {
		return Version{}, err
	}
	v.Build = build
	return v, nil
}

func parseYAMLFields(text string) map[string]string {
	fields := map[string]string{}
	for _, rawLine := range strings.Split(text, "\n") {
		line := rawLine
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		m := keyValueRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		fields[strings.ToLower(m[1])] = strings.TrimSpace(m[2])
	}
	return fields
}

func parseNumericFields(fields map[string]string, v *Version) error {
	nums := []*int{&v.Major, &v.Minor, &v.Patch}
	for i, key := range numericKeys {
		value, ok := fields[key]
		if !ok || value == "" {
			return fmt.Errorf("version.yaml is missing required key: %s", key)
		}
		if !digitsRe.MatchString(value) {
			return fmt.Errorf("version.yaml key %s must be a non-negative integer, got: %s", key, value)
		}
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("version.yaml key %s must be a non-negative integer, got: %s", key, value)
		}
		*nums[i] = n
	}
	return nil
}

func parseBuildMetadata(build string) (string, error) {
	if build == "" {
		return "", nil
	}
	if !semvermeta.IsValidBuild(build) {
		return "", fmt.Errorf("version.yaml build metadata %q is invalid: must be dot-separated [0-9A-Za-z-]+ identifiers", build)
	}
	return build, nil
}

// FormatYAML renders a Version back into canonical version.yaml text: keys in
// major, minor, patch order, then tagPrefix when a git-tag namespace is set,
// then name only when a prerelease label is present, and build only when build
// metadata is present; trailing newline.
func (v Version) FormatYAML() string {
	out := fmt.Sprintf("major: %d\nminor: %d\npatch: %d\n", v.Major, v.Minor, v.Patch)
	if v.TagPrefix != "" {
		out += fmt.Sprintf("tagPrefix: %s\n", v.TagPrefix)
	}
	if v.Name != "" {
		out += fmt.Sprintf("name: %s\n", v.Name)
	}
	if v.Build != "" {
		out += fmt.Sprintf("build: %s\n", v.Build)
	}
	return out
}

// Numeric returns v stripped of any prerelease label.
func (v Version) Numeric() Version {
	return Version{Major: v.Major, Minor: v.Minor, Patch: v.Patch}
}

// ApplyBump applies a bump magnitude to the numeric components, resetting lower
// components and clearing any prerelease label.
func (v Version) ApplyBump(b Bump) Version {
	switch b {
	case BumpMajor:
		return Version{Major: v.Major + 1}
	case BumpMinor:
		return Version{Major: v.Major, Minor: v.Minor + 1}
	default:
		return Version{Major: v.Major, Minor: v.Minor, Patch: v.Patch + 1}
	}
}

// BumpFromTitle derives the SemVer bump magnitude implied by a PR's
// conventional-commit title. A breaking-change marker (`!` before the colon or a
// BREAKING CHANGE token) maps to major; a `feat` type maps to minor; every other
// recognised type, and any non-conventional title, maps to patch.
func BumpFromTitle(title string) Bump {
	if breakingRe.MatchString(title) {
		return BumpMajor
	}
	m := conventionalRe.FindStringSubmatch(strings.TrimSpace(title))
	if m == nil {
		return BumpPatch
	}
	if m[3] == "!" {
		return BumpMajor
	}
	if minorTypes[strings.ToLower(m[1])] {
		return BumpMinor
	}
	return BumpPatch
}

// Compare orders two versions by SemVer precedence. Numeric components are
// compared first; when equal, a final release outranks a prerelease
// (1.0.0 > 1.0.0-alpha) and two prereleases are compared lexically by label.
// It returns -1 if a < b, 0 if equal, +1 if a > b.
func Compare(a, b Version) int {
	for _, pair := range [][2]int{{a.Major, b.Major}, {a.Minor, b.Minor}, {a.Patch, b.Patch}} {
		if pair[0] != pair[1] {
			if pair[0] < pair[1] {
				return -1
			}
			return 1
		}
	}
	if a.Name == b.Name {
		return 0
	}
	if a.Name == "" {
		return 1
	}
	if b.Name == "" {
		return -1
	}
	if a.Name < b.Name {
		return -1
	}
	return 1
}
