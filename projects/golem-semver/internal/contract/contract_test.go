package contract

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestNewResultEmptiesNonNil(t *testing.T) {
	t.Parallel()
	r := NewResult()
	if r.SchemaVersion != SchemaVersion {
		t.Fatalf("SchemaVersion = %d, want %d", r.SchemaVersion, SchemaVersion)
	}
	var buf bytes.Buffer
	if err := r.Write(&buf); err != nil {
		t.Fatalf("Write: %v", err)
	}
	// Empty slices/maps must encode as [] / {} rather than null.
	for _, token := range []string{"null"} {
		if strings.Contains(buf.String(), token) {
			t.Fatalf("encoded empty result contains %q: %s", token, buf.String())
		}
	}
	for _, key := range []string{`"changedPaths": []`, `"missingBumps": []`, `"components": {}`, `"paths": {}`, `"versions": {}`} {
		if !strings.Contains(buf.String(), key) {
			t.Fatalf("encoded result missing %q: %s", key, buf.String())
		}
	}
}

func TestNormalizeSortsAndDedupes(t *testing.T) {
	t.Parallel()
	r := NewResult()
	r.Build = []string{"b", "a", "b", "c"}
	r.Test = []string{"z", "z"}
	r.Version = []string{"v2", "v1"}
	r.VersionChanged = []string{"c1"}
	r.Release = []string{"r2", "r1"}
	r.ChangedPaths = []string{"p2", "p1", "p1"}
	r.Validation.MissingBumps = []string{"m2", "m1"}
	r.Validation.UnjustifiedBumps = []string{"u1", "u1"}
	r.Reasons.Components["x"] = []string{"reason-b", "reason-a", "reason-a"}

	r.Normalize()

	assertEqual(t, "build", r.Build, []string{"a", "b", "c"})
	assertEqual(t, "changedPaths", r.ChangedPaths, []string{"p1", "p2"})
	assertEqual(t, "missingBumps", r.Validation.MissingBumps, []string{"m1", "m2"})
	assertEqual(t, "unjustifiedBumps", r.Validation.UnjustifiedBumps, []string{"u1"})
	assertEqual(t, "reasons[x]", r.Reasons.Components["x"], []string{"reason-a", "reason-b"})

	// Idempotent: a second Normalize yields the same slices.
	before := append([]string(nil), r.Build...)
	r.Normalize()
	assertEqual(t, "build idempotent", r.Build, before)
}

func TestWriteDeterministicBytes(t *testing.T) {
	t.Parallel()
	build := func() *Result {
		r := NewResult()
		r.Base, r.Head = "base", "head"
		r.Build = []string{"c", "a", "b"}
		return r
	}
	var a, b bytes.Buffer
	if err := build().Write(&a); err != nil {
		t.Fatalf("Write a: %v", err)
	}
	if err := build().Write(&b); err != nil {
		t.Fatalf("Write b: %v", err)
	}
	if a.String() != b.String() {
		t.Fatalf("Write not deterministic:\n%s\n---\n%s", a.String(), b.String())
	}
	// Ensure the emitted JSON is valid and round-trips.
	var got Result
	if err := json.Unmarshal(a.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	assertEqual(t, "roundtrip build", got.Build, []string{"a", "b", "c"})
}

// TestWriteVersionsDeterministic confirms the additive versions map serialises
// deterministically (sorted keys) and byte-identically across repeated writes,
// even though Go map iteration order is randomised. It also asserts every
// ComponentVersion field is emitted and that keys appear in sorted order.
func TestWriteVersionsDeterministic(t *testing.T) {
	t.Parallel()
	build := func() *Result {
		r := NewResult()
		r.VersionChanged = []string{"mytool", "api", "lib"}
		r.Release = []string{"mytool", "api"}
		r.Versions = map[string]ComponentVersion{
			"mytool": {Version: "0.3.2", PreviousVersion: "0.3.1", Tag: "mytool/v0.3.2", IsRelease: true},
			"api":    {Version: "1.3.0", PreviousVersion: "1.2.0", Tag: "api/v1.3.0", IsRelease: true},
			"lib":    {Version: "2.1.0", PreviousVersion: "2.0.0", Tag: "2.1.0", IsRelease: false},
		}
		return r
	}
	var a, b bytes.Buffer
	if err := build().Write(&a); err != nil {
		t.Fatalf("Write a: %v", err)
	}
	if err := build().Write(&b); err != nil {
		t.Fatalf("Write b: %v", err)
	}
	if a.String() != b.String() {
		t.Fatalf("versions Write not deterministic:\n%s\n---\n%s", a.String(), b.String())
	}
	// encoding/json sorts string map keys: api < lib < mytool. Scope the search to
	// the versions object — it is the last field, and the earlier
	// versionChanged/release arrays are sorted by Normalize, so an unscoped
	// search would find those first and pass regardless of the map's key order.
	out := a.String()
	vi := strings.Index(out, `"versions"`)
	if vi < 0 {
		t.Fatalf("versions object absent from output:\n%s", out)
	}
	vers := out[vi:]
	if i, j, k := strings.Index(vers, `"api"`), strings.Index(vers, `"lib"`), strings.Index(vers, `"mytool"`); i >= j || j >= k {
		t.Fatalf("versions keys not in sorted order: api=%d lib=%d mytool=%d\n%s", i, j, k, out)
	}
	for _, frag := range []string{`"version": "0.3.2"`, `"previousVersion": "0.3.1"`, `"tag": "mytool/v0.3.2"`, `"isRelease": true`, `"isRelease": false`} {
		if !strings.Contains(out, frag) {
			t.Fatalf("versions JSON missing %q:\n%s", frag, out)
		}
	}
	// Round-trips back into the typed shape.
	var got Result
	if err := json.Unmarshal(a.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Versions["mytool"] != (ComponentVersion{Version: "0.3.2", PreviousVersion: "0.3.1", Tag: "mytool/v0.3.2", IsRelease: true}) {
		t.Fatalf("roundtrip versions[mytool] = %#v", got.Versions["mytool"])
	}
}

// failWriter returns an error after allowing n successful writes.
type failWriter struct{ remaining int }

func (w *failWriter) Write(p []byte) (int, error) {
	if w.remaining <= 0 {
		return 0, errors.New("boom")
	}
	w.remaining--
	return len(p), nil
}

func TestWritePropagatesEncodeError(t *testing.T) {
	t.Parallel()
	r := NewResult()
	if r.Write(&failWriter{remaining: 0}) == nil {
		t.Fatal("Write to failing writer should return an error")
	}
}

func TestSortedUniqueEmpty(t *testing.T) {
	t.Parallel()
	got := sortedUnique(nil)
	if got == nil || len(got) != 0 {
		t.Fatalf("sortedUnique(nil) = %#v, want non-nil empty", got)
	}
}

func assertEqual(t *testing.T, name string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%s = %v, want %v", name, got, want)
		}
	}
}
