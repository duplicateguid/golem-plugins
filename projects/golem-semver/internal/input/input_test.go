package input

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseEvidence(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		in      []string
		want    map[string]bool
		wantErr string
	}{
		{"nil is nil", nil, nil, ""},
		{"blank entries yield nil", []string{"", "   "}, nil, ""},
		{"valid pairs", []string{"a=true", "b=0"}, map[string]bool{"a": true, "b": false}, ""},
		{"whitespace trimmed", []string{"  k = TRUE "}, map[string]bool{"k": true}, ""},
		{"duplicate last wins", []string{"k=true", "k=false"}, map[string]bool{"k": false}, ""},
		{"missing equals", []string{"bogus"}, nil, "want key=bool"},
		{"empty key", []string{"=true"}, nil, "empty key"},
		{"bad bool", []string{"k=notabool"}, nil, "invalid evidence bool"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseEvidence(tc.in)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("ParseEvidence(%v) err = %v, want substring %q", tc.in, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseEvidence(%v) unexpected err: %v", tc.in, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ParseEvidence(%v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestChangedPathsFromFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "paths.txt")
	writeFile(t, path, "a/x.go\n\n  b/y.go  \n")
	got, err := ChangedPaths(Options{ChangedPathsFile: path}, nil)
	if err != nil {
		t.Fatalf("ChangedPaths: %v", err)
	}
	if want := []string{"a/x.go", "b/y.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ChangedPaths = %v, want %v", got, want)
	}
}

func TestChangedPathsFromStdin(t *testing.T) {
	t.Parallel()
	got, err := ChangedPaths(Options{ChangedPathsFile: "-"}, strings.NewReader("only/one.go\n"))
	if err != nil {
		t.Fatalf("ChangedPaths stdin: %v", err)
	}
	if want := []string{"only/one.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ChangedPaths stdin = %v, want %v", got, want)
	}
}

func TestChangedPathsMissingRange(t *testing.T) {
	t.Parallel()
	_, err := ChangedPaths(Options{Base: "", Head: ""}, nil)
	if !errors.Is(err, ErrMissingRange) {
		t.Fatalf("ChangedPaths err = %v, want ErrMissingRange", err)
	}
}

func TestChangedPathsFileReadError(t *testing.T) {
	t.Parallel()
	_, err := ChangedPaths(Options{ChangedPathsFile: filepath.Join(t.TempDir(), "nope.txt")}, nil)
	if err == nil || !strings.Contains(err.Error(), "read changed paths") {
		t.Fatalf("err = %v, want read changed paths", err)
	}
}

// TestGitChangedPathsRenameAndMergeBase builds a real repository with a diverged
// base branch and a rename, asserting that (1) --no-renames surfaces both the
// deleted source and the added destination, and (2) three-dot semantics diff
// against the merge base so base-only commits are excluded.
func TestGitChangedPathsRenameAndMergeBase(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git := func(args ...string) string { return runGit(t, dir, args...) }

	git("init", "-q", "-b", "main")
	git("config", "user.email", "t@e.st")
	git("config", "user.name", "tester")
	writeFile(t, filepath.Join(dir, "old.txt"), "content\n")
	writeFile(t, filepath.Join(dir, "keep.txt"), "keep\n")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	base := strings.TrimSpace(git("rev-parse", "HEAD"))

	// Diverge base independently: a commit on main that must NOT appear in the
	// three-dot diff against the feature head.
	writeFile(t, filepath.Join(dir, "base-only.txt"), "later\n")
	git("add", "-A")
	git("commit", "-q", "-m", "base advances")

	// Feature branch from the original base: rename old.txt -> new.txt.
	git("checkout", "-q", base)
	git("checkout", "-q", "-b", "feature")
	git("mv", "old.txt", "new.txt")
	git("commit", "-q", "-m", "rename")
	head := strings.TrimSpace(git("rev-parse", "HEAD"))

	got, err := gitChangedPathsIn(dir, base, head)
	if err != nil {
		t.Fatalf("gitChangedPathsIn: %v", err)
	}
	set := map[string]bool{}
	for _, p := range got {
		set[p] = true
	}
	if !set["old.txt"] || !set["new.txt"] {
		t.Fatalf("rename should surface both old.txt and new.txt, got %v", got)
	}
	if set["base-only.txt"] {
		t.Fatalf("merge-base diff must exclude base-only.txt, got %v", got)
	}
}

func TestGitChangedPathsError(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	if _, err := gitChangedPathsIn(dir, "nope", "alsonope"); err == nil {
		t.Fatal("expected error diffing unknown revisions")
	}
}

func TestValidateRevision(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		rev     string
		wantErr string
	}{
		{"sha", "0a2884e", ""},
		{"branch path", "origin/main", ""},
		{"selector", "HEAD~2^{commit}", ""},
		{"tag", "v1.2.3", ""},
		{"empty", "", "is empty"},
		{"leading dash is option injection", "--output=/etc/passwd", "may not begin with '-'"},
		{"shell metachar", "HEAD;rm -rf", "unsupported characters"},
		{"space", "a b", "unsupported characters"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := validateRevision("base", tc.rev)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("validateRevision(%q) unexpected err: %v", tc.rev, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("validateRevision(%q) err = %v, want substring %q", tc.rev, err, tc.wantErr)
			}
		})
	}
}

// TestGitChangedPathsRejectsUnsafeRevision confirms the git seam refuses an
// unsafe revision before spawning the subprocess, for both base and head.
func TestGitChangedPathsRejectsUnsafeRevision(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	if _, err := gitChangedPathsIn(dir, "--evil", "HEAD"); err == nil {
		t.Fatal("expected base validation to reject an option-like revision")
	}
	if _, err := gitChangedPathsIn(dir, "HEAD", "bad rev"); err == nil {
		t.Fatal("expected head validation to reject an unsafe revision")
	}
}

// TestChangedPathsViaGitCWD exercises the ChangedPaths git branch (no file seam,
// base+head supplied) by running in a real repo via the working directory.
func TestChangedPathsViaGitCWD(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "-b", "main")
	runGit(t, dir, "config", "user.email", "t@e.st")
	runGit(t, dir, "config", "user.name", "tester")
	writeFile(t, filepath.Join(dir, "seed.txt"), "seed\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "seed")
	base := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))
	writeFile(t, filepath.Join(dir, "added.txt"), "added\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "add")
	head := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))

	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")
	t.Chdir(dir)
	got, err := ChangedPaths(Options{Base: base, Head: head}, nil)
	if err != nil {
		t.Fatalf("ChangedPaths via git: %v", err)
	}
	if want := []string{"added.txt"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ChangedPaths via git = %v, want %v", got, want)
	}
}

func TestParseVersionEvidence(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		pairs     []string
		want      map[string]Advance
		wantErr   string
		wantUsBad bool // true => structural usage error expected
	}{
		{name: "empty is nil", pairs: nil, want: nil},
		{name: "blank entries ignored", pairs: []string{"", "  "}, want: nil},
		{name: "patch advance", pairs: []string{"app=1.2.3,1.2.4"}, want: map[string]Advance{"app": {Advanced: true, Previous: "1.2.3", Current: "1.2.4"}}},
		{name: "minor advance", pairs: []string{"app=1.2.3,1.3.0"}, want: map[string]Advance{"app": {Advanced: true, Previous: "1.2.3", Current: "1.3.0"}}},
		{name: "major advance", pairs: []string{"app=1.2.3,2.0.0"}, want: map[string]Advance{"app": {Advanced: true, Previous: "1.2.3", Current: "2.0.0"}}},
		{name: "v-prefixed advance canonicalises", pairs: []string{"app=v1.0.0,v1.0.1"}, want: map[string]Advance{"app": {Advanced: true, Previous: "1.0.0", Current: "1.0.1"}}},
		{name: "same version not advance", pairs: []string{"app=1.2.3,1.2.3"}, want: map[string]Advance{"app": {Advanced: false, Previous: "1.2.3", Current: "1.2.3"}}},
		{name: "prerelease precedes release", pairs: []string{"app=1.0.0-rc.1,1.0.0"}, want: map[string]Advance{"app": {Advanced: true, Previous: "1.0.0-rc.1", Current: "1.0.0"}}},
		{name: "release does not advance to prerelease", pairs: []string{"app=1.0.0,1.0.0-rc.1"}, wantErr: "decreased"},
		{name: "new component absent base", pairs: []string{"app=,0.1.0"}, want: map[string]Advance{"app": {Advanced: true, Previous: "", Current: "0.1.0"}}},
		{name: "multiple components", pairs: []string{"app=1.0.0,1.0.1", "lib=2.0.0,2.0.0"}, want: map[string]Advance{"app": {Advanced: true, Previous: "1.0.0", Current: "1.0.1"}, "lib": {Advanced: false, Previous: "2.0.0", Current: "2.0.0"}}},
		{name: "decrease errors", pairs: []string{"app=1.2.3,1.2.2"}, wantErr: "decreased"},
		{name: "invalid old errors", pairs: []string{"app=notsemver,1.0.0"}, wantErr: "old version"},
		{name: "invalid new errors", pairs: []string{"app=1.0.0,notsemver"}, wantErr: "new version"},
		{name: "missing equals is usage", pairs: []string{"apponly"}, wantErr: "want componentID=old,new", wantUsBad: true},
		{name: "missing comma is usage", pairs: []string{"app=1.0.0"}, wantErr: "want componentID=old,new", wantUsBad: true},
		{name: "empty id is usage", pairs: []string{"=1.0.0,1.0.1"}, wantErr: "empty component id", wantUsBad: true},
		{name: "empty new is usage", pairs: []string{"app=1.0.0,"}, wantErr: "empty new version", wantUsBad: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseVersionEvidence(tt.pairs)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("ParseVersionEvidence err = %v, want containing %q", err, tt.wantErr)
				}
				if IsVersionEvidenceUsage(err) != tt.wantUsBad {
					t.Fatalf("IsVersionEvidenceUsage = %v, want %v (err %v)", IsVersionEvidenceUsage(err), tt.wantUsBad, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseVersionEvidence: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseVersionEvidence = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestVersionEvidenceUsageErrorUnwraps confirms a structural usage error wraps
// its cause, so errors.As/errors.Is can traverse it even when nested.
func TestVersionEvidenceUsageErrorUnwraps(t *testing.T) {
	t.Parallel()
	_, err := ParseVersionEvidence([]string{"bogus"})
	if err == nil {
		t.Fatal("ParseVersionEvidence(bogus) err = nil, want usage error")
	}
	wrapped := fmt.Errorf("context: %w", err)
	if !IsVersionEvidenceUsage(wrapped) {
		t.Fatalf("IsVersionEvidenceUsage(wrapped) = false, want true")
	}
	if errors.Unwrap(err) == nil {
		t.Fatalf("errors.Unwrap(usage err) = nil, want the underlying cause")
	}
}

func TestDecideAdvance(t *testing.T) {
	t.Parallel()
	const v100 = "version: 1.0.0\n"
	const v101 = "version: 1.0.1\n"
	cases := []struct {
		name    string
		base    string
		baseOK  bool
		head    string
		headOK  bool
		want    Advance
		wantErr string
	}{
		{name: "new component advances", head: v100, headOK: true, want: Advance{Advanced: true, Current: "1.0.0"}},
		{name: "new component with invalid version errors", head: "version: nope\n", headOK: true, wantErr: "invalid version"},
		{name: "deleted is not an advance", base: v100, baseOK: true, want: Advance{}},
		{name: "increase advances", base: v100, baseOK: true, head: v101, headOK: true, want: Advance{Advanced: true, Previous: "1.0.0", Current: "1.0.1"}},
		{name: "equal does not advance", base: v100, baseOK: true, head: v100, headOK: true, want: Advance{Previous: "1.0.0", Current: "1.0.0"}},
		{name: "decrease errors", base: v101, baseOK: true, head: v100, headOK: true, wantErr: "decreased"},
		{name: "absent both errors", wantErr: "not found"},
		{name: "invalid base errors", base: "name: foo\n", baseOK: true, head: v100, headOK: true, wantErr: "no version"},
		{name: "invalid head errors", base: v100, baseOK: true, head: "name: foo\n", headOK: true, wantErr: "no version"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := decideAdvance([]byte(tc.base), tc.baseOK, []byte(tc.head), tc.headOK)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("decideAdvance err = %v, want substring %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("decideAdvance unexpected err: %v", err)
			}
			if got != tc.want {
				t.Fatalf("decideAdvance = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestVersionAdvances exercises the git oracle end to end against a real repo:
// a merge-base comparison, a genuine bump, an untouched-but-passed source and a
// new file. It also confirms an empty source set skips git entirely.
func TestVersionAdvances(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git := func(args ...string) string { return runGit(t, dir, args...) }
	git("init", "-q", "-b", "main")
	git("config", "user.email", "t@e.st")
	git("config", "user.name", "tester")
	writeFile(t, filepath.Join(dir, "app.yaml"), "version: 1.0.0\n")
	writeFile(t, filepath.Join(dir, "same.yaml"), "version: 2.0.0\n")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	base := strings.TrimSpace(git("rev-parse", "HEAD"))

	// A commit that advances base independently; the three-dot merge base must
	// exclude it from the comparison.
	writeFile(t, filepath.Join(dir, "app.yaml"), "version: 9.9.9\n")
	git("add", "-A")
	git("commit", "-q", "-m", "base advances")

	git("checkout", "-q", base)
	git("checkout", "-q", "-b", "feature")
	writeFile(t, filepath.Join(dir, "app.yaml"), "version: 1.1.0\n") // real bump
	writeFile(t, filepath.Join(dir, "new.yaml"), "version: 0.1.0\n") // new file
	git("add", "-A")
	git("commit", "-q", "-m", "feature bump")
	head := strings.TrimSpace(git("rev-parse", "HEAD"))

	sources := map[string]string{"app": "app.yaml", "same": "same.yaml", "new": "new.yaml"}
	got, err := VersionAdvances(dir, base, head, sources)
	if err != nil {
		t.Fatalf("VersionAdvances: %v", err)
	}
	want := map[string]Advance{
		"app":  {Advanced: true, Previous: "1.0.0", Current: "1.1.0"},
		"same": {Advanced: false, Previous: "2.0.0", Current: "2.0.0"},
		"new":  {Advanced: true, Previous: "", Current: "0.1.0"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("VersionAdvances = %v, want %v (merge base must be used for app)", got, want)
	}

	empty, err := VersionAdvances(dir, base, head, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("VersionAdvances(nil sources) = %v, %v; want empty map", empty, err)
	}
}

// TestVersionAdvancesDecreaseErrors confirms a decreasing version is a hard
// error rather than a silent non-advance.
func TestVersionAdvancesDecreaseErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git := func(args ...string) string { return runGit(t, dir, args...) }
	git("init", "-q", "-b", "main")
	git("config", "user.email", "t@e.st")
	git("config", "user.name", "tester")
	writeFile(t, filepath.Join(dir, "v.yaml"), "version: 2.0.0\n")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	base := strings.TrimSpace(git("rev-parse", "HEAD"))
	writeFile(t, filepath.Join(dir, "v.yaml"), "version: 1.0.0\n")
	git("add", "-A")
	git("commit", "-q", "-m", "downgrade")
	head := strings.TrimSpace(git("rev-parse", "HEAD"))

	_, err := VersionAdvances(dir, base, head, map[string]string{"c": "v.yaml"})
	if err == nil || !strings.Contains(err.Error(), "decreased") {
		t.Fatalf("VersionAdvances err = %v, want decreased", err)
	}
}

func TestVersionAdvancesRejectsUnsafeRevisions(t *testing.T) {
	t.Parallel()
	sources := map[string]string{"c": "v.yaml"}
	if _, err := VersionAdvances(t.TempDir(), "--evil", "HEAD", sources); err == nil {
		t.Fatal("expected base validation to reject an option-like revision")
	}
	if _, err := VersionAdvances(t.TempDir(), "HEAD", "bad rev", sources); err == nil {
		t.Fatal("expected head validation to reject an unsafe revision")
	}
}

func TestGitMergeBaseNoAncestor(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git := func(args ...string) string { return runGit(t, dir, args...) }
	git("init", "-q", "-b", "main")
	git("config", "user.email", "t@e.st")
	git("config", "user.name", "tester")
	writeFile(t, filepath.Join(dir, "a.txt"), "a\n")
	git("add", "-A")
	git("commit", "-q", "-m", "root a")
	a := strings.TrimSpace(git("rev-parse", "HEAD"))
	// An orphan branch shares no history with main.
	git("checkout", "-q", "--orphan", "orphan")
	writeFile(t, filepath.Join(dir, "b.txt"), "b\n")
	git("add", "-A")
	git("commit", "-q", "-m", "root b")
	b := strings.TrimSpace(git("rev-parse", "HEAD"))
	if _, err := gitMergeBase(dir, a, b); err == nil {
		t.Fatal("expected merge-base error for unrelated histories")
	}
	// The same failure must surface through VersionAdvances (runtime error).
	if _, err := VersionAdvances(dir, a, b, map[string]string{"c": "a.txt"}); err == nil {
		t.Fatal("expected VersionAdvances to fail when there is no merge base")
	}
}

func TestGitShowMissingPath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git := func(args ...string) string { return runGit(t, dir, args...) }
	git("init", "-q", "-b", "main")
	git("config", "user.email", "t@e.st")
	git("config", "user.name", "tester")
	writeFile(t, filepath.Join(dir, "present.txt"), "hi\n")
	git("add", "-A")
	git("commit", "-q", "-m", "c")
	head := strings.TrimSpace(git("rev-parse", "HEAD"))
	if content, ok := gitShow(dir, head, "present.txt"); !ok || string(content) != "hi\n" {
		t.Fatalf("gitShow present = %q,%v; want hi,true", content, ok)
	}
	if _, ok := gitShow(dir, head, "absent.txt"); ok {
		t.Fatal("gitShow absent should report not found")
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}
