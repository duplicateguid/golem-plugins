package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// validManifest is a minimal, structurally sound manifest used as a baseline.
const validManifest = `
schemaVersion: 1
docsPaths:
  - "**/*.md"
globalPaths:
  - "go.work"
components:
  - id: lib
    kind: component
    paths:
      - "projects/lib/**"
    buildable: true
    publishable: false
  - id: app
    kind: component
    paths:
      - "projects/app/**"
    versionSource: "projects/app/version.yaml"
    publishable: true
    compatibility:
      - lib
  - id: chart
    kind: component
    paths:
      - "helm-charts/app/**"
    versionSource: "helm-charts/app/Chart.yaml"
    publishable: true
  - id: mirror
    kind: component
    paths:
      - "helm-charts/mirror/**"
    versionSource: "helm-charts/mirror/manifest.yaml"
    buildable: false
    publishable: true
    versionSourceIsContent: true
  - id: stack
    kind: aggregate
    versionSource: "version.yaml"
    publishable: true
    versionSourceIsContent: true
edges:
  - from: lib
    to: app
    modes: [build, test, version]
  - from: app
    to: chart
    modes: [test]
    gatedBy: [generatedSchema]
`

func TestParseValid(t *testing.T) {
	t.Parallel()
	m, err := Parse([]byte(validManifest))
	if err != nil {
		t.Fatalf("Parse valid manifest: %v", err)
	}
	if m.SchemaVersion != ManifestSchemaVersion {
		t.Fatalf("schemaVersion = %d, want %d", m.SchemaVersion, ManifestSchemaVersion)
	}
	if len(m.Components) != 5 || len(m.Edges) != 2 {
		t.Fatalf("got %d components / %d edges", len(m.Components), len(m.Edges))
	}
}

func TestComponentLookup(t *testing.T) {
	t.Parallel()
	m, err := Parse([]byte(validManifest))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if c, ok := m.Component("app"); !ok || c.ID != "app" {
		t.Fatalf("Component(app) = %+v, %v", c, ok)
	}
	if _, ok := m.Component("missing"); ok {
		t.Fatal("Component(missing) unexpectedly found")
	}
}

func TestParseTagPrefix(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		yaml string
		want string
	}{
		{
			"prefix present",
			"schemaVersion: 1\ncomponents:\n  - id: a\n    kind: component\n    paths: [x]\n    versionSource: projects/a/version.yaml\n    tagPrefix: a/v\n",
			"a/v",
		},
		{
			"prefix absent defaults empty",
			"schemaVersion: 1\ncomponents:\n  - id: a\n    kind: component\n    paths: [x]\n    versionSource: projects/a/version.yaml\n",
			"",
		},
		{
			"prefix explicitly empty",
			"schemaVersion: 1\ncomponents:\n  - id: a\n    kind: component\n    paths: [x]\n    versionSource: projects/a/version.yaml\n    tagPrefix: \"\"\n",
			"",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m, err := Parse([]byte(tc.yaml))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			c, ok := m.Component("a")
			if !ok {
				t.Fatal("component a not found")
			}
			if c.TagPrefix != tc.want {
				t.Errorf("TagPrefix = %q, want %q", c.TagPrefix, tc.want)
			}
		})
	}
}

func TestVersionable(t *testing.T) {
	t.Parallel()
	if (Component{}).Versionable() {
		t.Fatal("empty component should not be versionable")
	}
	if !(Component{VersionSource: "v.yaml"}).Versionable() {
		t.Fatal("component with version source should be versionable")
	}
}

func TestIsBuildable(t *testing.T) {
	t.Parallel()
	trueVal, falseVal := true, false
	cases := []struct {
		name string
		comp Component
		want bool
	}{
		{"component default builds", Component{Kind: KindComponent}, true},
		{"aggregate default does not build", Component{Kind: KindAggregate}, false},
		{"explicit false wins over component default", Component{Kind: KindComponent, Buildable: &falseVal}, false},
		{"explicit true wins over aggregate default", Component{Kind: KindAggregate, Buildable: &trueVal}, true},
		{"unknown kind default does not build", Component{Kind: Kind("bogus")}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.comp.IsBuildable(); got != tc.want {
				t.Fatalf("IsBuildable() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLoad(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "components.yaml")
	if err := os.WriteFile(path, []byte(validManifest), 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if _, err := Load(path); err != nil {
		t.Fatalf("Load valid: %v", err)
	}
	if _, err := Load(filepath.Join(dir, "does-not-exist.yaml")); err == nil {
		t.Fatal("Load of missing file should fail")
	}
}

func TestParseErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		yaml string
		want string
	}{
		{"malformed yaml", "schemaVersion: [unterminated", "parse manifest"},
		{"unknown field", "schemaVersion: 1\nbogusField: true\ncomponents:\n  - id: a\n    kind: component\n    paths: [x]\n", "parse manifest"},
		{"bad schema version", "schemaVersion: 2\ncomponents:\n  - id: a\n    kind: component\n    paths: [x]\n", "unsupported manifest schemaVersion"},
		{"no components", "schemaVersion: 1\ncomponents: []\n", "no components"},
		{"empty id", "schemaVersion: 1\ncomponents:\n  - id: \"\"\n    kind: component\n    paths: [x]\n", "empty id"},
		{"duplicate id", "schemaVersion: 1\ncomponents:\n  - id: a\n    kind: component\n    paths: [x]\n  - id: a\n    kind: component\n    paths: [y]\n", "duplicate component id"},
		{"invalid kind", "schemaVersion: 1\ncomponents:\n  - id: a\n    kind: bogus\n    paths: [x]\n", "invalid kind"},
		{"no paths", "schemaVersion: 1\ncomponents:\n  - id: a\n    kind: component\n    paths: []\n", "has no paths"},
		{"aggregate without version source", "schemaVersion: 1\ncomponents:\n  - id: a\n    kind: aggregate\n", "must declare a versionSource"},
		{"unknown compatibility", "schemaVersion: 1\ncomponents:\n  - id: a\n    kind: component\n    paths: [x]\n    compatibility: [missing]\n", "unknown component"},
		{"edge unknown from", "schemaVersion: 1\ncomponents:\n  - id: a\n    kind: component\n    paths: [x]\nedges:\n  - from: z\n    to: a\n    modes: [build]\n", "unknown from-component"},
		{"edge unknown to", "schemaVersion: 1\ncomponents:\n  - id: a\n    kind: component\n    paths: [x]\nedges:\n  - from: a\n    to: z\n    modes: [build]\n", "unknown to-component"},
		{"edge self loop", "schemaVersion: 1\ncomponents:\n  - id: a\n    kind: component\n    paths: [x]\nedges:\n  - from: a\n    to: a\n    modes: [build]\n", "self-loop"},
		{"edge no modes", "schemaVersion: 1\ncomponents:\n  - id: a\n    kind: component\n    paths: [x]\n  - id: b\n    kind: component\n    paths: [y]\nedges:\n  - from: a\n    to: b\n    modes: []\n", "has no modes"},
		{"edge invalid mode", "schemaVersion: 1\ncomponents:\n  - id: a\n    kind: component\n    paths: [x]\n  - id: b\n    kind: component\n    paths: [y]\nedges:\n  - from: a\n    to: b\n    modes: [bogus]\n", "invalid mode"},
		{"edge empty gate key", "schemaVersion: 1\ncomponents:\n  - id: a\n    kind: component\n    paths: [x]\n  - id: b\n    kind: component\n    paths: [y]\nedges:\n  - from: a\n    to: b\n    modes: [build]\n    gatedBy: [\"\"]\n", "empty gate key"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := Parse([]byte(tc.yaml))
			if err == nil {
				t.Fatalf("Parse(%s) expected error containing %q", tc.name, tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Parse(%s) error = %q, want substring %q", tc.name, err.Error(), tc.want)
			}
		})
	}
}

// TestArbitraryGateKeysAccepted asserts that any non-empty evidence key names —
// which are opaque consumer data — validate, including multiple keys per edge.
func TestArbitraryGateKeysAccepted(t *testing.T) {
	t.Parallel()
	y := "schemaVersion: 1\ncomponents:\n  - id: a\n    kind: component\n    paths: [x]\n  - id: b\n    kind: component\n    paths: [y]\nedges:\n  - from: a\n    to: b\n    modes: [build]\n    gatedBy: [anythingGoes, another.key]\n"
	if _, err := Parse([]byte(y)); err != nil {
		t.Fatalf("Parse with arbitrary gate keys: %v", err)
	}
}
