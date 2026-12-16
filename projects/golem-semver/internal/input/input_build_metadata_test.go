package input

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestParseVersionEvidenceBuildMetadata verifies that ParseVersionEvidence
// handles build-metadata suffixes (SemVer §10) correctly:
//
//   - version strings carrying +build parse and flow through without error;
//   - a change that differs only in build metadata is treated as a non-advance
//     (SemVer §10: build metadata MUST be ignored when determining version
//     precedence);
//   - a genuine version bump alongside build metadata still registers (control).
func TestParseVersionEvidenceBuildMetadata(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		pairs   []string
		want    map[string]bool
		wantErr string
	}{
		// --- Parse: version strings with build metadata are accepted ---
		{
			name:  "version with dotted build metadata parses",
			pairs: []string{"app=1.2.3+build.5,1.2.4+build.6"},
			want:  map[string]bool{"app": true},
		},
		{
			name:  "version with prerelease and build parses",
			pairs: []string{"app=1.2.3-beta+exp.sha.5114f85,1.2.3-beta+exp.sha.5114f86"},
			want:  map[string]bool{"app": false},
		},
		// --- Non-advance: only build metadata changed (§10 invariant) ---
		{
			name:  "same version different build is non-advance",
			pairs: []string{"app=1.2.3+a,1.2.3+b"},
			want:  map[string]bool{"app": false},
		},
		{
			name:  "adding build metadata is non-advance",
			pairs: []string{"app=1.2.3,1.2.3+build"},
			want:  map[string]bool{"app": false},
		},
		{
			name:  "removing build metadata is non-advance",
			pairs: []string{"app=1.2.3+build,1.2.3"},
			want:  map[string]bool{"app": false},
		},
		{
			name:  "complex build metadata change is non-advance",
			pairs: []string{"app=1.2.3+exp.sha.5114f85,1.2.3+exp.sha.aabbcc"},
			want:  map[string]bool{"app": false},
		},
		// --- Control: a genuine version bump is still an advance ---
		{
			name:  "patch bump with build metadata on old version is advance",
			pairs: []string{"app=1.2.3+a,1.2.4"},
			want:  map[string]bool{"app": true},
		},
		{
			name:  "patch bump with build metadata on both versions is advance",
			pairs: []string{"app=1.2.3+a,1.2.4+b"},
			want:  map[string]bool{"app": true},
		},
		{
			name:  "prerelease+build to release is advance",
			pairs: []string{"app=1.0.0-rc.1+build.1,1.0.0"},
			want:  map[string]bool{"app": true},
		},
		// --- New component with build metadata in initial version ---
		{
			name:  "new component with build metadata is advance",
			pairs: []string{"app=,0.1.0+build.1"},
			want:  map[string]bool{"app": true},
		},
		// --- Multiple components mixed with/without metadata ---
		{
			name: "metadata-only change and real bump as separate components",
			pairs: []string{
				"core=1.0.0+sha.abc,1.0.0+sha.def", // metadata only → non-advance
				"api=2.0.0+build.1,2.1.0",          // minor bump → advance
			},
			want: map[string]bool{"core": false, "api": true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseVersionEvidence(tt.pairs)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("ParseVersionEvidence err = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseVersionEvidence: %v", err)
			}
			gotAdvanced := make(map[string]bool, len(got))
			for id, a := range got {
				gotAdvanced[id] = a.Advanced
			}
			if !reflect.DeepEqual(gotAdvanced, tt.want) {
				t.Fatalf("ParseVersionEvidence advanced = %v, want %v", gotAdvanced, tt.want)
			}
		})
	}
}

// TestDecideAdvanceBuildMetadata confirms that version files whose `version:`
// scalar carries build metadata are compared ignoring that suffix (SemVer §10).
// It exercises the same decideAdvance code path used by VersionAdvances.
func TestDecideAdvanceBuildMetadata(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		base    string
		head    string
		want    bool
		wantErr string
	}{
		// Non-advance: metadata-only deltas
		{
			name: "metadata-only change is non-advance",
			base: "version: 1.2.3+build.1\n",
			head: "version: 1.2.3+build.2\n",
			want: false,
		},
		{
			name: "adding metadata to existing version is non-advance",
			base: "version: 1.2.3\n",
			head: "version: 1.2.3+build.1\n",
			want: false,
		},
		{
			name: "removing metadata from existing version is non-advance",
			base: "version: 1.2.3+build.1\n",
			head: "version: 1.2.3\n",
			want: false,
		},
		// Advance: genuine numeric bumps (controls)
		{
			name: "patch bump with build metadata on base is advance",
			base: "version: 1.2.3+a\n",
			head: "version: 1.2.4\n",
			want: true,
		},
		{
			name: "patch bump with build metadata on both is advance",
			base: "version: 1.2.3+a\n",
			head: "version: 1.2.4+b\n",
			want: true,
		},
		{
			name: "prerelease+build to release is advance",
			base: "version: 1.0.0-rc.1+exp.sha.5114f85\n",
			head: "version: 1.0.0\n",
			want: true,
		},
		// Error: release to prerelease is a decrease even with differing metadata
		{
			name:    "release+build to prerelease is decrease error",
			base:    "version: 1.0.0+build.1\n",
			head:    "version: 1.0.0-rc.1\n",
			wantErr: "decreased",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := decideAdvance([]byte(tc.base), true, []byte(tc.head), true)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("decideAdvance err = %v, want substring %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("decideAdvance unexpected err: %v", err)
			}
			if got.Advanced != tc.want {
				t.Fatalf("decideAdvance advanced = %v, want %v", got.Advanced, tc.want)
			}
		})
	}
}

// TestVersionAdvancesBuildMetadata exercises VersionAdvances end-to-end against
// a real git repository whose version files carry build metadata. It asserts:
//
//  1. a source file whose version changes only in the +build suffix is a
//     non-advance (SemVer §10 invariant);
//  2. a source file with a genuine numeric bump is an advance (control).
func TestVersionAdvancesBuildMetadata(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git := func(args ...string) string { return runGit(t, dir, args...) }
	git("init", "-q", "-b", "main")
	git("config", "user.email", "t@e.st")
	git("config", "user.name", "tester")

	// Base commit: both version files carry build metadata.
	writeFile(t, filepath.Join(dir, "app.yaml"), "version: 1.0.0+build.1\n")
	writeFile(t, filepath.Join(dir, "lib.yaml"), "version: 2.0.0+sha.abc123\n")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	base := strings.TrimSpace(git("rev-parse", "HEAD"))

	git("checkout", "-q", "-b", "feature")
	// app: metadata-only change — must NOT be an advance.
	writeFile(t, filepath.Join(dir, "app.yaml"), "version: 1.0.0+build.2\n")
	// lib: genuine minor bump (no metadata) — MUST be an advance.
	writeFile(t, filepath.Join(dir, "lib.yaml"), "version: 2.1.0\n")
	git("add", "-A")
	git("commit", "-q", "-m", "feature: bump lib, update app build stamp")
	head := strings.TrimSpace(git("rev-parse", "HEAD"))

	sources := map[string]string{"app": "app.yaml", "lib": "lib.yaml"}
	got, err := VersionAdvances(dir, base, head, sources)
	if err != nil {
		t.Fatalf("VersionAdvances: %v", err)
	}
	want := map[string]Advance{
		"app": {Advanced: false, Previous: "1.0.0+build.1", Current: "1.0.0+build.2"},
		"lib": {Advanced: true, Previous: "2.0.0+sha.abc123", Current: "2.1.0"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("VersionAdvances = %v, want %v", got, want)
	}
}
