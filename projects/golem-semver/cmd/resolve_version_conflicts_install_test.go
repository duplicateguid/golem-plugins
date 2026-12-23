package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// --- runVersionConflicts dispatch ---

func TestVersionConflictsHelpWhenNoFlags(t *testing.T) {
	cmd := newResolveVersionConflictsCmd()
	c, out, errBuf := newTestCmd()
	cmd.SetOut(out)
	cmd.SetErr(errBuf)
	_ = c
	if err := runVersionConflicts(cmd, &versionConflictsOptions{}); err != nil {
		t.Fatalf("help mode returned error: %v", err)
	}
	if out.Len() == 0 {
		t.Error("expected help output on stdout")
	}
}

func TestVersionConflictsInstallWithOursIsUsageError(t *testing.T) {
	c, _, _ := newTestCmd()
	err := runVersionConflicts(c, &versionConflictsOptions{install: true, ours: "x"})
	if code := exitCode(t, err); code != ExitUsage {
		t.Errorf("code = %d, want %d", code, ExitUsage)
	}
}

func TestVersionConflictsGlobalWithoutInstallIsUsageError(t *testing.T) {
	c, _, _ := newTestCmd()
	err := runVersionConflicts(c, &versionConflictsOptions{global: true})
	if code := exitCode(t, err); code != ExitUsage {
		t.Errorf("code = %d, want %d", code, ExitUsage)
	}
}

// --- installMergeDriver (local) ---

func TestInstallMergeDriverLocal(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	chdir(t, dir)
	isolateGitGlobal(t, t.TempDir()) // isolate global config from the real user

	c, out, _ := newTestCmd()
	// Route through the dispatcher to also cover the install branch.
	if err := runVersionConflicts(c, &versionConflictsOptions{install: true}); err != nil {
		t.Fatalf("install: %v", err)
	}

	driver := runGit(t, dir, gitConfigSubcommand, "--local", "--get", "merge."+mergeDriverName+".driver")
	if !strings.Contains(driver, "resolve version-conflicts merge-driver") {
		t.Errorf("driver config = %q", driver)
	}

	// The attributes must be written clone-local, into .git/info/attributes —
	// never into a tracked worktree .gitattributes.
	attrs := filepath.Join(dir, ".git", "info", "attributes")
	data, err := os.ReadFile(attrs)
	if err != nil {
		t.Fatalf("reading .git/info/attributes: %v", err)
	}
	// Both patterns (version.yaml and helm-charts/*/Chart.yaml) must be registered.
	for _, want := range mergeDriverAttributes(defaultChartDir) {
		if !strings.Contains(string(data), want) {
			t.Errorf(".git/info/attributes missing %q; content=%q", want, string(data))
		}
	}
	if _, statErr := os.Stat(filepath.Join(dir, ".gitattributes")); statErr == nil {
		t.Error("install created a worktree .gitattributes; must stay clone-local")
	}
	// The worktree must remain clean: git status shows nothing.
	if st := runGit(t, dir, "status", "--porcelain"); strings.TrimSpace(st) != "" {
		t.Errorf("install dirtied the worktree; git status --porcelain = %q", st)
	}
	if !strings.Contains(out.String(), "installed the version.yaml merge-driver") {
		t.Errorf("stdout = %q", out.String())
	}

	// Idempotent: a second install does not duplicate any attribute line.
	if err := installMergeDriver(c, false); err != nil {
		t.Fatalf("install (2nd): %v", err)
	}
	data2, _ := os.ReadFile(attrs)
	for _, want := range mergeDriverAttributes(defaultChartDir) {
		if n := strings.Count(string(data2), want); n != 1 {
			t.Errorf("attribute %q count = %d, want 1", want, n)
		}
	}
}

// TestInstallMergeDriverPreservesExistingAttributes proves the installer appends
// to an existing .git/info/attributes without clobbering unrelated lines.
func TestInstallMergeDriverPreservesExistingAttributes(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	chdir(t, dir)
	isolateGitGlobal(t, t.TempDir())

	attrs := filepath.Join(dir, ".git", "info", "attributes")
	if err := os.MkdirAll(filepath.Dir(attrs), 0o755); err != nil {
		t.Fatal(err)
	}
	const preexisting = "*.bin binary\n"
	if err := os.WriteFile(attrs, []byte(preexisting), 0o644); err != nil {
		t.Fatal(err)
	}

	c, _, _ := newTestCmd()
	if err := installMergeDriver(c, false); err != nil {
		t.Fatalf("install: %v", err)
	}
	data, _ := os.ReadFile(attrs)
	if !strings.Contains(string(data), "*.bin binary") {
		t.Errorf("install clobbered an unrelated attribute line; content=%q", string(data))
	}
	for _, want := range mergeDriverAttributes(defaultChartDir) {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q after append; content=%q", want, string(data))
		}
	}
}

// TestInstallMergeDriverFromSubdirectory proves --git-path resolution targets the
// same clone-local attributes file when run from a nested subdirectory.
func TestInstallMergeDriverFromSubdirectory(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	sub := filepath.Join(dir, "helm-charts", "app")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	chdir(t, sub)
	isolateGitGlobal(t, t.TempDir())

	c, _, _ := newTestCmd()
	if err := installMergeDriver(c, false); err != nil {
		t.Fatalf("install from subdir: %v", err)
	}
	// The write must land in the repo's .git/info/attributes, not under the subdir.
	data, err := os.ReadFile(filepath.Join(dir, ".git", "info", "attributes"))
	if err != nil || !strings.Contains(string(data), mergeDriverVersionAttribute) {
		t.Fatalf("subdir install did not resolve the git dir: err=%v content=%q", err, string(data))
	}
	if _, statErr := os.Stat(filepath.Join(sub, ".gitattributes")); statErr == nil {
		t.Error("install created a .gitattributes in the subdirectory")
	}
}

// TestInstallMergeDriverFromLinkedWorktree proves the installer targets the shared
// common git dir's info/attributes from inside a linked git worktree.
func TestInstallMergeDriverFromLinkedWorktree(t *testing.T) {
	main := t.TempDir()
	initGitRepo(t, main)
	// A commit is required before `git worktree add` can branch.
	runGit(t, main, "commit", "--allow-empty", "-m", "init")
	linked := filepath.Join(t.TempDir(), "wt")
	runGit(t, main, "worktree", "add", "-b", "feature", linked)
	chdir(t, linked)
	isolateGitGlobal(t, t.TempDir())

	c, _, _ := newTestCmd()
	if err := installMergeDriver(c, false); err != nil {
		t.Fatalf("install from linked worktree: %v", err)
	}
	// git rev-parse --git-path info/attributes resolves to the common dir, so the
	// attributes live under the main clone's .git, shared by all worktrees.
	data, err := os.ReadFile(filepath.Join(main, ".git", "info", "attributes"))
	if err != nil || !strings.Contains(string(data), mergeDriverVersionAttribute) {
		t.Fatalf("linked-worktree install did not target the common git dir: err=%v content=%q", err, string(data))
	}
	if st := runGit(t, linked, "status", "--porcelain"); strings.TrimSpace(st) != "" {
		t.Errorf("linked-worktree install dirtied the worktree; status = %q", st)
	}
}

// --- installMergeDriver (global) ---

func TestInstallMergeDriverGlobal(t *testing.T) {
	home := t.TempDir()
	isolateGitGlobal(t, home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	// cwd is a real repo so we can prove --global never touches a repo file.
	repo := t.TempDir()
	initGitRepo(t, repo)
	chdir(t, repo)

	c, _, _ := newTestCmd()
	if err := installMergeDriver(c, true); err != nil {
		t.Fatalf("install global: %v", err)
	}
	driver := runGit(t, home, gitConfigSubcommand, "--global", "--get", "merge."+mergeDriverName+".driver")
	if !strings.Contains(driver, "merge-driver") {
		t.Errorf("global driver = %q", driver)
	}
	attrs := filepath.Join(home, ".config", "git", "attributes")
	data, err := os.ReadFile(attrs)
	if err != nil || !strings.Contains(string(data), mergeDriverVersionAttribute) {
		t.Fatalf("global attributes missing line: err=%v content=%q", err, string(data))
	}
	// --global must not write any repo-local file (neither worktree .gitattributes
	// nor .git/info/attributes) and must leave the worktree clean.
	if _, statErr := os.Stat(filepath.Join(repo, ".gitattributes")); statErr == nil {
		t.Error("--global install created a worktree .gitattributes")
	}
	if _, statErr := os.Stat(filepath.Join(repo, ".git", "info", "attributes")); statErr == nil {
		t.Error("--global install created .git/info/attributes in the repo")
	}
	if st := runGit(t, repo, "status", "--porcelain"); strings.TrimSpace(st) != "" {
		t.Errorf("--global install dirtied the worktree; status = %q", st)
	}
}

func TestInstallMergeDriverConfigError(t *testing.T) {
	t.Setenv("PATH", "") // git cannot be found -> gitConfigSet fails
	c, _, _ := newTestCmd()
	err := installMergeDriver(c, true)
	if code := exitCode(t, err); code != ExitRuntime {
		t.Errorf("code = %d, want %d", code, ExitRuntime)
	}
}

func TestInstallMergeDriverAttributesWriteError(t *testing.T) {
	home := t.TempDir()
	isolateGitGlobal(t, home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	chdir(t, t.TempDir())
	// The attributes MkdirAll fails, but the global config writes (which shell
	// out to git, not the seam) still succeed.
	stubMkdirAllErr(t)

	c, _, _ := newTestCmd()
	err := installMergeDriver(c, true)
	if code := exitCode(t, err); code != ExitRuntime {
		t.Errorf("code = %d, want %d", code, ExitRuntime)
	}
}

// --- attributesFile / expandHome ---

func TestAttributesFileHonorsCoreAttributesFile(t *testing.T) {
	home := t.TempDir()
	isolateGitGlobal(t, home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	runGit(t, home, gitConfigSubcommand, "--global", "core.attributesFile", "~/custom/attrs")

	got, err := attributesFile(true)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, "custom", "attrs"); got != want {
		t.Errorf("attributesFile = %q, want %q", got, want)
	}
}

func TestAttributesFileGlobalDefaultsToConfigDir(t *testing.T) {
	home := t.TempDir()
	isolateGitGlobal(t, home)
	t.Setenv("XDG_CONFIG_HOME", "")

	got, err := attributesFile(true)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".config", "git", "attributes"); got != want {
		t.Errorf("attributesFile = %q, want %q", got, want)
	}
}

func TestExpandHome(t *testing.T) {
	home := t.TempDir()
	isolateGitGlobal(t, home)
	cases := map[string]string{
		"~":         home,
		"~/x":       filepath.Join(home, "x"),
		"/abs/path": "/abs/path",
		"rel":       "rel",
	}
	for in, want := range cases {
		if got := expandHome(in); got != want {
			t.Errorf("expandHome(%q) = %q, want %q", in, got, want)
		}
	}
}

// --- ensureAttributeLine ---

func TestEnsureAttributeLineCreatesAndIsIdempotent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "attributes")
	if err := ensureAttributeLine(p, mergeDriverVersionAttribute); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(p); string(data) != mergeDriverVersionAttribute+"\n" {
		t.Errorf("content = %q", string(data))
	}
	if err := ensureAttributeLine(p, mergeDriverVersionAttribute); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(p); string(data) != mergeDriverVersionAttribute+"\n" {
		t.Errorf("not idempotent: %q", string(data))
	}
}

func TestEnsureAttributeLineAppendsWithoutTrailingNewline(t *testing.T) {
	p := filepath.Join(t.TempDir(), "attributes")
	if err := os.WriteFile(p, []byte("* text=auto"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ensureAttributeLine(p, mergeDriverVersionAttribute); err != nil {
		t.Fatal(err)
	}
	want := "* text=auto\n" + mergeDriverVersionAttribute + "\n"
	if data, _ := os.ReadFile(p); string(data) != want {
		t.Errorf("content = %q, want %q", string(data), want)
	}
}

func TestEnsureAttributeLineReadError(t *testing.T) {
	// A directory path makes ReadFile fail with a non-NotExist error.
	if ensureAttributeLine(t.TempDir(), mergeDriverVersionAttribute) == nil {
		t.Error("expected error reading a directory as a file")
	}
}

func TestEnsureAttributeLineMkdirError(t *testing.T) {
	stubMkdirAllErr(t)
	p := filepath.Join(t.TempDir(), "sub", "attributes")
	if ensureAttributeLine(p, mergeDriverVersionAttribute) == nil {
		t.Error("expected mkdir error to propagate")
	}
}

func TestEnsureAttributeLineWriteError(t *testing.T) {
	stubWriteFileErr(t)
	p := filepath.Join(t.TempDir(), "attributes")
	if ensureAttributeLine(p, mergeDriverVersionAttribute) == nil {
		t.Error("expected write error to propagate")
	}
}

// --- gitConfigSet / gitConfigGet / gitPath ---

func TestGitConfigGetSetAndMissing(t *testing.T) {
	home := t.TempDir()
	isolateGitGlobal(t, home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	if v, err := gitConfigGet("no.such.key"); err != nil || v != "" {
		t.Errorf("missing key => (%q, %v), want (\"\", nil)", v, err)
	}
	if err := gitConfigSet(true, "golem-semver.test", "val"); err != nil {
		t.Fatalf("set: %v", err)
	}
	if v, err := gitConfigGet("golem-semver.test"); err != nil || v != "val" {
		t.Errorf("get => (%q, %v), want (\"val\", nil)", v, err)
	}
}

func TestGitConfigGetGitNotFound(t *testing.T) {
	t.Setenv("PATH", "")
	if _, err := gitConfigGet("some.key"); err == nil {
		t.Error("expected error when git is not on PATH")
	}
}

func TestGitConfigSetLocalOutsideRepo(t *testing.T) {
	chdir(t, t.TempDir()) // not a git repository
	if gitConfigSet(false, "golem-semver.test", "val") == nil {
		t.Error("expected error setting local config outside a repository")
	}
}

func TestGitPathOutsideRepo(t *testing.T) {
	chdir(t, t.TempDir())
	if _, err := gitPath("info/attributes"); err == nil {
		t.Error("expected error outside a git repository")
	}
}

func TestGitPathResolvesInfoAttributes(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	chdir(t, dir)
	got, err := gitPath("info/attributes")
	if err != nil {
		t.Fatalf("gitPath: %v", err)
	}
	if !strings.HasSuffix(filepath.ToSlash(got), ".git/info/attributes") {
		t.Errorf("gitPath = %q, want a .git/info/attributes path", got)
	}
}

// stubExecutable makes --install and update see exe as the running binary.
func stubExecutable(t *testing.T, exe string, err error) {
	t.Helper()
	orig := resolveExecFn
	t.Cleanup(func() { resolveExecFn = orig })
	resolveExecFn = func() (string, error) { return exe, err }
}

func TestInstallMergeDriverUnresolvableExecutable(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	chdir(t, dir)
	stubExecutable(t, "", errors.New("gone"))

	c, _, _ := newTestCmd()
	if code := exitCode(t, installMergeDriver(c, false)); code != ExitRuntime {
		t.Errorf("code = %d, want %d", code, ExitRuntime)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git", "info", "attributes")); err == nil {
		t.Error("a failed install wrote attributes")
	}
}
