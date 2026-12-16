package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// ver is a compact version.yaml fixture builder for the reference test corpus.
type ver struct {
	major, minor, patch int
	name                string
}

func (vv ver) yaml() string {
	s := fmt.Sprintf("major: %d\nminor: %d\npatch: %d\n", vv.major, vv.minor, vv.patch)
	if vv.name != "" {
		s += "name: " + vv.name + "\n"
	}
	return s
}

// TestDeconflictResolveCorpus asserts the command reproduces the resolution of
// each documented version permutation byte-for-byte (ours = master/:2:,
// theirs = PR/:3:).
func TestDeconflictResolveCorpus(t *testing.T) {
	cases := []struct {
		name         string
		ours, theirs ver
		want         ver
	}{
		{"PR drops alpha at master number", ver{0, 18, 2, "alpha"}, ver{0, 18, 2, ""}, ver{0, 18, 2, ""}},
		{"PR drops alpha, honour PR number", ver{0, 18, 2, "alpha"}, ver{0, 19, 0, ""}, ver{0, 19, 0, ""}},
		{"breaking release, no auto major bump", ver{0, 18, 2, "alpha"}, ver{0, 18, 3, ""}, ver{0, 18, 3, ""}},
		{"alpha PR keeps alpha, master authoritative", ver{0, 18, 2, "alpha"}, ver{0, 18, 3, "alpha"}, ver{0, 18, 2, "alpha"}},
		{"stale alpha PR below master alpha", ver{0, 19, 0, "alpha"}, ver{0, 18, 2, "alpha"}, ver{0, 19, 0, "alpha"}},
		{"higher alpha PR number still stale", ver{0, 18, 2, "alpha"}, ver{0, 20, 0, "alpha"}, ver{0, 18, 2, "alpha"}},
		{"master release, PR introduces alpha", ver{0, 18, 2, ""}, ver{0, 18, 2, "alpha"}, ver{0, 18, 3, "alpha"}},
		{"both releases, PR higher", ver{0, 18, 2, ""}, ver{0, 18, 3, ""}, ver{0, 18, 3, ""}},
		{"PR regressing release, next patch", ver{0, 18, 1, ""}, ver{0, 18, 0, ""}, ver{0, 18, 2, ""}},
		{"PR release below master alpha", ver{0, 18, 2, "alpha"}, ver{0, 17, 0, ""}, ver{0, 18, 2, ""}},
		{"identical releases, next patch", ver{1, 2, 3, ""}, ver{1, 2, 3, ""}, ver{1, 2, 4, ""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			ours := filepath.Join(dir, "ours.yaml")
			theirs := filepath.Join(dir, "theirs.yaml")
			writeFile(t, ours, tc.ours.yaml())
			writeFile(t, theirs, tc.theirs.yaml())

			c, out, errBuf := newTestCmd()
			if err := runDeconflict(c, &deconflictOptions{ours: ours, theirs: theirs, title: "fix: x"}); err != nil {
				t.Fatalf("runDeconflict: %v", err)
			}
			if out.String() != tc.want.yaml() {
				t.Errorf("content = %q, want %q", out.String(), tc.want.yaml())
			}
			if errBuf.String() != "" {
				t.Errorf("unexpected advisory on non-breaking title: %q", errBuf.String())
			}
		})
	}
}

func TestDeconflictOutAndAdvisoryFiles(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	outFile := filepath.Join(dir, "version.yaml")
	advFile := filepath.Join(dir, "advisory.txt")
	writeFile(t, ours, "major: 0\nminor: 18\npatch: 2\nname: alpha\n")
	writeFile(t, theirs, "major: 0\nminor: 18\npatch: 3\n")

	c, _, errBuf := newTestCmd()
	err := runDeconflict(c, &deconflictOptions{
		ours: ours, theirs: theirs, title: "feat!: remove api", out: outFile, advisoryOut: advFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(outFile); string(got) != "major: 0\nminor: 18\npatch: 3\n" {
		t.Errorf("out file = %q", got)
	}
	if got, _ := os.ReadFile(advFile); !strings.Contains(string(got), "breaking change") {
		t.Errorf("advisory file = %q", got)
	}
	if !strings.Contains(errBuf.String(), "advisory:") {
		t.Errorf("stderr = %q, want advisory", errBuf.String())
	}
}

func TestDeconflictPathModeInPlace(t *testing.T) {
	restore := deconflictReadStage
	var gotPaths []string
	deconflictReadStage = func(path string, stage int) (string, error) {
		gotPaths = append(gotPaths, path)
		switch stage {
		case 2:
			return "major: 0\nminor: 18\npatch: 2\nname: alpha\n", nil
		case 3:
			return "major: 0\nminor: 18\npatch: 3\n", nil
		default:
			return "", fmt.Errorf("unexpected stage %d", stage)
		}
	}
	t.Cleanup(func() { deconflictReadStage = restore })

	dir := t.TempDir()
	target := filepath.Join(dir, "version.yaml")
	writeFile(t, target, "<<<<<<< conflicted markers\n")

	c, out, errBuf := newTestCmd()
	if err := runDeconflict(c, &deconflictOptions{path: target, title: "feat!: break"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(target); string(got) != "major: 0\nminor: 18\npatch: 3\n" {
		t.Errorf("in-place resolve = %q", got)
	}
	if out.String() != "" {
		t.Errorf("--path mode should write back, not stdout: %q", out.String())
	}
	if !strings.Contains(errBuf.String(), "advisory:") {
		t.Errorf("stderr = %q, want advisory", errBuf.String())
	}
	for _, p := range gotPaths {
		if p != target {
			t.Errorf("stage read path = %q, want %q", p, target)
		}
	}
}

func TestDeconflictPathModeReadError(t *testing.T) {
	restore := deconflictReadStage
	deconflictReadStage = func(string, int) (string, error) { return "", errors.New("git show failed") }
	t.Cleanup(func() { deconflictReadStage = restore })

	c, _, _ := newTestCmd()
	if code := exitCode(t, runDeconflict(c, &deconflictOptions{path: "version.yaml"})); code != ExitDeconflict {
		t.Errorf("index read error code = %d, want %d", code, ExitDeconflict)
	}
}

func TestDeconflictErrors(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.yaml")
	bad := filepath.Join(dir, "bad.yaml")
	writeFile(t, good, "major: 0\nminor: 1\npatch: 0\n")
	writeFile(t, bad, "not-valid\n")

	// deconflict returns 1 on any bad input.
	cases := []struct {
		name string
		opts deconflictOptions
	}{
		{"missing both", deconflictOptions{}},
		{"missing theirs", deconflictOptions{ours: good}},
		{"missing ours", deconflictOptions{theirs: good}},
		{"unreadable ours", deconflictOptions{ours: filepath.Join(dir, "nope"), theirs: good}},
		{"unreadable theirs", deconflictOptions{ours: good, theirs: filepath.Join(dir, "nope")}},
		{"bad content", deconflictOptions{ours: bad, theirs: good}},
		{"path with ours", deconflictOptions{path: good, ours: good}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := tc.opts
			c, _, _ := newTestCmd()
			if code := exitCode(t, runDeconflict(c, &opts)); code != ExitDeconflict {
				t.Errorf("code = %d, want %d", code, ExitDeconflict)
			}
		})
	}
}

func TestDeconflictWriteErrors(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	writeFile(t, ours, "major: 0\nminor: 18\npatch: 2\nname: alpha\n")
	writeFile(t, theirs, "major: 0\nminor: 18\npatch: 3\n")

	// stdout write failure.
	c := &cobra.Command{}
	c.SetOut(failWriter{})
	c.SetErr(&bytes.Buffer{})
	if code := exitCode(t, runDeconflict(c, &deconflictOptions{ours: ours, theirs: theirs})); code != ExitDeconflict {
		t.Errorf("stdout write error code = %d, want %d", code, ExitDeconflict)
	}

	stubWriteFileErr(t)
	c2, _, _ := newTestCmd()
	// --out write failure.
	if code := exitCode(t, runDeconflict(c2, &deconflictOptions{
		ours: ours, theirs: theirs, out: filepath.Join(dir, "v.yaml"),
	})); code != ExitDeconflict {
		t.Errorf("out write error code = %d, want %d", code, ExitDeconflict)
	}
	// --advisory-out write failure (breaking title -> advisory present).
	if code := exitCode(t, runDeconflict(c2, &deconflictOptions{
		ours: ours, theirs: theirs, title: "feat!: break", advisoryOut: filepath.Join(dir, "a.txt"),
	})); code != ExitDeconflict {
		t.Errorf("advisory write error code = %d, want %d", code, ExitDeconflict)
	}
}

func TestDeconflictThroughRoot(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	writeFile(t, ours, "major: 0\nminor: 18\npatch: 2\nname: alpha\n")
	writeFile(t, theirs, "major: 0\nminor: 18\npatch: 3\n")

	root := NewRootCmd()
	root.PersistentPreRunE = nil
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{cmdDeconflict, "--ours", ours, "--theirs", theirs, "--title", "fix: x"})
	if err := root.Execute(); err != nil {
		t.Fatalf("deconflict via root: %v", err)
	}
	if out.String() != "major: 0\nminor: 18\npatch: 3\n" {
		t.Errorf("root deconflict = %q", out.String())
	}
}

// TestDeconflictPathRealRepo exercises the real gitShowStage seam against a
// throwaway repository with an actual version.yaml merge conflict, so the
// :2:/:3: index read and in-place write-back are covered end to end.
func TestDeconflictPathRealRepo(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	vpath := filepath.Join(dir, "version.yaml")

	writeFile(t, vpath, "major: 0\nminor: 18\npatch: 1\n")
	runGit(t, dir, "add", "version.yaml")
	runGit(t, dir, "commit", "-q", "-m", "base")
	base := runGit(t, dir, "rev-parse", "--abbrev-ref", "HEAD")

	// PR side releases 0.18.3.
	runGit(t, dir, "checkout", "-q", "-b", "pr")
	writeFile(t, vpath, "major: 0\nminor: 18\npatch: 3\n")
	runGit(t, dir, "commit", "-q", "-am", "pr: release")

	// Master side introduces a prerelease on the same lines -> a real conflict.
	runGit(t, dir, "checkout", "-q", base)
	writeFile(t, vpath, "major: 0\nminor: 18\npatch: 2\nname: alpha\n")
	runGit(t, dir, "commit", "-q", "-am", "master: alpha")

	merge := exec.Command("git", "merge", "pr")
	merge.Dir = dir
	if merge.Run() == nil {
		t.Fatal("expected a merge conflict on version.yaml")
	}

	chdir(t, dir)
	c, out, _ := newTestCmd()
	if err := runDeconflict(c, &deconflictOptions{path: "version.yaml", title: "fix: token"}); err != nil {
		t.Fatalf("deconflict --path: %v", err)
	}
	if out.String() != "" {
		t.Errorf("--path mode should write back, not stdout: %q", out.String())
	}
	// ours (:2:) = master alpha, theirs (:3:) = PR release 0.18.3 -> release 0.18.3.
	if got, _ := os.ReadFile(vpath); string(got) != "major: 0\nminor: 18\npatch: 3\n" {
		t.Errorf("in-place resolve = %q", got)
	}
}

func TestDeconflictPathStageThreeError(t *testing.T) {
	restore := deconflictReadStage
	deconflictReadStage = func(_ string, stage int) (string, error) {
		if stage == 3 {
			return "", errors.New("stage 3 missing")
		}
		return "major: 0\nminor: 1\npatch: 0\n", nil
	}
	t.Cleanup(func() { deconflictReadStage = restore })

	c, _, _ := newTestCmd()
	if code := exitCode(t, runDeconflict(c, &deconflictOptions{path: "version.yaml"})); code != ExitDeconflict {
		t.Errorf("stage 3 error code = %d, want %d", code, ExitDeconflict)
	}
}

func TestDeconflictFlagError(t *testing.T) {
	root := NewRootCmd()
	root.PersistentPreRunE = nil
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{cmdDeconflict, "--not-a-flag"})
	if code := exitCode(t, root.Execute()); code != ExitDeconflict {
		t.Errorf("flag error code = %d, want %d", code, ExitDeconflict)
	}
}

// deconflict takes no positional arguments; a stray one must still fail closed
// on the deconflict exit code rather than Cobra's unmapped plain error.
func TestDeconflictArgCountExitCode(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"one stray arg", []string{cmdDeconflict, "version.yaml"}},
		{"two stray args", []string{cmdDeconflict, "ours", "theirs"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := NewRootCmd()
			root.PersistentPreRunE = nil
			root.SetOut(&bytes.Buffer{})
			root.SetErr(&bytes.Buffer{})
			root.SetArgs(tc.args)
			if code := exitCode(t, root.Execute()); code != ExitDeconflict {
				t.Errorf("arg count code = %d, want %d", code, ExitDeconflict)
			}
		})
	}
}

func TestGitShowStageErrorOutsideRepo(t *testing.T) {
	dir := t.TempDir() // not a git repository
	chdir(t, dir)
	if _, err := gitShowStage("version.yaml", 2); err == nil {
		t.Fatal("expected git show to fail outside a repository")
	}
}
