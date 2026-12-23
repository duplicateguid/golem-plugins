package resolver

import (
	"reflect"
	"strings"
	"testing"

	"udit.ca/golem-semver/internal/contract"
	"udit.ca/golem-semver/internal/manifest"
)

// comprehensiveManifest exercises the full generic taxonomy: ordinary buildable
// components (lib, app, tool), a non-buildable mirrored artifact whose version
// source is its content (mirror), an aggregate rollup (stack), a gated edge with
// an arbitrary evidence key, and an isolated p<->q cycle.
const comprehensiveManifest = `
schemaVersion: 1
docsPaths:
  - "**.md"
  - "docs/**"
globalPaths:
  - "go.work"
components:
  - id: lib
    kind: component
    paths: ["projects/lib/**"]
    publishable: false
  - id: app
    kind: component
    paths: ["projects/app/**"]
    versionSource: "projects/app/version.yaml"
    publishable: true
    compatibility: [lib]
  - id: tool
    kind: component
    paths: ["projects/tool/**"]
    versionSource: "projects/tool/version.yaml"
    publishable: false
  - id: chart
    kind: component
    paths: ["helm-charts/app/**"]
    testOnlyPaths: ["helm-charts/app/tests/**"]
    versionSource: "helm-charts/app/Chart.yaml"
    publishable: true
  - id: mirror
    kind: component
    paths: ["helm-charts/mirror/**"]
    versionSource: "helm-charts/mirror/manifest.yaml"
    buildable: false
    publishable: true
    versionSourceIsContent: true
  - id: stack
    kind: aggregate
    paths: ["version.yaml"]
    versionSource: "version.yaml"
    publishable: true
    versionSourceIsContent: true
  - id: p
    kind: component
    paths: ["p/**"]
    publishable: false
  - id: q
    kind: component
    paths: ["q/**"]
    publishable: false
edges:
  - from: lib
    to: app
    modes: [build, test, version]
  - from: lib
    to: tool
    modes: [build]
  - from: app
    to: chart
    modes: [test]
    gatedBy: [generatedSchema]
  - from: p
    to: q
    modes: [build, test]
  - from: q
    to: p
    modes: [build, test]
`

func mustParse(t *testing.T, y string) *manifest.Manifest {
	t.Helper()
	m, err := manifest.Parse([]byte(y))
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	return m
}

// mustResolve runs Resolve and fails the test on the fail-closed tag-composition
// error, so scenarios that expect a well-formed contract read cleanly.
func mustResolve(t *testing.T, m *manifest.Manifest, req Request) *contract.Result {
	t.Helper()
	res, err := Resolve(m, req)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return res
}

func TestResolveScenarios(t *testing.T) {
	t.Parallel()
	m := mustParse(t, comprehensiveManifest)

	cases := []struct {
		name            string
		changed         []string
		evidence        map[string]bool
		versionAdvanced map[string]bool
		wantBuild       []string
		wantTest        []string
		wantVersion     []string
		wantVersionChg  []string
		wantRelease     []string
		wantMissing     []string
		wantUnjustified []string
		wantFullBuild   bool
	}{
		{
			name:      "docs only affects nothing",
			changed:   []string{"README.md", "docs/x.md", "projects/app/README.md"},
			wantBuild: []string{}, wantTest: []string{}, wantVersion: []string{},
			wantVersionChg: []string{}, wantRelease: []string{}, wantMissing: []string{}, wantUnjustified: []string{},
		},
		{
			name:      "direct content change requires version, gated edge fails closed",
			changed:   []string{"projects/app/main.go"},
			wantBuild: []string{"app"}, wantTest: []string{"app", "chart"}, wantVersion: []string{"app"},
			wantVersionChg: []string{}, wantRelease: []string{}, wantMissing: []string{"app"}, wantUnjustified: []string{},
		},
		{
			name:      "gated edge blocked by negative evidence",
			changed:   []string{"projects/app/main.go"},
			evidence:  map[string]bool{"generatedSchema": false},
			wantBuild: []string{"app"}, wantTest: []string{"app"}, wantVersion: []string{"app"},
			wantVersionChg: []string{}, wantRelease: []string{}, wantMissing: []string{"app"}, wantUnjustified: []string{},
		},
		{
			name:      "gated edge allowed by positive evidence",
			changed:   []string{"projects/app/main.go"},
			evidence:  map[string]bool{"generatedSchema": true},
			wantBuild: []string{"app"}, wantTest: []string{"app", "chart"}, wantVersion: []string{"app"},
			wantVersionChg: []string{}, wantRelease: []string{}, wantMissing: []string{"app"}, wantUnjustified: []string{},
		},
		{
			name:      "source change propagates build/test/version to dependents",
			changed:   []string{"projects/lib/util.go"},
			wantBuild: []string{"app", "lib", "tool"}, wantTest: []string{"app", "chart", "lib"}, wantVersion: []string{"app"},
			wantVersionChg: []string{}, wantRelease: []string{}, wantMissing: []string{"app"}, wantUnjustified: []string{},
		},
		{
			name:      "test-only path triggers build+test but never version",
			changed:   []string{"helm-charts/app/tests/foo.yaml"},
			wantBuild: []string{"chart"}, wantTest: []string{"chart"}, wantVersion: []string{},
			wantVersionChg: []string{}, wantRelease: []string{}, wantMissing: []string{}, wantUnjustified: []string{},
		},
		{
			name:            "editing chart version source with a real advance is evidence not requirement",
			changed:         []string{"helm-charts/app/Chart.yaml"},
			versionAdvanced: map[string]bool{"chart": true},
			wantBuild:       []string{"chart"}, wantTest: []string{"chart"}, wantVersion: []string{},
			wantVersionChg: []string{"chart"}, wantRelease: []string{"chart"}, wantMissing: []string{}, wantUnjustified: []string{"chart"},
		},
		{
			name:            "editing chart version source without an advance changes nothing",
			changed:         []string{"helm-charts/app/Chart.yaml"},
			versionAdvanced: map[string]bool{"chart": false},
			wantBuild:       []string{"chart"}, wantTest: []string{"chart"}, wantVersion: []string{},
			wantVersionChg: []string{}, wantRelease: []string{}, wantMissing: []string{}, wantUnjustified: []string{},
		},
		{
			name:            "aggregate versions and releases only on its own version source",
			changed:         []string{"version.yaml"},
			versionAdvanced: map[string]bool{"stack": true},
			wantBuild:       []string{}, wantTest: []string{}, wantVersion: []string{"stack"},
			wantVersionChg: []string{"stack"}, wantRelease: []string{"stack"}, wantMissing: []string{}, wantUnjustified: []string{},
		},
		{
			name:            "aggregate touched without advance is a missing bump",
			changed:         []string{"version.yaml"},
			versionAdvanced: nil,
			wantBuild:       []string{}, wantTest: []string{}, wantVersion: []string{"stack"},
			wantVersionChg: []string{}, wantRelease: []string{}, wantMissing: []string{"stack"}, wantUnjustified: []string{},
		},
		{
			name:            "content-source mirror change is content and releases",
			changed:         []string{"helm-charts/mirror/manifest.yaml"},
			versionAdvanced: map[string]bool{"mirror": true},
			wantBuild:       []string{}, wantTest: []string{}, wantVersion: []string{"mirror"},
			wantVersionChg: []string{"mirror"}, wantRelease: []string{"mirror"}, wantMissing: []string{}, wantUnjustified: []string{},
		},
		{
			name:            "versionable but unpublishable advance is not released",
			changed:         []string{"projects/tool/main.go", "projects/tool/version.yaml"},
			versionAdvanced: map[string]bool{"tool": true},
			wantBuild:       []string{"tool"}, wantTest: []string{"tool"}, wantVersion: []string{"tool"},
			wantVersionChg: []string{"tool"}, wantRelease: []string{}, wantMissing: []string{}, wantUnjustified: []string{},
		},
		{
			name:            "required bump with a touched but non-advancing version source is still missing",
			changed:         []string{"projects/app/main.go", "projects/app/version.yaml"},
			evidence:        map[string]bool{"generatedSchema": true},
			versionAdvanced: map[string]bool{"app": false},
			wantBuild:       []string{"app"}, wantTest: []string{"app", "chart"}, wantVersion: []string{"app"},
			wantVersionChg: []string{}, wantRelease: []string{}, wantMissing: []string{"app"}, wantUnjustified: []string{},
		},
		{
			name:            "required bump satisfied by a real advance builds and releases",
			changed:         []string{"projects/app/main.go", "projects/app/version.yaml"},
			evidence:        map[string]bool{"generatedSchema": true},
			versionAdvanced: map[string]bool{"app": true},
			wantBuild:       []string{"app"}, wantTest: []string{"app", "chart"}, wantVersion: []string{"app"},
			wantVersionChg: []string{"app"}, wantRelease: []string{"app"}, wantMissing: []string{}, wantUnjustified: []string{},
		},
		{
			name:      "cycle terminates and selects both nodes",
			changed:   []string{"p/x.go"},
			wantBuild: []string{"p", "q"}, wantTest: []string{"p", "q"}, wantVersion: []string{},
			wantVersionChg: []string{}, wantRelease: []string{}, wantMissing: []string{}, wantUnjustified: []string{},
		},
		{
			name:        "unknown and global paths fail closed to full build",
			changed:     []string{"zzz/a.txt", "zzz/b.txt"},
			wantBuild:   []string{"app", "chart", "lib", "p", "q", "tool"},
			wantTest:    []string{"app", "chart", "lib", "p", "q", "tool"},
			wantVersion: []string{}, wantVersionChg: []string{}, wantRelease: []string{},
			wantMissing: []string{}, wantUnjustified: []string{}, wantFullBuild: true,
		},
		{
			name:      "empty diff selects nothing",
			changed:   []string{},
			wantBuild: []string{}, wantTest: []string{}, wantVersion: []string{},
			wantVersionChg: []string{}, wantRelease: []string{}, wantMissing: []string{}, wantUnjustified: []string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// In production VersionValues always accompanies an advance (both come
			// from the same input.Advance); synthesise valid versions for the
			// advanced components so tag composition succeeds. These scenarios
			// assert set membership, not the versions map itself.
			vals := map[string]VersionValue{}
			for id, adv := range tc.versionAdvanced {
				if adv {
					vals[id] = VersionValue{Previous: "1.0.0", Current: "1.0.1"}
				}
			}
			res := mustResolve(t, m, Request{Base: "b", Head: "h", ChangedPaths: tc.changed, Evidence: tc.evidence, VersionAdvanced: tc.versionAdvanced, VersionValues: vals})
			assertSet(t, "build", res.Build, tc.wantBuild)
			assertSet(t, "test", res.Test, tc.wantTest)
			assertSet(t, "version", res.Version, tc.wantVersion)
			assertSet(t, "versionChanged", res.VersionChanged, tc.wantVersionChg)
			assertSet(t, "release", res.Release, tc.wantRelease)
			assertSet(t, "missingBumps", res.Validation.MissingBumps, tc.wantMissing)
			assertSet(t, "unjustifiedBumps", res.Validation.UnjustifiedBumps, tc.wantUnjustified)
			if res.FullBuild != tc.wantFullBuild {
				t.Fatalf("fullBuild = %v, want %v", res.FullBuild, tc.wantFullBuild)
			}
			if tc.wantFullBuild && res.FullBuildReason == "" {
				t.Fatal("fullBuild true but reason empty")
			}
			if res.Base != "b" || res.Head != "h" {
				t.Fatalf("base/head not echoed: %q/%q", res.Base, res.Head)
			}
			if res.Versions == nil {
				t.Fatal("versions map is nil, want non-nil so empty encodes as {}")
			}
			// The versions map is keyed by exactly the versionChanged set.
			gotVersionKeys := make([]string, 0, len(res.Versions))
			for id := range res.Versions {
				gotVersionKeys = append(gotVersionKeys, id)
			}
			assertSet(t, "versions keys", gotVersionKeys, tc.wantVersionChg)
		})
	}
}

// TestResolveVersionsMap asserts the per-component versions detail: the
// previous/current versions are echoed from the resolved values, the tag is
// composed through repoversion.ComposeTag (honouring the component's tagPrefix), and
// isRelease mirrors publishability — only publishable advances are releases.
func TestResolveVersionsMap(t *testing.T) {
	t.Parallel()
	const y = `
schemaVersion: 1
components:
  - id: mytool
    kind: component
    paths: ["projects/mytool/**"]
    versionSource: "projects/mytool/version.yaml"
    tagPrefix: "mytool/v"
    publishable: true
  - id: lib
    kind: component
    paths: ["projects/lib/**"]
    versionSource: "projects/lib/version.yaml"
    publishable: false
  - id: new
    kind: component
    paths: ["projects/new/**"]
    versionSource: "projects/new/version.yaml"
    tagPrefix: "new/v"
    publishable: true
`
	m := mustParse(t, y)
	res := mustResolve(t, m, Request{
		Base: "b", Head: "h",
		ChangedPaths: []string{
			"projects/mytool/version.yaml",
			"projects/lib/version.yaml",
			"projects/new/version.yaml",
		},
		VersionAdvanced: map[string]bool{"mytool": true, "lib": true, "new": true},
		VersionValues: map[string]VersionValue{
			"mytool": {Previous: "0.3.1", Current: "0.3.2"},
			"lib":    {Previous: "1.0.0", Current: "1.1.0"},
			"new":    {Previous: "", Current: "0.1.0"}, // newly added: empty previous
		},
	})
	want := map[string]contract.ComponentVersion{
		"mytool": {Version: "0.3.2", PreviousVersion: "0.3.1", Tag: "mytool/v0.3.2", IsRelease: true},
		"lib":    {Version: "1.1.0", PreviousVersion: "1.0.0", Tag: "1.1.0", IsRelease: false},
		"new":    {Version: "0.1.0", PreviousVersion: "", Tag: "new/v0.1.0", IsRelease: true},
	}
	if !reflect.DeepEqual(res.Versions, want) {
		t.Fatalf("versions = %#v\nwant %#v", res.Versions, want)
	}
}

// TestResolveVersionsMatrix systematically walks the versions-map permutation
// space rather than a few hand-picked cases, because 100% statement coverage is
// structurally blind to data-permutation gaps. It varies the branch-selecting
// inputs — membership class {release / versionChanged-only / versionable but
// unchanged / not versionable}, tagPrefix {set / unset}, release vs prerelease,
// build metadata {present / absent} and previousVersion {exists / brand new} —
// and asserts each component's emitted detail byte-for-byte (or its absence).
func TestResolveVersionsMatrix(t *testing.T) {
	t.Parallel()
	// One manifest whose components each occupy a distinct cell of the matrix.
	const y = `
schemaVersion: 1
components:
  - id: rel_prefix_plain
    kind: component
    paths: ["projects/a/**"]
    versionSource: "projects/a/version.yaml"
    tagPrefix: "rel/v"
    publishable: true
  - id: rel_slash_build_new
    kind: component
    paths: ["projects/b/**"]
    versionSource: "projects/b/version.yaml"
    tagPrefix: "svc/"
    publishable: true
  - id: rel_noprefix_pre
    kind: component
    paths: ["projects/c/**"]
    versionSource: "projects/c/version.yaml"
    publishable: true
  - id: changed_only
    kind: component
    paths: ["projects/d/**"]
    versionSource: "projects/d/version.yaml"
    tagPrefix: "d-"
    publishable: false
  - id: unchanged
    kind: component
    paths: ["projects/e/**"]
    versionSource: "projects/e/version.yaml"
    tagPrefix: "e/v"
    publishable: true
  - id: not_versionable
    kind: component
    paths: ["projects/f/**"]
    publishable: true
`
	m := mustParse(t, y)
	res := mustResolve(t, m, Request{
		Base: "b", Head: "h",
		ChangedPaths: []string{
			"projects/a/version.yaml",
			"projects/b/version.yaml",
			"projects/c/version.yaml",
			"projects/d/version.yaml",
			"projects/e/version.yaml",
			"projects/f/main.go",
		},
		VersionAdvanced: map[string]bool{
			"rel_prefix_plain":    true,
			"rel_slash_build_new": true,
			"rel_noprefix_pre":    true,
			"changed_only":        true,
			"unchanged":           false, // versionable + changed path, but no advance
		},
		VersionValues: map[string]VersionValue{
			"rel_prefix_plain":    {Previous: "1.2.3", Current: "1.3.0"},
			"rel_slash_build_new": {Previous: "", Current: "0.1.0-rc.1+build.9"}, // brand new + prerelease + build
			"rel_noprefix_pre":    {Previous: "2.0.0", Current: "2.0.1-beta.2"},  // prerelease, no prefix
			"changed_only":        {Previous: "0.9.0", Current: "0.9.1"},         // non-publishable
		},
	})

	// present maps each id expected in res.Versions to its exact detail; every
	// other component must be ABSENT (unchanged, or not versionable at all).
	present := map[string]contract.ComponentVersion{
		"rel_prefix_plain":    {Version: "1.3.0", PreviousVersion: "1.2.3", Tag: "rel/v1.3.0", IsRelease: true},
		"rel_slash_build_new": {Version: "0.1.0-rc.1+build.9", PreviousVersion: "", Tag: "svc/0.1.0-rc.1+build.9", IsRelease: true},
		"rel_noprefix_pre":    {Version: "2.0.1-beta.2", PreviousVersion: "2.0.0", Tag: "2.0.1-beta.2", IsRelease: true},
		"changed_only":        {Version: "0.9.1", PreviousVersion: "0.9.0", Tag: "d-0.9.1", IsRelease: false},
	}
	absent := []string{"unchanged", "not_versionable"}

	if len(res.Versions) != len(present) {
		t.Fatalf("versions has %d entries, want %d: %#v", len(res.Versions), len(present), res.Versions)
	}
	for id, want := range present {
		got, ok := res.Versions[id]
		if !ok {
			t.Errorf("versions[%q] absent, want %#v", id, want)
			continue
		}
		if got != want {
			t.Errorf("versions[%q] = %#v, want %#v", id, got, want)
		}
	}
	for _, id := range absent {
		if got, ok := res.Versions[id]; ok {
			t.Errorf("versions[%q] present (%#v), want absent", id, got)
		}
	}
}

// TestResolveInvalidTagFailsClosed asserts the fail-closed behaviour introduced
// with the shared compose+validate seam: when a component's tag prefix composes
// a ref git could never create, Resolve returns an error and a nil result rather
// than emitting a contract carrying an unusable tag. The whole command must fail
// — a partially valid release manifest is exactly the hazard this feature exists
// to remove.
func TestResolveInvalidTagFailsClosed(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		tagPrefix string
	}{
		{"prefix with space", "bad prefix/"},
		{"prefix forces leading dash", "-"},
		{"prefix forces double dot", ".."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := mustParse(t, `
schemaVersion: 1
components:
  - id: svc
    kind: component
    paths: ["projects/svc/**"]
    versionSource: "projects/svc/version.yaml"
    tagPrefix: "`+tc.tagPrefix+`"
    publishable: true
`)
			res, err := Resolve(m, Request{
				Base: "b", Head: "h",
				ChangedPaths:    []string{"projects/svc/version.yaml"},
				VersionAdvanced: map[string]bool{"svc": true},
				VersionValues:   map[string]VersionValue{"svc": {Previous: "1.0.0", Current: "1.1.0"}},
			})
			if err == nil {
				t.Fatalf("Resolve returned nil error for invalid tag prefix %q; want fail closed", tc.tagPrefix)
			}
			if res != nil {
				t.Errorf("Resolve returned non-nil result %#v alongside error; want nil (no half-valid contract)", res)
			}
			if !strings.Contains(err.Error(), "svc") {
				t.Errorf("error %q does not name the offending component", err)
			}
		})
	}
}

// TestResolveMissingVersionValuesFailsClosed locks the documented contract on
// Request.VersionValues: every versionChanged component must carry an entry.
// Current is composed into a git tag, so a missing entry (or one with a blank
// Current) composes an empty tag, which is not a valid ref. Resolve must fail
// closed rather than emit a component whose version strings and tag are blank —
// a consumer branching on the versions map would otherwise tag an empty ref.
func TestResolveMissingVersionValuesFailsClosed(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		values map[string]VersionValue
	}{
		{"nil map", nil},
		{"empty map", map[string]VersionValue{}},
		{"entry for a different component", map[string]VersionValue{"other": {Previous: "1.0.0", Current: "1.1.0"}}},
		{"entry present but Current blank", map[string]VersionValue{"svc": {Previous: "1.0.0", Current: ""}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := mustParse(t, `
schemaVersion: 1
components:
  - id: svc
    kind: component
    paths: ["projects/svc/**"]
    versionSource: "projects/svc/version.yaml"
    publishable: true
`)
			res, err := Resolve(m, Request{
				Base: "b", Head: "h",
				ChangedPaths:    []string{"projects/svc/version.yaml"},
				VersionAdvanced: map[string]bool{"svc": true},
				VersionValues:   tc.values,
			})
			if err == nil {
				t.Fatalf("Resolve returned nil error for missing version values; want fail closed")
			}
			if res != nil {
				t.Errorf("Resolve returned non-nil result %#v alongside error; want nil (no half-valid contract)", res)
			}
			if !strings.Contains(err.Error(), "svc") {
				t.Errorf("error %q does not name the offending component", err)
			}
		})
	}
}

// TestMultiKeyGate covers an edge gated by several evidence keys: it is blocked
// only when every key is present and negative; any missing or positive key lets
// it propagate (fail-closed).
func TestMultiKeyGate(t *testing.T) {
	t.Parallel()
	const y = `
schemaVersion: 1
components:
  - id: a
    kind: component
    paths: ["a/**"]
  - id: b
    kind: component
    paths: ["b/**"]
edges:
  - from: a
    to: b
    modes: [build]
    gatedBy: [k1, k2]
`
	m := mustParse(t, y)
	cases := []struct {
		name      string
		evidence  map[string]bool
		wantBuild []string
	}{
		{"all negative blocks", map[string]bool{"k1": false, "k2": false}, []string{"a"}},
		{"one positive propagates", map[string]bool{"k1": false, "k2": true}, []string{"a", "b"}},
		{"one missing fails closed", map[string]bool{"k1": false}, []string{"a", "b"}},
		{"no evidence fails closed", nil, []string{"a", "b"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			res := mustResolve(t, m, Request{ChangedPaths: []string{"a/x.go"}, Evidence: tc.evidence})
			assertSet(t, "build", res.Build, tc.wantBuild)
		})
	}
}

func TestResolveDeterministicOutput(t *testing.T) {
	t.Parallel()
	m := mustParse(t, comprehensiveManifest)
	req := Request{ChangedPaths: []string{"projects/lib/util.go"}}
	first := mustResolve(t, m, req)
	for i := 0; i < 5; i++ {
		got := mustResolve(t, m, req)
		if !reflect.DeepEqual(first, got) {
			t.Fatalf("resolve output not deterministic on iteration %d", i)
		}
	}
}

func TestResolveRecordsPathClassifications(t *testing.T) {
	t.Parallel()
	m := mustParse(t, comprehensiveManifest)
	res := mustResolve(t, m, Request{ChangedPaths: []string{"README.md", "projects/app/main.go", "zzz/x.txt"}})
	want := map[string]string{
		"README.md":            "docs-only",
		"projects/app/main.go": "component:app",
		"zzz/x.txt":            "unknown-global",
	}
	for path, cls := range want {
		if got := res.Reasons.Paths[path]; got != cls {
			t.Fatalf("Reasons.Paths[%q] = %q, want %q", path, got, cls)
		}
	}
	if len(res.Reasons.Components["app"]) == 0 {
		t.Fatal("expected component reasons for app")
	}
}

// TestIsChangedEmptyPath covers the empty-path guard, unreachable through
// Resolve because only versionable (non-empty source) components reach it.
func TestIsChangedEmptyPath(t *testing.T) {
	t.Parallel()
	rs := &resolver{changed: map[string]struct{}{"present": {}}}
	if rs.isChanged("") {
		t.Fatal("isChanged(empty) should be false")
	}
	if !rs.isChanged("present") {
		t.Fatal("isChanged(present) should be true")
	}
	if rs.isChanged("absent") {
		t.Fatal("isChanged(absent) should be false")
	}
}

func assertSet(t *testing.T, name string, got, want []string) {
	t.Helper()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}
