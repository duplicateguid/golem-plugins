package conflict

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"udit.ca/golem-semver/internal/version"
)

// sampleChart is a realistic first-party Chart.yaml with a top-level
// version:/appVersion:, an indented nested dependencies[].version:, and other
// hand-authored fields.
var sampleChart = strings.Join([]string{
	"name: sample-service",
	"version: 0.51.0",
	"apiVersion: v2",
	"appVersion: 0.51.0",
	"maintainers:",
	"  - name: Maintainer",
	"    email: maintainer@example.com",
	"description: some chart",
	"dependencies:",
	"  - name: helm-common",
	"    version: 2.0.3",
	"    repository: https://charts.example.com/helm/",
	"",
}, "\n")

func TestChartFieldValue(t *testing.T) {
	if got := chartFieldValue(sampleChart, "version"); got != "0.51.0" {
		t.Errorf("version = %q", got)
	}
	if got := chartFieldValue(sampleChart, "appVersion"); got != "0.51.0" {
		t.Errorf("appVersion = %q", got)
	}
	if got := chartFieldValue(sampleChart, "name"); got != "sample-service" {
		t.Errorf("name = %q", got)
	}
	// Absent top-level field.
	if got := chartFieldValue(sampleChart, "kubeVersion"); got != "" {
		t.Errorf("kubeVersion = %q, want empty", got)
	}
	// Quoted + commented values are unwrapped/stripped.
	if got := chartFieldValue("appVersion: \"latest\" # pinned\n", "appVersion"); got != "latest" {
		t.Errorf("quoted appVersion = %q", got)
	}
	// A blank value is treated as absent.
	if got := chartFieldValue("name:\n", "name"); got != "" {
		t.Errorf("blank name = %q, want empty", got)
	}
	// A nested (indented) version: is not a top-level field.
	if got := chartFieldValue("dependencies:\n  - version: 2.0.3\n", "version"); got != "" {
		t.Errorf("nested version = %q, want empty", got)
	}
}

func TestReplaceChartField(t *testing.T) {
	updated := replaceChartField(sampleChart, "version", "0.52.0")
	if !regexp.MustCompile(`(?m)^version: 0\.52\.0$`).MatchString(updated) {
		t.Errorf("top-level version not replaced:\n%s", updated)
	}
	// Nested version: under dependencies must be untouched.
	if !regexp.MustCompile(`(?m)^ {4}version: 2\.0\.3$`).MatchString(updated) {
		t.Errorf("nested version was altered:\n%s", updated)
	}
	// A missing field is a no-op.
	if got := replaceChartField(sampleChart, "kubeVersion", ">=1.0.0"); got != sampleChart {
		t.Errorf("missing field mutated the text:\n%s", got)
	}
}

func TestMaskChartField(t *testing.T) {
	masked := maskChartField(sampleChart, "version")
	if !regexp.MustCompile(`(?m)^version: <masked>$`).MatchString(masked) {
		t.Errorf("version not masked:\n%s", masked)
	}
	if maskChartField(sampleChart, "kubeVersion") != sampleChart {
		t.Errorf("absent field mutated the text")
	}
}

func TestIsPureChartConflict(t *testing.T) {
	theirsVersionOnly := strings.Replace(sampleChart, "version: 0.51.0", "version: 0.52.0", 1)
	if !isPureChartConflict(sampleChart, theirsVersionOnly) {
		t.Error("version-only diff should be pure")
	}
	theirsAppToo := strings.Replace(theirsVersionOnly, "appVersion: 0.51.0", "appVersion: 0.52.0", 1)
	if !isPureChartConflict(sampleChart, theirsAppToo) {
		t.Error("version+appVersion diff should be pure")
	}
	theirsDesc := strings.Replace(sampleChart, "description: some chart", "description: a different description", 1)
	if isPureChartConflict(sampleChart, theirsDesc) {
		t.Error("description diff should be impure")
	}
	if !isPureChartConflict(sampleChart, sampleChart) {
		t.Error("identical sides should be pure")
	}
}

func TestSemverTripleRoundTrip(t *testing.T) {
	cases := []struct {
		text  string
		valid bool
	}{
		{"0.51.0", true},
		{"12.3.400", true},
		{"latest", false},
		{"0.51.0-alpha.1", false},
		{"0.51", false},
		{"", false},
	}
	for _, c := range cases {
		if got := isSemverTriple(c.text); got != c.valid {
			t.Errorf("isSemverTriple(%q) = %v, want %v", c.text, got, c.valid)
		}
	}
	parsed := parseSemverTriple("1.2.3")
	if parsed != (version.Version{Major: 1, Minor: 2, Patch: 3}) {
		t.Errorf("parseSemverTriple = %+v", parsed)
	}
	if got := formatSemverTriple(parsed); got != "1.2.3" {
		t.Errorf("formatSemverTriple = %q", got)
	}
}

func TestResolveChartFieldValue(t *testing.T) {
	// Prefers the proposed value; never regresses below the base.
	if got := resolveChartFieldValue("0.51.0", "0.52.0"); got != "0.52.0" {
		t.Errorf("higher PR = %q, want 0.52.0", got)
	}
	// Proposed <= master (both no prerelease) => master's next patch.
	if got := resolveChartFieldValue("0.51.0", "0.50.0"); got != "0.51.1" {
		t.Errorf("lower PR = %q, want 0.51.1", got)
	}
	// Equal values are left untouched (no spurious bump).
	if got := resolveChartFieldValue("0.51.0", "0.51.0"); got != "0.51.0" {
		t.Errorf("equal = %q, want 0.51.0", got)
	}
}

func TestResolveChartFilesPureVersionAndAppVersion(t *testing.T) {
	theirs := strings.Replace(sampleChart, "version: 0.51.0", "version: 0.52.0", 1)
	theirs = strings.Replace(theirs, "appVersion: 0.51.0", "appVersion: 0.52.0", 1)
	content, pure, err := ResolveChartFiles(sampleChart, theirs)
	if err != nil || !pure {
		t.Fatalf("pure=%v err=%v", pure, err)
	}
	for _, re := range []string{
		`(?m)^version: 0\.52\.0$`,
		`(?m)^appVersion: 0\.52\.0$`,
		`(?m)^name: sample-service$`, // everything else preserved
		`(?m)^ {4}version: 2\.0\.3$`, // nested dep untouched
	} {
		if !regexp.MustCompile(re).MatchString(content) {
			t.Errorf("missing %q in:\n%s", re, content)
		}
	}
}

func TestResolveChartFilesFallsForwardWhenPRDoesNotExceed(t *testing.T) {
	theirs := strings.Replace(sampleChart, "version: 0.51.0", "version: 0.40.0", 1)
	content, pure, err := ResolveChartFiles(sampleChart, theirs)
	if err != nil || !pure {
		t.Fatalf("pure=%v err=%v", pure, err)
	}
	if !regexp.MustCompile(`(?m)^version: 0\.51\.1$`).MatchString(content) {
		t.Errorf("version not fallen-forward to 0.51.1:\n%s", content)
	}
	// appVersion unchanged on both sides => untouched (no spurious bump).
	if !regexp.MustCompile(`(?m)^appVersion: 0\.51\.0$`).MatchString(content) {
		t.Errorf("appVersion spuriously changed:\n%s", content)
	}
}

func TestResolveChartFilesNonSemverAppVersionUntouchedWhenEqual(t *testing.T) {
	crds := strings.Replace(sampleChart, "appVersion: 0.51.0", "appVersion: latest", 1)
	theirs := strings.Replace(crds, "version: 0.51.0", "version: 0.52.0", 1)
	content, pure, err := ResolveChartFiles(crds, theirs)
	if err != nil || !pure {
		t.Fatalf("pure=%v err=%v", pure, err)
	}
	if !regexp.MustCompile(`(?m)^version: 0\.52\.0$`).MatchString(content) {
		t.Errorf("version not resolved:\n%s", content)
	}
	if !regexp.MustCompile(`(?m)^appVersion: latest$`).MatchString(content) {
		t.Errorf("static appVersion changed:\n%s", content)
	}
}

func TestResolveChartFilesAppVersionPurityMatrix(t *testing.T) {
	withApp := func(v string) string {
		return strings.Replace(sampleChart, "appVersion: 0.51.0", "appVersion: "+v, 1)
	}
	cases := []struct {
		desc       string
		ours, they string
		pure       bool
	}{
		{"equal non-SemVer stays pure and untouched", "latest", "latest", true},
		{"ours non-SemVer, theirs SemVer fails closed", "latest", "0.52.0", false},
		{"ours SemVer, theirs non-SemVer fails closed", "0.51.0", "latest", false},
		{"two differing non-SemVer values fail closed", "latest", "stable", false},
	}
	for _, c := range cases {
		content, pure, err := ResolveChartFiles(withApp(c.ours), withApp(c.they))
		if err != nil {
			t.Errorf("%s: unexpected err %v", c.desc, err)
			continue
		}
		if pure != c.pure {
			t.Errorf("%s: pure=%v, want %v", c.desc, pure, c.pure)
		}
		if c.pure {
			if !regexp.MustCompile(`(?m)^appVersion: ` + regexp.QuoteMeta(c.ours) + `$`).MatchString(content) {
				t.Errorf("%s: appVersion not preserved:\n%s", c.desc, content)
			}
		} else if content != "" {
			t.Errorf("%s: impure must yield empty content, got:\n%s", c.desc, content)
		}
	}
}

func TestResolveChartFilesImpureOnOtherFieldDiff(t *testing.T) {
	theirs := strings.Replace(sampleChart, "version: 0.51.0", "version: 0.52.0", 1)
	theirs = strings.Replace(theirs, "description: some chart", "description: changed", 1)
	content, pure, err := ResolveChartFiles(sampleChart, theirs)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if pure || content != "" {
		t.Errorf("expected impure/empty, got pure=%v content=%q", pure, content)
	}
}

func TestResolveChartFilesHardFailsOnMissingOrInvalidVersion(t *testing.T) {
	oursBlank := strings.Replace(sampleChart, "version: 0.51.0", "version:", 1)
	theirsBumped := strings.Replace(sampleChart, "version: 0.51.0", "version: 0.52.0", 1)
	if _, _, err := ResolveChartFiles(oursBlank, theirsBumped); !errors.Is(err, ErrChartVersionInvalid) {
		t.Errorf("blank version err = %v, want ErrChartVersionInvalid", err)
	}
	theirsInvalid := strings.Replace(sampleChart, "version: 0.51.0", "version: not-semver", 1)
	if _, _, err := ResolveChartFiles(sampleChart, theirsInvalid); !errors.Is(err, ErrChartVersionInvalid) {
		t.Errorf("invalid version err = %v, want ErrChartVersionInvalid", err)
	}
}

func TestResolveChartFilesUntouchedWhenSidesAgree(t *testing.T) {
	content, pure, err := ResolveChartFiles(sampleChart, sampleChart)
	if err != nil || !pure {
		t.Fatalf("pure=%v err=%v", pure, err)
	}
	if content != sampleChart {
		t.Errorf("identical sides must round-trip byte-for-byte:\n%s", content)
	}
}
