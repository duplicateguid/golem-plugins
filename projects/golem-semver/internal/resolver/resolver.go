// Package resolver maps a set of changed repository paths onto the component
// graph and computes the build, test, version, versionChanged and release sets
// that make up the output [contract.Result].
//
// The resolver is repository-agnostic: it applies generic propagation rules to
// whatever graph the manifest describes. All repository-specific policy (paths,
// edges, gates) lives in the manifest data, so this package contains no
// component names or paths of any consuming repository.
package resolver

import (
	"fmt"
	"sort"
	"strings"

	"udit.ca/golem-semver/internal/contract"
	"udit.ca/golem-semver/internal/manifest"
	"udit.ca/golem-semver/internal/repoversion"
)

// Path classification labels recorded in [contract.Reasons.Paths] for
// diagnostics. classComponentPrefix is followed by a comma-separated component
// id list.
const (
	classDocsOnly        = "docs-only"
	classUnknownGlobal   = "unknown-global"
	classComponentPrefix = "component:"
)

// Request is the input to [Resolve].
type Request struct {
	// Base and Head are the git revisions the diff was computed between. They
	// are echoed into the result for provenance and are otherwise unused.
	Base string
	Head string
	// ChangedPaths is the set of repository-relative paths that changed.
	// Deletes and renames are supplied as ordinary changed paths.
	ChangedPaths []string
	// Evidence carries injected evidence for gated edges, keyed by the opaque
	// evidence key names referenced in the manifest's edge GatedBy lists. A
	// value of true means that evidence is present/positive; false means it is
	// absent/negative. A missing key fails closed (the edge propagates) so a
	// gated build/release is never silently omitted.
	Evidence map[string]bool
	// VersionAdvanced records, per component id, whether that component's
	// version source monotonically advanced between base and head. It is the
	// evidence a component actually bumped its version — not merely that the
	// version-source path was touched. A component appears in versionChanged
	// (and therefore may release) only when its version source both changed and
	// advanced. A missing/false entry fails closed: no version-change is
	// asserted, so a release is never claimed without a real advance.
	VersionAdvanced map[string]bool
	// VersionValues carries, per component id, the canonical previous/current
	// version strings behind a VersionAdvanced entry. It populates
	// [contract.Result.Versions] for every versionChanged component, and every
	// such component must have an entry: Current is composed into a git tag, and
	// a missing entry composes an empty tag, which fails closed with an error
	// rather than emitting a component with blank version strings. In production
	// both maps derive from the same input.Advance, so they always agree. It
	// never affects selection — only the emitted versions detail.
	VersionValues map[string]VersionValue
}

// VersionValue is the canonical previous/current version pair for one component,
// as read from its version source at the merge base and head. Previous is empty
// for a component newly added in the diff.
type VersionValue struct {
	Previous string
	Current  string
}

// resolver holds the mutable state for a single resolve pass.
type resolver struct {
	m         *manifest.Manifest
	req       Request
	changed   map[string]struct{}
	triggered map[manifest.Mode]map[string]struct{}
	reasons   map[string][]string
}

// Resolve computes the deterministic [contract.Result] for req against manifest
// m. It returns an error only when a versionChanged component's tagPrefix would
// compose an invalid git tag (see [repoversion.ComposeTag]): the resolver fails
// closed for the whole command rather than emit a contract with an unusable tag.
// Malformed input is otherwise a load-time concern, and unknown paths are
// handled by the conservative fail-closed rule.
func Resolve(m *manifest.Manifest, req Request) (*contract.Result, error) {
	rs := &resolver{
		m:       m,
		req:     req,
		changed: toSet(req.ChangedPaths),
		triggered: map[manifest.Mode]map[string]struct{}{
			manifest.ModeBuild:   {},
			manifest.ModeTest:    {},
			manifest.ModeVersion: {},
		},
		reasons: map[string][]string{},
	}

	res := contract.NewResult()
	res.Base, res.Head = req.Base, req.Head
	res.ChangedPaths = req.ChangedPaths

	hasGlobal, globalReason := rs.classify(res)
	rs.propagateAll()
	rs.emitBuildTest(res)
	if hasGlobal {
		rs.applyFullBuild(res, globalReason)
	}
	if err := rs.emitVersion(res); err != nil {
		return nil, err
	}
	rs.emitReasons(res)
	res.Normalize()
	return res, nil
}

// classify assigns each changed path to docs-only, to a component, or to the
// fail-closed global/unknown bucket, seeding the triggered sets for direct
// component hits. It returns whether any global/unknown path was seen and a
// representative reason.
//
// Docs-only patterns take precedence over component ownership: a
// component-internal markdown file (for example projects/x/README.md or a
// chart's README.md) is treated as documentation and never triggers
// build/test/version, honouring the docs-only contract.
func (rs *resolver) classify(res *contract.Result) (hasGlobal bool, globalReason string) {
	for _, p := range rs.req.ChangedPaths {
		switch {
		case rs.matchesAny(rs.m.DocsPaths, p):
			res.Reasons.Paths[p] = classDocsOnly
		case rs.seedComponents(res, p):
			// seedComponents recorded the reason and seeded the triggered sets.
		default:
			res.Reasons.Paths[p] = classUnknownGlobal
			hasGlobal = true
			if globalReason == "" {
				globalReason = fmt.Sprintf("path %q is global or unmapped", p)
			}
		}
	}
	return hasGlobal, globalReason
}

// seedComponents classifies p as a component path when at least one component
// owns it, recording the diagnostic reason and seeding the triggered sets. It
// reports whether any component matched.
func (rs *resolver) seedComponents(res *contract.Result, p string) bool {
	ids, versionReq := rs.matchComponents(p)
	if len(ids) == 0 {
		return false
	}
	res.Reasons.Paths[p] = classComponentPrefix + strings.Join(ids, ",")
	rs.seed(ids, versionReq, p)
	return true
}

// matchComponents returns the sorted ids of components owning path p and, per
// id, whether the path creates a version requirement for that component.
//
// A path creates a version requirement when it is releasable content: it is not
// one of the component's test-only paths, and it is not merely the component's
// own version source. Editing only the version source (e.g. bumping a chart's
// Chart.yaml) is evidence of a bump, not a reason to require one, so it does not
// set the requirement. Components declaring versionSourceIsContent — whose
// version source IS their releasable content — are the exception: editing that
// source does create the requirement.
func (rs *resolver) matchComponents(p string) (ids []string, versionReq map[string]bool) {
	versionReq = map[string]bool{}
	for _, c := range rs.m.Components {
		if !rs.matchesAny(c.Paths, p) {
			continue
		}
		ids = append(ids, c.ID)
		testOnly := rs.matchesAny(c.TestOnlyPaths, p)
		isVersionSource := p == c.VersionSource
		versionReq[c.ID] = !testOnly && (!isVersionSource || c.VersionSourceIsContent)
	}
	sort.Strings(ids)
	return ids, versionReq
}

// seed marks the directly-changed components as triggered. Every match seeds
// build+test; a version requirement is seeded only when the changed path is
// releasable content (see matchComponents).
func (rs *resolver) seed(ids []string, versionReq map[string]bool, path string) {
	for _, id := range ids {
		rs.trigger(manifest.ModeBuild, id, "path:"+path)
		rs.trigger(manifest.ModeTest, id, "path:"+path)
		if versionReq[id] {
			rs.trigger(manifest.ModeVersion, id, "path:"+path)
		}
	}
}

// propagateAll runs a fixed-point propagation for each mode independently.
func (rs *resolver) propagateAll() {
	for _, mode := range []manifest.Mode{manifest.ModeBuild, manifest.ModeTest, manifest.ModeVersion} {
		rs.propagate(mode)
	}
}

// propagate performs a breadth-first traversal that adds every component
// reachable from an already-triggered node along an edge carrying mode, subject
// to edge gating.
func (rs *resolver) propagate(mode manifest.Mode) {
	queue := keysOf(rs.triggered[mode])
	for len(queue) > 0 {
		from := queue[0]
		queue = queue[1:]
		for _, e := range rs.m.Edges {
			if e.From != from || !hasMode(e.Modes, mode) || !rs.gateOK(e) {
				continue
			}
			if _, seen := rs.triggered[mode][e.To]; seen {
				continue
			}
			rs.trigger(mode, e.To, fmt.Sprintf("edge:%s->%s:%s", e.From, e.To, mode))
			queue = append(queue, e.To)
		}
	}
}

// gateOK reports whether a gated edge may propagate. An ungated edge always
// propagates. A gated edge is blocked only when every one of its evidence keys
// is present and negative; any missing key fails closed (propagates) and any
// positive key permits propagation, so a gated build/release is never silently
// omitted.
func (rs *resolver) gateOK(e manifest.Edge) bool {
	if len(e.GatedBy) == 0 {
		return true
	}
	for _, key := range e.GatedBy {
		v, ok := rs.req.Evidence[key]
		if !ok || v {
			return true
		}
	}
	return false
}

// trigger records a component as triggered for mode and appends a reason.
func (rs *resolver) trigger(mode manifest.Mode, id, reason string) {
	rs.triggered[mode][id] = struct{}{}
	rs.reasons[id] = append(rs.reasons[id], fmt.Sprintf("%s: %s", mode, reason))
}

// emitBuildTest fills the build and test sets from the triggered sets, keeping
// only components that are build/test targets in this repository.
func (rs *resolver) emitBuildTest(res *contract.Result) {
	for id := range rs.triggered[manifest.ModeBuild] {
		if c, ok := rs.m.Component(id); ok && c.IsBuildable() {
			res.Build = append(res.Build, id)
		}
	}
	for id := range rs.triggered[manifest.ModeTest] {
		if c, ok := rs.m.Component(id); ok && c.IsBuildable() {
			res.Test = append(res.Test, id)
		}
	}
}

// applyFullBuild forces every build/test target into the build and test sets and
// records the fail-closed reason.
func (rs *resolver) applyFullBuild(res *contract.Result, reason string) {
	res.FullBuild = true
	res.FullBuildReason = reason
	for _, c := range rs.m.Components {
		if !c.IsBuildable() {
			continue
		}
		res.Build = append(res.Build, c.ID)
		res.Test = append(res.Test, c.ID)
		rs.reasons[c.ID] = append(rs.reasons[c.ID], "full-build: "+reason)
	}
}

// emitVersion fills the version (required), versionChanged, release and
// validation fields.
//
// version is the set of components a change *requires* to bump, derived from
// releasable-content and compatibility propagation. versionChanged is the set
// that actually bumped: a component's version source both changed AND advanced
// monotonically (per Request.VersionAdvanced) between base and head. A touched
// version source that did not advance (a whitespace/comment-only edit, an
// unchanged version, or missing advance evidence in injected mode) is not a
// versionChanged and cannot release. release is versionChanged intersected with
// publishability. missingBumps are required-but-not-advanced components;
// unjustifiedBumps are advanced-but-not-required components.
//
// It also fills res.Versions: every versionChanged component gets its
// previous/current version and composed git tag, with isRelease mirroring
// release-set membership, so consumers get the release version and tag directly.
func (rs *resolver) emitVersion(res *contract.Result) error {
	required := map[string]struct{}{}
	for id := range rs.triggered[manifest.ModeVersion] {
		if c, ok := rs.m.Component(id); ok && c.Versionable() {
			res.Version = append(res.Version, id)
			required[id] = struct{}{}
		}
	}

	changed := map[string]struct{}{}
	for _, c := range rs.m.Components {
		if !c.Versionable() || !rs.isChanged(c.VersionSource) || !rs.req.VersionAdvanced[c.ID] {
			continue
		}
		res.VersionChanged = append(res.VersionChanged, c.ID)
		changed[c.ID] = struct{}{}
		isRelease := c.Publishable
		if isRelease {
			res.Release = append(res.Release, c.ID)
		}
		cv, err := rs.componentVersion(c, isRelease)
		if err != nil {
			return err
		}
		res.Versions[c.ID] = cv
	}

	res.Validation.MissingBumps = difference(required, changed)
	res.Validation.UnjustifiedBumps = difference(changed, required)
	return nil
}

// componentVersion builds the emitted version detail for a versionChanged
// component: its previous/current versions (from the resolved version values)
// and the git tag composed through the shared [repoversion.ComposeTag] seam so
// it is byte-identical to the tag repo-version would produce for the same clean
// release. ComposeTag validates the composed tag, so an invalid tagPrefix fails
// closed here rather than reaching the contract. isRelease mirrors the
// component's membership in the release set.
func (rs *resolver) componentVersion(c manifest.Component, isRelease bool) (contract.ComponentVersion, error) {
	v := rs.req.VersionValues[c.ID]
	tag, err := repoversion.ComposeTag(c.TagPrefix, v.Current)
	if err != nil {
		return contract.ComponentVersion{}, fmt.Errorf("component %q: %w", c.ID, err)
	}
	return contract.ComponentVersion{
		Version:         v.Current,
		PreviousVersion: v.Previous,
		Tag:             tag,
		IsRelease:       isRelease,
	}, nil
}

// emitReasons copies the accumulated per-component reasons into the result for
// every component that appears in any output set.
func (rs *resolver) emitReasons(res *contract.Result) {
	for id, rlist := range rs.reasons {
		res.Reasons.Components[id] = rlist
	}
}

// isChanged reports whether the given repository-relative path is in the
// changed set.
func (rs *resolver) isChanged(path string) bool {
	if path == "" {
		return false
	}
	_, ok := rs.changed[path]
	return ok
}

// matchesAny reports whether path matches any of the globs.
func (rs *resolver) matchesAny(globs []string, path string) bool {
	for _, g := range globs {
		if manifest.MatchGlob(g, path) {
			return true
		}
	}
	return false
}

// toSet builds a set from a slice.
func toSet(in []string) map[string]struct{} {
	s := make(map[string]struct{}, len(in))
	for _, v := range in {
		s[v] = struct{}{}
	}
	return s
}

// keysOf returns the keys of a set as a slice.
func keysOf(s map[string]struct{}) []string {
	out := make([]string, 0, len(s))
	for k := range s {
		out = append(out, k)
	}
	return out
}

// difference returns the sorted elements of a that are not in b.
func difference(a, b map[string]struct{}) []string {
	out := make([]string, 0, len(a))
	for k := range a {
		if _, ok := b[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// hasMode reports whether modes contains want.
func hasMode(modes []manifest.Mode, want manifest.Mode) bool {
	for _, mode := range modes {
		if mode == want {
			return true
		}
	}
	return false
}
