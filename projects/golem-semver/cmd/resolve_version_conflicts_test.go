package cmd

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// newTestCmd returns a bare command with buffered out/err for driving run* helpers.
func newTestCmd() (*cobra.Command, *bytes.Buffer, *bytes.Buffer) {
	c := &cobra.Command{}
	var out, errBuf bytes.Buffer
	c.SetOut(&out)
	c.SetErr(&errBuf)
	return c, &out, &errBuf
}

func exitCode(t *testing.T, err error) int {
	t.Helper()
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("expected *ExitError, got %T: %v", err, err)
	}
	return ee.Code
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConflictResolveStdoutAndAdvisory(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	writeFile(t, ours, "major: 0\nminor: 18\npatch: 2\nname: alpha\n")
	writeFile(t, theirs, "major: 0\nminor: 18\npatch: 3\n")

	c, out, errBuf := newTestCmd()
	err := runVersionConflictsResolve(c, &versionConflictsOptions{ours: ours, theirs: theirs, title: "feat!: break"})
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != "major: 0\nminor: 18\npatch: 3\n" {
		t.Errorf("stdout = %q", out.String())
	}
	if !strings.Contains(errBuf.String(), "advisory:") {
		t.Errorf("stderr = %q, want advisory", errBuf.String())
	}
}

func TestConflictResolveOutAndAdvisoryFiles(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	outFile := filepath.Join(dir, "version.yaml")
	advFile := filepath.Join(dir, "advisory.txt")
	writeFile(t, ours, "major: 0\nminor: 18\npatch: 2\nname: alpha\n")
	writeFile(t, theirs, "major: 0\nminor: 18\npatch: 3\n")

	c, _, _ := newTestCmd()
	err := runVersionConflictsResolve(c, &versionConflictsOptions{
		ours: ours, theirs: theirs, title: "feat!: break", out: outFile, advisoryOut: advFile,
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
}

func TestConflictResolveNoAdvisory(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	writeFile(t, ours, "major: 0\nminor: 18\npatch: 2\nname: alpha\n")
	writeFile(t, theirs, "major: 0\nminor: 18\npatch: 2\n")

	c, out, errBuf := newTestCmd()
	if err := runVersionConflictsResolve(c, &versionConflictsOptions{ours: ours, theirs: theirs, title: "fix: x"}); err != nil {
		t.Fatal(err)
	}
	if out.String() != "major: 0\nminor: 18\npatch: 2\n" {
		t.Errorf("stdout = %q", out.String())
	}
	if errBuf.String() != "" {
		t.Errorf("unexpected stderr %q", errBuf.String())
	}
}

func TestConflictResolveErrors(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.yaml")
	bad := filepath.Join(dir, "bad.yaml")
	writeFile(t, good, "major: 0\nminor: 1\npatch: 0\n")
	writeFile(t, bad, "not-valid\n")
	c, _, _ := newTestCmd()

	// Missing flags -> usage.
	if code := exitCode(t, runVersionConflictsResolve(c, &versionConflictsOptions{})); code != ExitUsage {
		t.Errorf("missing args code = %d, want %d", code, ExitUsage)
	}
	// Unreadable ours -> conflict (caller falls back).
	if code := exitCode(t, runVersionConflictsResolve(c, &versionConflictsOptions{ours: filepath.Join(dir, "nope"), theirs: good})); code != ExitConflict {
		t.Errorf("missing ours code = %d, want %d", code, ExitConflict)
	}
	// Unreadable theirs -> conflict.
	if code := exitCode(t, runVersionConflictsResolve(c, &versionConflictsOptions{ours: good, theirs: filepath.Join(dir, "nope")})); code != ExitConflict {
		t.Errorf("missing theirs code = %d, want %d", code, ExitConflict)
	}
	// Malformed content -> conflict.
	if code := exitCode(t, runVersionConflictsResolve(c, &versionConflictsOptions{ours: bad, theirs: good})); code != ExitConflict {
		t.Errorf("bad content code = %d, want %d", code, ExitConflict)
	}
}

func TestMergeDriverResolvesDuringRebase(t *testing.T) {
	restore := conflictRebaseInProgress
	conflictRebaseInProgress = func() bool { return true }
	defer func() { conflictRebaseInProgress = restore }()

	dir := t.TempDir()
	base := filepath.Join(dir, "base.yaml")
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	writeFile(t, base, "major: 0\nminor: 18\npatch: 1\nname: alpha\n")
	writeFile(t, ours, "major: 0\nminor: 18\npatch: 2\nname: alpha\n") // base side
	writeFile(t, theirs, "major: 0\nminor: 18\npatch: 3\n")            // PR side (releasing)

	if err := runVersionConflictsMergeDriver(base, ours, theirs, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(ours); string(got) != "major: 0\nminor: 18\npatch: 3\n" {
		t.Errorf("resolved ours = %q", got)
	}
}

func TestMergeDriverFallbackOutsideRebase(t *testing.T) {
	restoreR := conflictRebaseInProgress
	restoreM := conflictGitMergeFile
	conflictRebaseInProgress = func() bool { return false }
	var called bool
	conflictGitMergeFile = func(ours, base, theirs string) (int, error) { called = true; return 1, nil }
	defer func() { conflictRebaseInProgress = restoreR; conflictGitMergeFile = restoreM }()

	err := runVersionConflictsMergeDriver("base", "ours", "theirs", "")
	if !called {
		t.Fatal("expected fallback to git merge-file")
	}
	if code := exitCode(t, err); code != 1 {
		t.Errorf("fallback exit code = %d, want 1", code)
	}
}

func TestMergeDriverFallbackCleanMerge(t *testing.T) {
	restoreR := conflictRebaseInProgress
	restoreM := conflictGitMergeFile
	conflictRebaseInProgress = func() bool { return false }
	conflictGitMergeFile = func(ours, base, theirs string) (int, error) { return 0, nil }
	defer func() { conflictRebaseInProgress = restoreR; conflictGitMergeFile = restoreM }()

	if err := runVersionConflictsMergeDriver("base", "ours", "theirs", ""); err != nil {
		t.Errorf("clean merge should return nil, got %v", err)
	}
}

func TestMergeDriverFallbackMergeFileError(t *testing.T) {
	restoreR := conflictRebaseInProgress
	restoreM := conflictGitMergeFile
	conflictRebaseInProgress = func() bool { return false }
	conflictGitMergeFile = func(ours, base, theirs string) (int, error) { return 1, errors.New("git missing") }
	defer func() { conflictRebaseInProgress = restoreR; conflictGitMergeFile = restoreM }()

	if code := exitCode(t, runVersionConflictsMergeDriver("base", "ours", "theirs", "")); code != ExitRuntime {
		t.Errorf("merge-file error code = %d, want %d", code, ExitRuntime)
	}
}

func TestMergeDriverMissingPaths(t *testing.T) {
	if code := exitCode(t, runVersionConflictsMergeDriver("base", "", "theirs", "")); code != ExitUsage {
		t.Errorf("empty ours code = %d, want %d", code, ExitUsage)
	}
}

func TestMergeDriverResolverFailureFallsBack(t *testing.T) {
	restoreR := conflictRebaseInProgress
	restoreM := conflictGitMergeFile
	conflictRebaseInProgress = func() bool { return true }
	var called bool
	conflictGitMergeFile = func(ours, base, theirs string) (int, error) { called = true; return 1, nil }
	defer func() { conflictRebaseInProgress = restoreR; conflictGitMergeFile = restoreM }()

	dir := t.TempDir()
	base := filepath.Join(dir, "base.yaml")
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	writeFile(t, base, "major: 0\nminor: 1\npatch: 0\n")
	writeFile(t, ours, "not-valid\n") // malformed -> resolver fails -> fallback
	writeFile(t, theirs, "major: 0\nminor: 1\npatch: 0\n")

	_ = runVersionConflictsMergeDriver(base, ours, theirs, "")
	if !called {
		t.Error("expected fallback on resolver failure")
	}
}

func TestMergeDriverReadErrorFallsBack(t *testing.T) {
	restoreR := conflictRebaseInProgress
	restoreM := conflictGitMergeFile
	conflictRebaseInProgress = func() bool { return true }
	var called bool
	conflictGitMergeFile = func(ours, base, theirs string) (int, error) { called = true; return 1, nil }
	defer func() { conflictRebaseInProgress = restoreR; conflictGitMergeFile = restoreM }()

	dir := t.TempDir()
	theirs := filepath.Join(dir, "theirs.yaml")
	writeFile(t, theirs, "major: 0\nminor: 1\npatch: 0\n")
	// ours path does not exist -> read error -> fallback.
	_ = runVersionConflictsMergeDriver("base", filepath.Join(dir, "missing.yaml"), theirs, "")
	if !called {
		t.Error("expected fallback on read error")
	}

	// theirs missing (ours readable) -> fallback too.
	called = false
	ours := filepath.Join(dir, "ours.yaml")
	writeFile(t, ours, "major: 0\nminor: 1\npatch: 0\n")
	_ = runVersionConflictsMergeDriver("base", ours, filepath.Join(dir, "missing2.yaml"), "")
	if !called {
		t.Error("expected fallback on theirs read error")
	}
}

// initGitRepo creates a throwaway git repo in dir.
func initGitRepo(t *testing.T, dir string) {
	t.Helper()
	for _, args := range [][]string{
		{"init", "-q"},
		{gitConfigSubcommand, "user.email", "t@example.com"},
		{gitConfigSubcommand, "user.name", "t"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	prev, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })
}

func TestGitRebaseInProgress(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	chdir(t, dir)

	if gitRebaseInProgress() {
		t.Error("no rebase should be in progress")
	}
	// Simulate an active rebase by creating the state directory git looks for.
	if err := os.MkdirAll(filepath.Join(dir, ".git", "rebase-merge"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !gitRebaseInProgress() {
		t.Error("expected rebase-in-progress to be detected")
	}
}

func TestGitMergeFile(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base")
	ours := filepath.Join(dir, "ours")
	theirs := filepath.Join(dir, "theirs")

	// Clean, non-overlapping merge -> exit 0.
	writeFile(t, base, "a\nb\nc\n")
	writeFile(t, ours, "a\nb\nc\n")
	writeFile(t, theirs, "a\nb\nc\n")
	if code, err := gitMergeFile(ours, base, theirs); err != nil || code != 0 {
		t.Errorf("clean merge = (%d, %v), want (0, nil)", code, err)
	}

	// Conflicting merge -> non-zero.
	writeFile(t, base, "a\n")
	writeFile(t, ours, "ours\n")
	writeFile(t, theirs, "theirs\n")
	if code, err := gitMergeFile(ours, base, theirs); err != nil || code == 0 {
		t.Errorf("conflicting merge = (%d, %v), want non-zero code", code, err)
	}
}

// failWriter always errors, to exercise stdout write-failure branches.
type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestConflictThroughRoot(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	writeFile(t, ours, "major: 0\nminor: 18\npatch: 2\nname: alpha\n")
	writeFile(t, theirs, "major: 0\nminor: 18\npatch: 3\n")

	root := NewRootCmd()
	root.SetArgs([]string{"resolve", "version-conflicts", "--ours", ours, "--theirs", theirs, "--title", "fix: x"})
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	// Avoid config side effects in the pre-run.
	root.PersistentPreRunE = nil
	if err := root.Execute(); err != nil {
		t.Fatalf("resolve via root: %v", err)
	}

	restore := conflictRebaseInProgress
	conflictRebaseInProgress = func() bool { return false }
	conflictMerge := conflictGitMergeFile
	conflictGitMergeFile = func(o, b, th string) (int, error) { return 0, nil }
	defer func() { conflictRebaseInProgress = restore; conflictGitMergeFile = conflictMerge }()

	root2 := NewRootCmd()
	root2.PersistentPreRunE = nil
	root2.SetArgs([]string{"resolve", "version-conflicts", "merge-driver", "base", ours, theirs})
	root2.SetOut(&bytes.Buffer{})
	root2.SetErr(&bytes.Buffer{})
	if err := root2.Execute(); err != nil {
		t.Fatalf("merge-driver via root: %v", err)
	}
}

func TestConflictResolveStdoutWriteError(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	writeFile(t, ours, "major: 0\nminor: 1\npatch: 0\n")
	writeFile(t, theirs, "major: 0\nminor: 1\npatch: 0\n")

	c := &cobra.Command{}
	c.SetOut(failWriter{})
	c.SetErr(&bytes.Buffer{})
	if code := exitCode(t, runVersionConflictsResolve(c, &versionConflictsOptions{ours: ours, theirs: theirs})); code != ExitRuntime {
		t.Errorf("stdout write error code = %d, want %d", code, ExitRuntime)
	}
}

func TestConflictResolveFileWriteErrors(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	writeFile(t, ours, "major: 0\nminor: 18\npatch: 2\nname: alpha\n")
	writeFile(t, theirs, "major: 0\nminor: 18\npatch: 3\n")

	stubWriteFileErr(t)
	c, _, _ := newTestCmd()

	// --out write failure -> runtime error.
	if code := exitCode(t, runVersionConflictsResolve(c, &versionConflictsOptions{
		ours: ours, theirs: theirs, out: filepath.Join(dir, "v.yaml"),
	})); code != ExitRuntime {
		t.Errorf("out write error code = %d, want %d", code, ExitRuntime)
	}
	// --advisory-out write failure (breaking title -> advisory present).
	if code := exitCode(t, runVersionConflictsResolve(c, &versionConflictsOptions{
		ours: ours, theirs: theirs, title: "feat!: break", advisoryOut: filepath.Join(dir, "a.txt"),
	})); code != ExitRuntime {
		t.Errorf("advisory write error code = %d, want %d", code, ExitRuntime)
	}
}

func TestMergeDriverWritebackErrorFallsBack(t *testing.T) {
	restoreR := conflictRebaseInProgress
	restoreM := conflictGitMergeFile
	conflictRebaseInProgress = func() bool { return true }
	var called bool
	conflictGitMergeFile = func(o, b, th string) (int, error) { called = true; return 0, nil }
	defer func() { conflictRebaseInProgress = restoreR; conflictGitMergeFile = restoreM }()

	dir := t.TempDir()
	base := filepath.Join(dir, "base.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	writeFile(t, base, "major: 0\nminor: 1\npatch: 0\n")
	writeFile(t, theirs, "major: 0\nminor: 1\npatch: 0\n")
	// The writeback of ours fails, so the driver falls back.
	ours := filepath.Join(dir, "ours.yaml")
	writeFile(t, ours, "major: 0\nminor: 1\npatch: 0\n")
	stubWriteFileErr(t)
	if err := runVersionConflictsMergeDriver(base, ours, theirs, ""); err != nil {
		t.Fatalf("expected clean fallback, got %v", err)
	}
	if !called {
		t.Error("expected fallback on writeback error")
	}
}

func TestGitRebaseInProgressOutsideRepo(t *testing.T) {
	dir := t.TempDir() // not a git repo
	chdir(t, dir)
	if gitRebaseInProgress() {
		t.Error("outside a git repo, no rebase should be reported")
	}
}

func TestGitMergeFileExecError(t *testing.T) {
	oldPath := os.Getenv("PATH")
	t.Setenv("PATH", "")
	defer os.Setenv("PATH", oldPath)
	if _, err := gitMergeFile("a", "b", "c"); err == nil {
		t.Error("expected exec error when git is not on PATH")
	}
}
