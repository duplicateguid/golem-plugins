// Package contract defines the stable, machine-readable output produced by the
// release resolver. The JSON shape is a public contract consumed by Taskfile
// entry points and GitHub Actions in consuming repositories; downstream
// automation must treat this JSON as authoritative and must not re-derive the
// dependency graph itself.
//
// Backwards compatibility: the [Result.SchemaVersion] field is bumped whenever
// the JSON shape changes in a non-additive way. Additive fields (new keys) do
// not require a schema bump. All string slices are emitted sorted and
// de-duplicated so output is deterministic for a given input.
package contract

import (
	"encoding/json"
	"io"
	"sort"
)

// SchemaVersion is the current version of the JSON output contract. It is
// incremented on any breaking change to the [Result] shape so consumers can
// detect and reject incompatible resolver output.
const SchemaVersion = 1

// Result is the complete, deterministic output of a resolve operation.
//
// The component sets have distinct meanings:
//
//   - Build: units whose artifact must be recompiled.
//   - Test: units whose tests must run. A change to a dependency can list its
//     dependents here without requiring those dependents to version.
//   - Version: units that REQUIRE a version bump because their releasable
//     content or declared compatibility changed (computed by graph
//     propagation). This is a requirement, not evidence that a version file
//     was edited.
//   - VersionChanged: units whose version source actually advanced in the diff
//     (the evidence).
//   - Release: units derived from a valid version advance that are also
//     publishable-artifact eligible.
//
// Validation reconciles the required set against the observed advances so CI
// can fail on missing bumps and flag unjustified ones.
type Result struct {
	// SchemaVersion identifies the contract version of this document.
	SchemaVersion int `json:"schemaVersion"`
	// Base and Head are the git revisions the diff was computed between. They
	// are informational and may be empty when the caller supplies changed
	// paths directly.
	Base string `json:"base"`
	Head string `json:"head"`
	// ChangedPaths is the sorted, de-duplicated set of repository-relative
	// paths that changed between Base and Head.
	ChangedPaths []string `json:"changedPaths"`

	// Build, Test, Version, VersionChanged and Release are sorted,
	// de-duplicated component-id sets as documented on [Result].
	Build          []string `json:"build"`
	Test           []string `json:"test"`
	Version        []string `json:"version"`
	VersionChanged []string `json:"versionChanged"`
	Release        []string `json:"release"`

	// FullBuild is true when an unknown or repository-global path forced the
	// conservative fail-closed path (all build and test units selected).
	FullBuild bool `json:"fullBuild"`
	// FullBuildReason is a human-readable explanation, populated only when
	// FullBuild is true.
	FullBuildReason string `json:"fullBuildReason"`

	// Validation reconciles required bumps against observed version advances.
	Validation Validation `json:"validation"`
	// Reasons provides per-component and per-path diagnostics for auditing why
	// a unit was or was not selected.
	Reasons Reasons `json:"reasons"`

	// Versions maps a component id to its resolved version details for every
	// component in [Result.VersionChanged] (a superset of [Result.Release]). It
	// lets consumers cut a release without re-reading the manifest or shelling
	// out to repo-version: the id, its new and previous version and the exact
	// git tag are all authoritative here. Components whose version did not
	// advance are absent. The map is emitted with sorted keys (encoding/json
	// orders string map keys) so output stays byte-identical for a given input.
	Versions map[string]ComponentVersion `json:"versions"`
}

// ComponentVersion is the resolved version detail for a single component in
// [Result.Versions]. It is additive contract data (schemaVersion is unchanged):
// consumers can do `jq -r '.versions[] | select(.isRelease) | .tag'` and be done,
// with no manifest parsing or tag-string assembly.
type ComponentVersion struct {
	// Version is the component's version at head, in canonical SemVer form
	// (major.minor.patch[-prerelease][+build]).
	Version string `json:"version"`
	// PreviousVersion is the component's version at the merge base, in the same
	// canonical form. It is empty for a component newly added in the diff.
	PreviousVersion string `json:"previousVersion"`
	// Tag is the component's git tag for Version, composed as
	// repoversion.ComposeTag(component.TagPrefix, Version) so it is byte-identical to
	// the tag repo-version would produce for the same clean release.
	Tag string `json:"tag"`
	// IsRelease reports whether the component is in [Result.Release] — its
	// version advanced and it is a publishable artifact, so this is the tag CI
	// should actually create and publish now.
	IsRelease bool `json:"isRelease"`
}

// Validation captures required-vs-changed bump discrepancies so CI can enforce
// bump hygiene.
type Validation struct {
	// MissingBumps are components that require a version bump (in
	// [Result.Version]) but whose version source did not advance. CI can hard
	// fail on these.
	MissingBumps []string `json:"missingBumps"`
	// UnjustifiedBumps are components whose version source advanced but that
	// were not required to bump. CI can warn or fail on these.
	UnjustifiedBumps []string `json:"unjustifiedBumps"`
}

// Reasons holds diagnostic explanations. Components maps a component id to the
// ordered list of edges/rules that selected it; Paths maps each changed path to
// its classification ("component:<id>", "unknown-global" or "docs-only").
type Reasons struct {
	Components map[string][]string `json:"components"`
	Paths      map[string]string   `json:"paths"`
}

// NewResult returns a Result with the schema version set and all slice/map
// fields initialised to non-nil empties, so the encoded JSON always contains
// explicit empty arrays and objects rather than nulls.
func NewResult() *Result {
	return &Result{
		SchemaVersion:  SchemaVersion,
		ChangedPaths:   []string{},
		Build:          []string{},
		Test:           []string{},
		Version:        []string{},
		VersionChanged: []string{},
		Release:        []string{},
		Validation: Validation{
			MissingBumps:     []string{},
			UnjustifiedBumps: []string{},
		},
		Reasons: Reasons{
			Components: map[string][]string{},
			Paths:      map[string]string{},
		},
		Versions: map[string]ComponentVersion{},
	}
}

// Normalize sorts and de-duplicates every string slice in the result so that
// identical inputs always yield byte-identical output. It is idempotent.
func (r *Result) Normalize() {
	r.ChangedPaths = sortedUnique(r.ChangedPaths)
	r.Build = sortedUnique(r.Build)
	r.Test = sortedUnique(r.Test)
	r.Version = sortedUnique(r.Version)
	r.VersionChanged = sortedUnique(r.VersionChanged)
	r.Release = sortedUnique(r.Release)
	r.Validation.MissingBumps = sortedUnique(r.Validation.MissingBumps)
	r.Validation.UnjustifiedBumps = sortedUnique(r.Validation.UnjustifiedBumps)
	for id, rs := range r.Reasons.Components {
		r.Reasons.Components[id] = sortedUnique(rs)
	}
}

// Write normalises the result and encodes it as indented JSON to w, followed by
// a trailing newline. It returns any encoding error.
func (r *Result) Write(w io.Writer) error {
	r.Normalize()
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// sortedUnique returns a new slice containing the unique elements of in in
// ascending order. A nil or empty input yields a non-nil empty slice.
func sortedUnique(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}
