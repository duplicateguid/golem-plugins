// Package manifest defines the typed, repository-owned component graph and its
// loader/validator. The graph itself lives in a YAML file (by convention
// components.yaml at the repository root of the consuming repository); this
// package parses it into typed structures and validates it so a malformed or
// internally inconsistent manifest is a hard failure rather than a silent
// mis-resolution.
//
// The engine in this package is deliberately repository-agnostic: all
// repository-specific knowledge (which paths belong to which component, which
// edges exist and in which propagation modes, which evidence keys gate an edge)
// is data in the manifest, not code here. No component names, paths or evidence
// key names of any consuming repository appear in this package.
package manifest

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// ManifestSchemaVersion is the manifest schema version this package understands.
// A manifest declaring a different version is rejected.
const ManifestSchemaVersion = 1

// Kind classifies a component. The taxonomy is deliberately minimal and
// generic: behaviour is driven by the component's data fields (Buildable,
// Publishable, VersionSourceIsContent), not by domain-specific kind names.
type Kind string

// Component kinds.
const (
	// KindComponent is an ordinary build/test/version unit. By default it is a
	// build+test target (override with buildable:false for units that are
	// versioned/published but not built here, such as a mirrored artifact).
	KindComponent Kind = "component"
	// KindAggregate is a rollup/umbrella release whose own version-source
	// advance is its sole release trigger. It is not a build target by default
	// and must declare a versionSource.
	KindAggregate Kind = "aggregate"
)

// Mode is a propagation mode carried by a graph edge.
type Mode string

// Propagation modes.
const (
	// ModeBuild propagates a rebuild requirement.
	ModeBuild Mode = "build"
	// ModeTest propagates a test requirement (without requiring a version bump).
	ModeTest Mode = "test"
	// ModeVersion propagates a required version bump because the source's
	// releasable content or declared compatibility changed.
	ModeVersion Mode = "version"
)

// Component is a single node in the dependency graph.
type Component struct {
	// ID is the unique component identifier used throughout the output.
	ID string `yaml:"id"`
	// Kind classifies the component (see the Kind constants).
	Kind Kind `yaml:"kind"`
	// Paths are the repository-relative globs the component owns. A change to
	// any owned path seeds the component directly.
	Paths []string `yaml:"paths"`
	// TestOnlyPaths are owned paths (e.g. unit tests) whose change triggers
	// build+test for the component but never a version requirement.
	TestOnlyPaths []string `yaml:"testOnlyPaths"`
	// VersionSource is the repository-relative path of the file that carries
	// the component's version (a version.yaml or a chart's Chart.yaml). A
	// non-empty VersionSource marks the component as independently versionable.
	VersionSource string `yaml:"versionSource"`
	// TagPrefix is the optional git-tag namespace for the component (e.g.
	// "mytool/v"). It is prepended to the component's computed version tag so
	// independently versioned components in one repository get distinct,
	// non-colliding tags. Empty means the bare M.m.p tag. The prefix must
	// compose a legal git tag: repo-version and resolve release build the tag
	// through repoversion.ComposeTag, which validates the composed
	// prefix+version against git's ref-name rules and fails closed on an
	// invalid result rather than emitting a tag git could never create.
	TagPrefix string `yaml:"tagPrefix"`
	// Buildable overrides whether the component participates in the build/test
	// sets. When nil the default is used: KindComponent builds, KindAggregate
	// does not. Set it explicitly to model a versioned/published unit that is
	// not compiled in this repository.
	Buildable *bool `yaml:"buildable"`
	// Publishable indicates the component produces a releasable artifact and is
	// therefore eligible for the release set.
	Publishable bool `yaml:"publishable"`
	// VersionSourceIsContent marks a component whose version source IS its
	// releasable content (for example a mirrored third-party artifact or an
	// aggregate whose only content is the version it pins). For such a
	// component, editing the version source itself is a version requirement
	// rather than mere evidence of a bump.
	VersionSourceIsContent bool `yaml:"versionSourceIsContent"`
	// Compatibility lists other component ids this component declares
	// compatibility with (metadata; propagation is expressed via edges).
	Compatibility []string `yaml:"compatibility"`
}

// Versionable reports whether the component carries its own version source and
// can therefore appear in the version/versionChanged/release sets.
func (c Component) Versionable() bool { return c.VersionSource != "" }

// Buildable reports whether the component is a build+test target in this
// repository. An explicit buildable field wins; otherwise the default is that
// ordinary components build and aggregates do not.
func (c Component) IsBuildable() bool {
	if c.Buildable != nil {
		return *c.Buildable
	}
	return c.Kind == KindComponent
}

// Edge is a directed propagation edge between two components.
type Edge struct {
	// From is the source component id.
	From string `yaml:"from"`
	// To is the destination component id.
	To string `yaml:"to"`
	// Modes are the propagation modes carried by this edge.
	Modes []Mode `yaml:"modes"`
	// GatedBy lists opaque evidence keys that gate this edge. The key names are
	// consumer data (the engine attaches no meaning to them). When set, the
	// edge propagates only when the injected evidence permits it; missing
	// evidence fails closed (the edge propagates) so a gated build/release is
	// never silently omitted.
	GatedBy []string `yaml:"gatedBy"`
}

// Manifest is the complete typed component graph.
type Manifest struct {
	// SchemaVersion must equal ManifestSchemaVersion.
	SchemaVersion int `yaml:"schemaVersion"`
	// DocsPaths are globs whose changes release nothing (documentation only).
	// They take precedence over component ownership.
	DocsPaths []string `yaml:"docsPaths"`
	// GlobalPaths are known repository-global globs that force a conservative
	// full build+test when changed. Unmatched paths are treated the same way
	// (fail closed) even if not listed here.
	GlobalPaths []string `yaml:"globalPaths"`
	// Components are the graph nodes.
	Components []Component `yaml:"components"`
	// Edges are the graph edges.
	Edges []Edge `yaml:"edges"`
}

// Component returns the component with the given id and whether it was found.
func (m *Manifest) Component(id string) (Component, bool) {
	for _, c := range m.Components {
		if c.ID == id {
			return c, true
		}
	}
	return Component{}, false
}

// Load reads and validates the manifest at path. Any read, parse or validation
// error is returned; a nil error guarantees a structurally sound manifest.
func Load(path string) (*Manifest, error) {
	data, err := os.ReadFile(path) //nolint:gosec // path is operator-supplied config.
	if err != nil {
		return nil, fmt.Errorf("read manifest %q: %w", path, err)
	}
	return Parse(data)
}

// Parse decodes and validates a manifest from raw YAML bytes. Unknown fields are
// rejected so typos in the manifest fail loudly rather than being ignored.
func Parse(data []byte) (*Manifest, error) {
	var m Manifest
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return &m, nil
}

// Validate checks structural and referential integrity of the manifest,
// returning the first error found.
func (m *Manifest) Validate() error {
	if m.SchemaVersion != ManifestSchemaVersion {
		return fmt.Errorf("unsupported manifest schemaVersion %d (want %d)", m.SchemaVersion, ManifestSchemaVersion)
	}
	if len(m.Components) == 0 {
		return errors.New("manifest has no components")
	}
	ids, err := m.validateComponents()
	if err != nil {
		return err
	}
	return m.validateEdges(ids)
}

// validateComponents checks every component and returns the set of ids.
func (m *Manifest) validateComponents() (map[string]struct{}, error) {
	ids := make(map[string]struct{}, len(m.Components))
	for _, c := range m.Components {
		if err := validateComponent(c, ids); err != nil {
			return nil, err
		}
		ids[c.ID] = struct{}{}
	}
	return m.validateCompatibility(ids)
}

// validateComponent checks a single component against the ids seen so far.
func validateComponent(c Component, seen map[string]struct{}) error {
	if c.ID == "" {
		return errors.New("component with empty id")
	}
	if _, dup := seen[c.ID]; dup {
		return fmt.Errorf("duplicate component id %q", c.ID)
	}
	if !validKind(c.Kind) {
		return fmt.Errorf("component %q has invalid kind %q", c.ID, c.Kind)
	}
	if len(c.Paths) == 0 && c.Kind != KindAggregate {
		return fmt.Errorf("component %q has no paths", c.ID)
	}
	if c.Kind == KindAggregate && !c.Versionable() {
		return fmt.Errorf("aggregate component %q must declare a versionSource", c.ID)
	}
	return nil
}

// validateCompatibility ensures every compatibility reference resolves.
func (m *Manifest) validateCompatibility(ids map[string]struct{}) (map[string]struct{}, error) {
	for _, c := range m.Components {
		for _, ref := range c.Compatibility {
			if _, ok := ids[ref]; !ok {
				return nil, fmt.Errorf("component %q declares compatibility with unknown component %q", c.ID, ref)
			}
		}
	}
	return ids, nil
}

// validateEdges ensures every edge is well-formed and references known
// components.
func (m *Manifest) validateEdges(ids map[string]struct{}) error {
	for i, e := range m.Edges {
		if err := validateEdge(i, e, ids); err != nil {
			return err
		}
	}
	return nil
}

// validateEdge checks a single edge.
func validateEdge(i int, e Edge, ids map[string]struct{}) error {
	if _, ok := ids[e.From]; !ok {
		return fmt.Errorf("edge %d references unknown from-component %q", i, e.From)
	}
	if _, ok := ids[e.To]; !ok {
		return fmt.Errorf("edge %d references unknown to-component %q", i, e.To)
	}
	if e.From == e.To {
		return fmt.Errorf("edge %d is a self-loop on %q", i, e.From)
	}
	if len(e.Modes) == 0 {
		return fmt.Errorf("edge %s->%s has no modes", e.From, e.To)
	}
	for _, mode := range e.Modes {
		if !validMode(mode) {
			return fmt.Errorf("edge %s->%s has invalid mode %q", e.From, e.To, mode)
		}
	}
	for _, key := range e.GatedBy {
		if key == "" {
			return fmt.Errorf("edge %s->%s has an empty gate key", e.From, e.To)
		}
	}
	return nil
}

// validKind reports whether k is a recognised component kind.
func validKind(k Kind) bool {
	switch k {
	case KindComponent, KindAggregate:
		return true
	default:
		return false
	}
}

// validMode reports whether mode is a recognised propagation mode.
func validMode(mode Mode) bool {
	switch mode {
	case ModeBuild, ModeTest, ModeVersion:
		return true
	default:
		return false
	}
}
