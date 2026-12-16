// Package semver parses and compares the version strings used by the version
// sources the release resolver understands. It is deliberately dependency-free
// and repository-agnostic: it recognises the two common version-file shapes — a
// SemVer scalar (`version: X.Y.Z`, as in a project version.yaml or a Helm
// Chart.yaml) and split integer fields (`major:`/`minor:`/`patch:`, as in a
// root version.yaml) — and applies Semantic Versioning 2.0.0 precedence,
// including pre-release ordering.
// Build metadata (the `+<build>` suffix defined in SemVer §10) is captured and
// preserved in [Version.Build] but is ignored when comparing versions.
package semver

import (
	"fmt"
	"strconv"
	"strings"

	"udit.ca/golem-semver/internal/semvermeta"
)

// Version is a parsed Semantic Version. Build metadata (per SemVer §10) is
// stored in Build but ignored for ordering; Pre holds the raw pre-release
// string (empty when absent).
type Version struct {
	Major int
	Minor int
	Patch int
	Pre   string
	Build string
}

// versionFile is the union of the recognised version-file shapes. The scalar
// form (Version) takes precedence over the split integer form when both are
// present.
type versionFile struct {
	Version string `yaml:"version"`
	Major   *int   `yaml:"major"`
	Minor   *int   `yaml:"minor"`
	Patch   *int   `yaml:"patch"`
	Build   string `yaml:"build"`
}

// Parse parses a SemVer string of the form [v]MAJOR.MINOR.PATCH[-prerelease]
// [+build]. Leading/trailing whitespace and a leading "v" are tolerated. Build
// metadata is validated per the SemVer §10 BNF (dot-separated non-empty
// identifiers matching [0-9A-Za-z-]+) and stored in [Version.Build].
func Parse(s string) (Version, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return Version{}, fmt.Errorf("empty version string")
	}
	raw = strings.TrimPrefix(raw, "v")
	var build string
	if i := strings.IndexByte(raw, '+'); i >= 0 {
		build = raw[i+1:]
		raw = raw[:i]
		if err := validateBuild(build, s); err != nil {
			return Version{}, err
		}
	}
	core := raw
	var pre string
	if i := strings.IndexByte(raw, '-'); i >= 0 {
		core, pre = raw[:i], raw[i+1:]
		if strings.Trim(pre, ".") == "" {
			return Version{}, fmt.Errorf("invalid version %q: empty pre-release", s)
		}
	}
	v, err := parseCore(core, pre, s)
	if err != nil {
		return Version{}, err
	}
	v.Build = build
	return v, nil
}

// parseCore parses the dotted MAJOR.MINOR.PATCH core plus an optional
// pre-release, returning a descriptive error tied to the original input.
func parseCore(core, pre, original string) (Version, error) {
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("invalid version %q: want MAJOR.MINOR.PATCH", original)
	}
	nums := make([]int, 3)
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return Version{}, fmt.Errorf("invalid version %q: non-numeric component %q", original, p)
		}
		nums[i] = n
	}
	return Version{Major: nums[0], Minor: nums[1], Patch: nums[2], Pre: pre}, nil
}

// validateBuild verifies that build is a valid SemVer §10 build-metadata
// string: one or more dot-separated non-empty identifiers, each matching
// [0-9A-Za-z-]+. original is the full input string used in error messages.
func validateBuild(build, original string) error {
	if build == "" {
		return fmt.Errorf("invalid version %q: empty build metadata", original)
	}
	if !semvermeta.IsValidBuild(build) {
		return fmt.Errorf("invalid version %q: build metadata must be dot-separated [0-9A-Za-z-]+ identifiers", original)
	}
	return nil
}

// ParseFile extracts a [Version] from the YAML content of a version file,
// accepting either a `version:` scalar or split `major:`/`minor:`/`patch:`
// integer fields. The unmarshal function is injected so the package stays
// dependency-free; callers pass a YAML unmarshaller.
func ParseFile(content []byte, unmarshal func([]byte, any) error) (Version, error) {
	var vf versionFile
	if err := unmarshal(content, &vf); err != nil {
		return Version{}, fmt.Errorf("parse version file: %w", err)
	}
	if strings.TrimSpace(vf.Version) != "" {
		return Parse(vf.Version)
	}
	if vf.Major != nil || vf.Minor != nil || vf.Patch != nil {
		v := Version{Major: deref(vf.Major), Minor: deref(vf.Minor), Patch: deref(vf.Patch)}
		if vf.Build != "" {
			if err := validateBuild(vf.Build, vf.Build); err != nil {
				return Version{}, err
			}
			v.Build = vf.Build
		}
		return v, nil
	}
	return Version{}, fmt.Errorf("no version found: expected a 'version' scalar or 'major'/'minor'/'patch' fields")
}

// deref returns *p or zero when p is nil.
func deref(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// Compare returns -1, 0 or +1 as a orders before, equal to, or after b, using
// SemVer 2.0.0 precedence (build metadata ignored; a version with a pre-release
// has lower precedence than the same version without one).
func Compare(a, b Version) int {
	if c := cmpInt(a.Major, b.Major); c != 0 {
		return c
	}
	if c := cmpInt(a.Minor, b.Minor); c != 0 {
		return c
	}
	if c := cmpInt(a.Patch, b.Patch); c != 0 {
		return c
	}
	return comparePre(a.Pre, b.Pre)
}

// comparePre orders two pre-release strings per SemVer §11.4. An empty
// pre-release outranks a non-empty one.
func comparePre(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1
	}
	if b == "" {
		return -1
	}
	return comparePreIdents(strings.Split(a, "."), strings.Split(b, "."))
}

// comparePreIdents compares dot-separated pre-release identifier lists.
func comparePreIdents(as, bs []string) int {
	for i := 0; i < len(as) && i < len(bs); i++ {
		if c := comparePreIdent(as[i], bs[i]); c != 0 {
			return c
		}
	}
	return cmpInt(len(as), len(bs))
}

// comparePreIdent compares a single pair of pre-release identifiers: numeric
// identifiers compare numerically and rank below alphanumeric ones.
func comparePreIdent(a, b string) int {
	an, aErr := strconv.Atoi(a)
	bn, bErr := strconv.Atoi(b)
	switch {
	case aErr == nil && bErr == nil:
		return cmpInt(an, bn)
	case aErr == nil:
		return -1 // numeric < alphanumeric
	case bErr == nil:
		return 1
	default:
		return strings.Compare(a, b)
	}
}

// cmpInt returns the sign of a-b.
func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// String renders the version back to canonical SemVer form:
// MAJOR.MINOR.PATCH[-pre][+build].
func (v Version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Pre != "" {
		s += "-" + v.Pre
	}
	if v.Build != "" {
		s += "+" + v.Build
	}
	return s
}
