package contract

import (
	"bytes"
	"strings"
	"testing"
)

// goldenContract is the exact, byte-for-byte JSON a realistic multi-component
// release resolves to. It is asserted verbatim (not field-by-field) so that any
// change to the public contract — a renamed key, a reordered field, a dropped
// suffix, a trimmed tag prefix, an empty collection turning into null, or the
// additive versions object perturbing an existing key — fails loudly and
// visibly. The fixture deliberately exercises the risky permutations of the
// versions map: a tag prefix ending in "/" and one ending in "-" (must not be
// trimmed), build metadata and prerelease suffixes (must survive verbatim), a
// brand-new component (empty previousVersion), and a non-publishable
// versionChanged unit (isRelease:false).
const goldenContract = `{
  "schemaVersion": 1,
  "base": "origin/master",
  "head": "HEAD",
  "changedPaths": [
    "projects/lib/version.yaml",
    "projects/svc/version.yaml",
    "projects/tool/version.yaml"
  ],
  "build": [
    "lib",
    "svc",
    "tool"
  ],
  "test": [
    "lib",
    "svc",
    "tool"
  ],
  "version": [
    "svc"
  ],
  "versionChanged": [
    "lib",
    "svc",
    "tool"
  ],
  "release": [
    "svc",
    "tool"
  ],
  "fullBuild": false,
  "fullBuildReason": "",
  "validation": {
    "missingBumps": [],
    "unjustifiedBumps": [
      "lib"
    ]
  },
  "reasons": {
    "components": {
      "svc": [
        "path:projects/svc/**"
      ]
    },
    "paths": {
      "projects/svc/version.yaml": "component:svc"
    }
  },
  "versions": {
    "lib": {
      "version": "2.1.0",
      "previousVersion": "2.0.0",
      "tag": "2.1.0",
      "isRelease": false
    },
    "svc": {
      "version": "1.4.0+build.9",
      "previousVersion": "1.3.0",
      "tag": "svc/1.4.0+build.9",
      "isRelease": true
    },
    "tool": {
      "version": "0.1.0-rc.1",
      "previousVersion": "",
      "tag": "tool-0.1.0-rc.1",
      "isRelease": true
    }
  }
}
`

// goldenResult builds the Result whose serialisation is goldenContract. It is a
// function (not a shared value) so each call produces an independent instance,
// letting the determinism assertion compare two separate builds.
func goldenResult() *Result {
	r := NewResult()
	r.Base, r.Head = "origin/master", "HEAD"
	r.ChangedPaths = []string{
		"projects/svc/version.yaml",
		"projects/lib/version.yaml",
		"projects/tool/version.yaml",
	}
	r.Build = []string{"lib", "svc", "tool"}
	r.Test = []string{"lib", "svc", "tool"}
	r.Version = []string{"svc"}
	r.VersionChanged = []string{"lib", "svc", "tool"}
	r.Release = []string{"svc", "tool"}
	r.Validation.UnjustifiedBumps = []string{"lib"}
	r.Reasons.Components = map[string][]string{"svc": {"path:projects/svc/**"}}
	r.Reasons.Paths = map[string]string{"projects/svc/version.yaml": "component:svc"}
	r.Versions = map[string]ComponentVersion{
		"svc":  {Version: "1.4.0+build.9", PreviousVersion: "1.3.0", Tag: "svc/1.4.0+build.9", IsRelease: true},
		"tool": {Version: "0.1.0-rc.1", PreviousVersion: "", Tag: "tool-0.1.0-rc.1", IsRelease: true},
		"lib":  {Version: "2.1.0", PreviousVersion: "2.0.0", Tag: "2.1.0", IsRelease: false},
	}
	return r
}

// TestWriteGoldenContract locks the entire public JSON contract to a byte-exact
// golden. It is the primary guard that the additive versions object leaves every
// pre-existing key untouched and that version/tag strings are emitted verbatim.
func TestWriteGoldenContract(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	if err := goldenResult().Write(&buf); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if got := buf.String(); got != goldenContract {
		t.Fatalf("contract JSON drift.\n--- got ---\n%s\n--- want ---\n%s", got, goldenContract)
	}
}

// TestWriteGoldenContractDeterministic writes the same realistic result twice
// and asserts byte-identical output, proving the versions map (Go map iteration
// order is randomised) and every other collection serialise stably.
func TestWriteGoldenContractDeterministic(t *testing.T) {
	t.Parallel()
	var a, b bytes.Buffer
	if err := goldenResult().Write(&a); err != nil {
		t.Fatalf("Write a: %v", err)
	}
	if err := goldenResult().Write(&b); err != nil {
		t.Fatalf("Write b: %v", err)
	}
	if a.String() != b.String() {
		t.Fatalf("non-deterministic output:\n%s\n---\n%s", a.String(), b.String())
	}
}

// TestGoldenContractNoNormalisation guards specifically against value mangling
// that a struct-level comparison would miss: a tag prefix's trailing separator
// must survive and prerelease/build suffixes must not be stripped.
func TestGoldenContractNoNormalisation(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	if err := goldenResult().Write(&buf); err != nil {
		t.Fatalf("Write: %v", err)
	}
	out := buf.String()
	for _, verbatim := range []string{
		`"tag": "svc/1.4.0+build.9"`, // trailing "/" kept; +build kept
		`"tag": "tool-0.1.0-rc.1"`,   // trailing "-" kept; -rc.1 kept
		`"version": "1.4.0+build.9"`,
		`"version": "0.1.0-rc.1"`,
		`"previousVersion": ""`, // brand-new component: explicit empty, not null
	} {
		if !strings.Contains(out, verbatim) {
			t.Errorf("emitted contract lost verbatim value %q:\n%s", verbatim, out)
		}
	}
}
