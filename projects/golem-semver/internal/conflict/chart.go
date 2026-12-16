package conflict

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"udit.ca/golem-semver/internal/version"
)

// chartVersionFields are the top-level Chart.yaml scalar fields that carry an
// independent version ledger and may therefore be resolved automatically.
var chartVersionFields = []string{"version", "appVersion"}

// semverTripleRe matches a strict X.Y.Z SemVer triple (no prerelease/build
// suffix), deliberately as strict as version.yaml's numeric keys.
var semverTripleRe = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)

// ErrChartVersionInvalid is returned when a pure Chart.yaml conflict is missing
// a valid top-level version: field on either side. The resolver never guesses a
// chart's version, so this fails closed exactly like an unparseable version.yaml.
var ErrChartVersionInvalid = errors.New(
	"chart is missing a valid top-level version: field on one or both sides")

// ResolveChartFiles resolves a first-party chart's Chart.yaml rebase conflict. A
// chart carries its own version ledger, so a conflict on it has a deterministic
// answer just as one on version.yaml does.
//
// Unlike version.yaml (a small, fully-owned file that is re-rendered wholesale), a
// Chart.yaml carries many unrelated hand-authored fields (name, maintainers,
// description, dependencies, ...) that must never be rewritten or reformatted.
// This resolver is therefore surgical: master's ("ours") full document is kept
// byte-for-byte as the base, and ONLY the top-level version: (the chart's own
// independent ledger) and, when present, appVersion: (the chart's synced runtime
// baseline) scalar lines are replaced with their resolved values.
//
// It fails closed (pure=false, err=nil) when the conflict is not purely a
// version-line conflict: if any other top-level field differs, that is a
// substantive edit with no deterministic rule, so the caller must defer to the
// agent/a human. version: is required; when identical on both sides it is left
// unchanged, otherwise it is resolved as a release cut ([ResolveVersion] with no
// prerelease label), honouring the PR's own number and never regressing below
// master. appVersion: gets the same equal-value guard; when it differs and both
// sides are valid SemVer it is resolved the same deterministic-max way; when it
// differs and either side is not valid SemVer (e.g. a static appVersion: latest)
// there is no deterministic max, so it too fails closed (pure=false).
//
// A malformed/missing version: field is a hard failure ([ErrChartVersionInvalid]).
func ResolveChartFiles(oursText, theirsText string) (content string, pure bool, err error) {
	if !isPureChartConflict(oursText, theirsText) {
		return "", false, nil
	}

	oursVersion := chartFieldValue(oursText, "version")
	theirsVersion := chartFieldValue(theirsText, "version")
	if !isSemverTriple(oursVersion) || !isSemverTriple(theirsVersion) {
		return "", false, ErrChartVersionInvalid
	}
	resolved := replaceChartField(oursText, "version", resolveChartFieldValue(oursVersion, theirsVersion))

	oursApp := chartFieldValue(oursText, "appVersion")
	theirsApp := chartFieldValue(theirsText, "appVersion")
	if oursApp != theirsApp {
		if !isSemverTriple(oursApp) || !isSemverTriple(theirsApp) {
			// appVersion differs but at least one side is not SemVer (e.g. a
			// CRD-only chart's static appVersion: latest): there is no
			// deterministic max to compute, and silently keeping "ours" would
			// drop the other side's edit. Fail closed instead of guessing.
			return "", false, nil
		}
		resolved = replaceChartField(resolved, "appVersion", resolveChartFieldValue(oursApp, theirsApp))
	}

	return resolved, true, nil
}

// resolveChartFieldValue resolves a single Chart.yaml SemVer field's two
// conflicting values. A no-op (returns oursValue) when the two sides already
// agree — that field is not part of the conflict, so it must not be bumped just
// because a resolution was invoked. Otherwise it defers to [ResolveVersion] with
// no prerelease label on either side, i.e. release-cut semantics: honour the
// PR's number, never regress below master. Both inputs must already be valid
// SemVer triples (the caller guarantees this).
func resolveChartFieldValue(oursValue, theirsValue string) string {
	if oursValue == theirsValue {
		return oursValue
	}
	return formatSemverTriple(ResolveVersion(parseSemverTriple(oursValue), parseSemverTriple(theirsValue)))
}

// chartFieldValue reads a top-level (column-zero) scalar field from Chart.yaml
// text, e.g. version: or appVersion:. Trailing # comments and surrounding quotes
// are stripped. Anchoring to the start of a line distinguishes the chart's own
// version:/appVersion: from an unrelated nested version: (always indented) inside
// e.g. a dependencies: list entry. Returns "" when the field is absent or blank.
func chartFieldValue(text, key string) string {
	re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(key) + `:[ \t]*(.*)$`)
	m := re.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	value := m[1]
	if i := strings.IndexByte(value, '#'); i >= 0 {
		value = value[:i]
	}
	value = strings.TrimSpace(value)
	// Strip at most one leading and one trailing quote (never a run of quotes),
	// so that only the YAML quoting pair is removed.
	if len(value) > 0 && (value[0] == '"' || value[0] == '\'') {
		value = value[1:]
	}
	if len(value) > 0 && (value[len(value)-1] == '"' || value[len(value)-1] == '\'') {
		value = value[:len(value)-1]
	}
	return value
}

// replaceChartField replaces a top-level scalar field's value in Chart.yaml text,
// preserving every other line (and the field's own key/indentation/casing)
// verbatim. Only the first matching line is replaced; the text is returned
// unchanged when the field is absent.
func replaceChartField(text, key, value string) string {
	re := regexp.MustCompile(`(?m)^(` + regexp.QuoteMeta(key) + `:)[ \t]*.*$`)
	loc := re.FindStringSubmatchIndex(text)
	if loc == nil {
		return text
	}
	keyToken := text[loc[2]:loc[3]]
	return text[:loc[0]] + keyToken + " " + value + text[loc[1]:]
}

// maskChartField blanks out a top-level scalar field's value (keeping the key) so
// two documents can be compared while ignoring that one field. Only the first
// matching line is masked; a no-op when the field is absent.
func maskChartField(text, key string) string {
	re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(key) + `:.*$`)
	loc := re.FindStringIndex(text)
	if loc == nil {
		return text
	}
	return text[:loc[0]] + key + ": <masked>" + text[loc[1]:]
}

// isPureChartConflict reports whether the two sides differ ONLY in their
// version:/appVersion: values, with every other line byte-for-byte identical.
// This is the precondition for automatic resolution: there is a deterministic
// rule for a version bump but none for e.g. a description:/dependencies: edit,
// so any other difference must be deferred to a human.
func isPureChartConflict(oursText, theirsText string) bool {
	mask := func(text string) string {
		for _, key := range chartVersionFields {
			text = maskChartField(text, key)
		}
		return text
	}
	return mask(oursText) == mask(theirsText)
}

// isSemverTriple reports whether value is a strict X.Y.Z SemVer triple.
func isSemverTriple(value string) bool {
	return semverTripleRe.MatchString(strings.TrimSpace(value))
}

// parseSemverTriple parses a strict X.Y.Z triple into a numeric version.Version
// (Name is always empty; a chart's version:/appVersion: never carries a
// prerelease label). The caller must ensure value is a valid triple.
func parseSemverTriple(value string) version.Version {
	m := semverTripleRe.FindStringSubmatch(strings.TrimSpace(value))
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	patch, _ := strconv.Atoi(m[3])
	return version.Version{Major: major, Minor: minor, Patch: patch}
}

// formatSemverTriple renders a numeric version back into a plain X.Y.Z string.
func formatSemverTriple(v version.Version) string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}
