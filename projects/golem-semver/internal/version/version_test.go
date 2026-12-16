package version

import (
	"fmt"
	"testing"
)

func v(major, minor, patch int, name ...string) Version {
	out := Version{Major: major, Minor: minor, Patch: patch}
	if len(name) > 0 {
		out.Name = name[0]
	}
	return out
}

func vb(major, minor, patch int, name, build string) Version {
	return Version{Major: major, Minor: minor, Patch: patch, Name: name, Build: build}
}

func vp(major, minor, patch int, name, build, tagPrefix string) Version {
	return Version{Major: major, Minor: minor, Patch: patch, Name: name, Build: build, TagPrefix: tagPrefix}
}

func TestParseYAML(t *testing.T) {
	cases := []struct {
		text string
		want Version
	}{
		{"major: 0\nminor: 18\npatch: 2\nname: alpha\n", v(0, 18, 2, "alpha")},
		{"major: 1\nminor: 0\npatch: 0\n", v(1, 0, 0)},
		// Tolerates comments, blank lines and irregular whitespace.
		{"# release\n\n  major :  0 \nminor: 18\npatch: 2   # patch\nname:   alpha\n", v(0, 18, 2, "alpha")},
		// A non-empty line that isn't a key:value pair is ignored.
		{"major: 1\ngarbage-without-colon\nminor: 0\npatch: 0\n", v(1, 0, 0)},
		// An explicitly empty name is treated as "no prerelease".
		{"major: 2\nminor: 3\npatch: 4\nname:\n", v(2, 3, 4)},
		// Build metadata on a release version.
		{"major: 1\nminor: 2\npatch: 3\nbuild: abc123\n", vb(1, 2, 3, "", "abc123")},
		// Build metadata on a prerelease version.
		{"major: 1\nminor: 2\npatch: 3\nname: alpha\nbuild: 20240101.1\n", vb(1, 2, 3, "alpha", "20240101.1")},
		// Multi-segment build identifiers.
		{"major: 0\nminor: 1\npatch: 0\nbuild: ci.42.abc-def\n", vb(0, 1, 0, "", "ci.42.abc-def")},
		// An explicitly empty build is treated as "no build".
		{"major: 1\nminor: 0\npatch: 0\nbuild:\n", v(1, 0, 0)},
		// Tag prefix on a release version.
		{"major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\n", vp(0, 3, 1, "", "", "mytool/v")},
		// Tag prefix composes with a prerelease name and build metadata.
		{"major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\nname: alpha\nbuild: ci.1\n", vp(0, 3, 1, "alpha", "ci.1", "mytool/v")},
		// An explicitly empty tagPrefix is treated as "no prefix".
		{"major: 1\nminor: 0\npatch: 0\ntagPrefix:\n", v(1, 0, 0)},
	}
	for _, c := range cases {
		got, err := ParseYAML(c.text)
		if err != nil {
			t.Fatalf("ParseYAML(%q) unexpected error: %v", c.text, err)
		}
		if got != c.want {
			t.Errorf("ParseYAML(%q) = %+v, want %+v", c.text, got, c.want)
		}
	}
}

func TestParseYAMLErrors(t *testing.T) {
	cases := []struct {
		text   string
		errSub string
	}{
		{"minor: 1\npatch: 2\n", "missing required key: major"},
		{"major: x\nminor: 1\npatch: 2\n", "major must be a non-negative integer"},
		{"major: -1\nminor: 1\npatch: 2\n", "major must be a non-negative integer"},
		{"major: 1.0\nminor: 1\npatch: 2\n", "major must be a non-negative integer"},
		// All-digits but overflows int: passes the regex, fails strconv.Atoi.
		{"major: 99999999999999999999999\nminor: 1\npatch: 2\n", "major must be a non-negative integer"},
		// Invalid build metadata: empty segment.
		{"major: 1\nminor: 0\npatch: 0\nbuild: abc..def\n", "build metadata"},
		// Invalid build metadata: space character.
		{"major: 1\nminor: 0\npatch: 0\nbuild: abc def\n", "build metadata"},
		// Invalid build metadata: leading dot.
		{"major: 1\nminor: 0\npatch: 0\nbuild: .abc\n", "build metadata"},
	}
	for _, c := range cases {
		_, err := ParseYAML(c.text)
		if err == nil {
			t.Fatalf("ParseYAML(%q) expected error", c.text)
		}
		if !contains(err.Error(), c.errSub) {
			t.Errorf("ParseYAML(%q) error = %q, want substring %q", c.text, err.Error(), c.errSub)
		}
	}
}

func TestFormatYAML(t *testing.T) {
	if got := v(0, 18, 2, "alpha").FormatYAML(); got != "major: 0\nminor: 18\npatch: 2\nname: alpha\n" {
		t.Errorf("FormatYAML alpha = %q", got)
	}
	if got := v(1, 2, 3).FormatYAML(); got != "major: 1\nminor: 2\npatch: 3\n" {
		t.Errorf("FormatYAML release = %q", got)
	}
	// Build on a release version.
	if got := vb(1, 2, 3, "", "abc123").FormatYAML(); got != "major: 1\nminor: 2\npatch: 3\nbuild: abc123\n" {
		t.Errorf("FormatYAML release+build = %q", got)
	}
	// Build on a prerelease version (name before build).
	if got := vb(1, 2, 3, "alpha", "20240101.1").FormatYAML(); got != "major: 1\nminor: 2\npatch: 3\nname: alpha\nbuild: 20240101.1\n" {
		t.Errorf("FormatYAML prerelease+build = %q", got)
	}
	// Round-trips.
	text := "major: 0\nminor: 18\npatch: 2\nname: alpha\n"
	parsed, err := ParseYAML(text)
	if err != nil {
		t.Fatal(err)
	}
	if got := parsed.FormatYAML(); got != text {
		t.Errorf("round-trip = %q, want %q", got, text)
	}
	// Round-trip with build (release).
	textBuild := "major: 1\nminor: 2\npatch: 3\nbuild: ci.42\n"
	parsedBuild, err := ParseYAML(textBuild)
	if err != nil {
		t.Fatal(err)
	}
	if got := parsedBuild.FormatYAML(); got != textBuild {
		t.Errorf("round-trip release+build = %q, want %q", got, textBuild)
	}
	// Round-trip with build (prerelease).
	textPreBuild := "major: 1\nminor: 2\npatch: 3\nname: alpha\nbuild: ci.42\n"
	parsedPreBuild, err := ParseYAML(textPreBuild)
	if err != nil {
		t.Fatal(err)
	}
	if got := parsedPreBuild.FormatYAML(); got != textPreBuild {
		t.Errorf("round-trip prerelease+build = %q, want %q", got, textPreBuild)
	}
	// Tag prefix on a release version (tagPrefix after patch).
	if got := vp(0, 3, 1, "", "", "mytool/v").FormatYAML(); got != "major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\n" {
		t.Errorf("FormatYAML release+tagPrefix = %q", got)
	}
	// Tag prefix ordered before name and build.
	if got := vp(0, 3, 1, "alpha", "ci.1", "mytool/v").FormatYAML(); got != "major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\nname: alpha\nbuild: ci.1\n" {
		t.Errorf("FormatYAML tagPrefix+name+build = %q", got)
	}
	// Round-trip with tag prefix (preserved through conflict resolution).
	textPrefix := "major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\nname: alpha\nbuild: ci.1\n"
	parsedPrefix, err := ParseYAML(textPrefix)
	if err != nil {
		t.Fatal(err)
	}
	if got := parsedPrefix.FormatYAML(); got != textPrefix {
		t.Errorf("round-trip tagPrefix = %q, want %q", got, textPrefix)
	}
}

func TestTagPrefixFormatRoundTripMatrix(t *testing.T) {
	// Systematic {prefix} x {name set/unset} x {build set/unset} coverage for
	// FormatYAML and a ParseYAML->FormatYAML round-trip. A prefix ending in "/"
	// is included so any sanitisation (e.g. trimming a trailing slash) breaks the
	// verbatim round-trip. The prefix must be preserved exactly — never trimmed
	// or normalised — on every name/build shape, including build-without-name.
	prefixes := []string{"", "mytool/v", "svc/"}
	names := []string{"", "alpha"}
	builds := []string{"", "ci.1"}
	for _, prefix := range prefixes {
		for _, name := range names {
			for _, build := range builds {
				want := "major: 0\nminor: 3\npatch: 1\n"
				if prefix != "" {
					want += fmt.Sprintf("tagPrefix: %s\n", prefix)
				}
				if name != "" {
					want += fmt.Sprintf("name: %s\n", name)
				}
				if build != "" {
					want += fmt.Sprintf("build: %s\n", build)
				}
				label := fmt.Sprintf("prefix=%q name=%q build=%q", prefix, name, build)

				if got := vp(0, 3, 1, name, build, prefix).FormatYAML(); got != want {
					t.Errorf("%s: FormatYAML = %q, want %q", label, got, want)
				}

				parsed, err := ParseYAML(want)
				if err != nil {
					t.Fatalf("%s: ParseYAML(%q): %v", label, want, err)
				}
				if parsed.TagPrefix != prefix {
					t.Errorf("%s: ParseYAML TagPrefix = %q, want %q verbatim", label, parsed.TagPrefix, prefix)
				}
				if got := parsed.FormatYAML(); got != want {
					t.Errorf("%s: round-trip = %q, want %q", label, got, want)
				}
			}
		}
	}
}

func TestBumpFromTitle(t *testing.T) {
	cases := []struct {
		title string
		want  Bump
	}{
		{"feat: add thing", BumpMinor},
		{"feat(api): add endpoint", BumpMinor},
		{"fix: correct null check", BumpPatch},
		{"perf(core): speed up", BumpPatch},
		{"chore: bump deps", BumpPatch},
		{"docs: update readme", BumpPatch},
		{"feat!: drop legacy", BumpMajor},
		{"feat(api)!: drop legacy field", BumpMajor},
		{"fix!: breaking fix", BumpMajor},
		{"refactor: tidy up BREAKING CHANGE in body", BumpMajor},
		{"not a conventional commit", BumpPatch},
		{"", BumpPatch},
	}
	for _, c := range cases {
		if got := BumpFromTitle(c.title); got != c.want {
			t.Errorf("BumpFromTitle(%q) = %q, want %q", c.title, got, c.want)
		}
	}
}

func TestApplyBump(t *testing.T) {
	base := Version{Major: 1, Minor: 2, Patch: 3}
	if got := base.ApplyBump(BumpMajor); got != v(2, 0, 0) {
		t.Errorf("ApplyBump major = %+v", got)
	}
	if got := base.ApplyBump(BumpMinor); got != v(1, 3, 0) {
		t.Errorf("ApplyBump minor = %+v", got)
	}
	if got := base.ApplyBump(BumpPatch); got != v(1, 2, 4) {
		t.Errorf("ApplyBump patch = %+v", got)
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b Version
		want int
	}{
		{v(0, 18, 2), v(0, 18, 1), 1},
		{v(0, 18, 1), v(0, 19, 0), -1},
		{v(1, 0, 0), v(0, 9, 9), 1},
		{v(0, 18, 2), v(0, 18, 2, "alpha"), 1},
		{v(0, 18, 2, "alpha"), v(0, 18, 2), -1},
		{v(0, 18, 2, "alpha"), v(0, 18, 2, "alpha"), 0},
		{v(0, 18, 2, "alpha"), v(0, 18, 2, "beta"), -1},
		{v(0, 18, 2, "beta"), v(0, 18, 2, "alpha"), 1},
	}
	for _, c := range cases {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%+v, %+v) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestNumeric(t *testing.T) {
	if got := v(1, 2, 3, "alpha").Numeric(); got != v(1, 2, 3) {
		t.Errorf("Numeric() = %+v, want %+v", got, v(1, 2, 3))
	}
	// Numeric() must clear Build.
	if got := vb(1, 2, 3, "alpha", "ci.1").Numeric(); got != v(1, 2, 3) {
		t.Errorf("Numeric() with build = %+v, want %+v", got, v(1, 2, 3))
	}
	if got := vb(1, 2, 3, "", "ci.1").Numeric(); got != v(1, 2, 3) {
		t.Errorf("Numeric() release+build = %+v, want %+v", got, v(1, 2, 3))
	}
}

func TestApplyBumpClearsBuild(t *testing.T) {
	base := vb(1, 2, 3, "alpha", "ci.1")
	cases := []struct {
		bump Bump
		want Version
	}{
		{BumpMajor, v(2, 0, 0)},
		{BumpMinor, v(1, 3, 0)},
		{BumpPatch, v(1, 2, 4)},
	}
	for _, c := range cases {
		got := base.ApplyBump(c.bump)
		if got != c.want {
			t.Errorf("ApplyBump(%s) = %+v, want %+v", c.bump, got, c.want)
		}
	}
}

func TestCompareBuildAgnostic(t *testing.T) {
	// Build metadata must not affect precedence; two versions equal in M.m.p and
	// Name must compare as equal regardless of Build.
	a := vb(1, 2, 3, "", "build1")
	b := vb(1, 2, 3, "", "build2")
	if got := Compare(a, b); got != 0 {
		t.Errorf("Compare(build1, build2) = %d, want 0 (build is ignored)", got)
	}
	// Prerelease with different builds also equal in precedence.
	c := vb(1, 2, 3, "alpha", "ci.1")
	d := vb(1, 2, 3, "alpha", "ci.2")
	if got := Compare(c, d); got != 0 {
		t.Errorf("Compare(prerelease build1, prerelease build2) = %d, want 0", got)
	}
}

func TestCompareTagPrefixAgnostic(t *testing.T) {
	// Tag prefix is component-identity metadata and must not affect precedence;
	// two versions equal in M.m.p and Name compare as equal regardless of prefix.
	a := vp(1, 2, 3, "", "", "mytool/v")
	b := vp(1, 2, 3, "", "", "other/v")
	if got := Compare(a, b); got != 0 {
		t.Errorf("Compare(mytool/v, other/v) = %d, want 0 (tagPrefix is ignored)", got)
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
