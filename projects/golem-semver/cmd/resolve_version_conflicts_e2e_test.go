package cmd

// resolve_version_conflicts_e2e_test.go exercises the version.yaml/Chart.yaml
// merge driver end-to-end through real git: it builds the golem-semver binary once,
// installs the driver into a throwaway repo via the real `--install` command,
// and drives actual `git rebase`/`git merge` so git itself — not this test —
// invokes the compiled binary as an external merge driver.
//
// This complements the in-process runVersionConflictsMergeDriver unit tests
// (which stub rebase detection and the git merge-file fallback) by proving the
// full integration once: git's merge-driver wiring, the installed
// .git/info/attributes patterns, argument plumbing (%O %A %B %P), and the exit-
// code contract the driver relies on to fail closed all interoperate.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var (
	e2eBinaryOnce sync.Once
	e2eBinaryDir  string
	e2eBinaryPath string
	e2eBinaryErr  error
)

// TestMain removes the compiled e2e binary once every test has run.
func TestMain(m *testing.M) {
	cleanup, err := isolateProcessGitEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, "cmd tests:", err)
		os.Exit(2)
	}
	code := m.Run()
	cleanup()
	if e2eBinaryDir != "" {
		_ = os.RemoveAll(e2eBinaryDir)
	}
	os.Exit(code)
}

// e2eBinary compiles the golem-semver CLI once per test run into a temp
// directory and returns the binary's path. Building is local (no network) and reuses the
// module cache already populated by the surrounding `go test`.
func e2eBinary(t *testing.T) string {
	t.Helper()
	e2eBinaryOnce.Do(buildE2EBinary)
	if e2eBinaryErr != nil {
		t.Fatalf("building %s for e2e tests: %v", progName, e2eBinaryErr)
	}
	return e2eBinaryPath
}

// buildE2EBinary fills the e2e globals, recording any failure in e2eBinaryErr.
func buildE2EBinary() {
	dir, err := os.MkdirTemp("", progName+"-e2e-bin-")
	if err != nil {
		e2eBinaryErr = err
		return
	}
	e2eBinaryDir = dir
	bin := filepath.Join(dir, progName)
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Dir = ".." // package main lives at the module root, one level up.
	if out, err := build.CombinedOutput(); err != nil {
		e2eBinaryErr = fmt.Errorf("%w\n%s", err, out)
		return
	}
	e2eBinaryPath = bin
}

// e2eGitEnv is the deterministic, isolated git environment every real-git test
// runs under: a fixed identity and a null global/system config (os.DevNull,
// portable across platforms) so nothing on the host (or a developer's
// ~/.gitconfig) can influence the merge driver. PATH is left alone: the driver
// names its binary by absolute path.
func e2eGitEnv() []string {
	return append(os.Environ(),
		"GIT_AUTHOR_NAME=e2e", "GIT_AUTHOR_EMAIL=e2e@example.com",
		"GIT_COMMITTER_NAME=e2e", "GIT_COMMITTER_EMAIL=e2e@example.com",
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull,
	)
}

// e2eGit runs a git command in dir with e2eGitEnv, failing the test unless
// allowFail is set (used for the conflicting rebase/merge steps themselves,
// which are expected to stop non-zero).
func e2eGit(t *testing.T, dir string, allowFail bool, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = e2eGitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil && !allowFail {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// e2eInitConflictRepo builds a throwaway repo whose master and a feature
// branch both change relPath from a common ancestor (guaranteeing a conflict),
// installs the golem-semver merge driver clone-locally via the real `--install`
// command of the binary at bin, and returns the repo dir.
func e2eInitConflictRepoWith(t *testing.T, bin, relPath, ancestor, master, feature string) string {
	t.Helper()
	dir := t.TempDir()

	e2eGit(t, dir, false, "init", "-q", "-b", "master")
	e2eWriteInto(t, dir, relPath, ancestor)
	e2eGit(t, dir, false, "add", ".")
	e2eGit(t, dir, false, "commit", "-qm", "base")

	e2eGit(t, dir, false, "checkout", "-q", "-b", "feature")
	e2eWriteInto(t, dir, relPath, feature)
	e2eGit(t, dir, false, "commit", "-qam", "feature")

	e2eGit(t, dir, false, "checkout", "-q", "master")
	e2eWriteInto(t, dir, relPath, master)
	e2eGit(t, dir, false, "commit", "-qam", "master")

	e2eInstall(t, bin, dir)
	return dir
}

// e2eInstall runs the real `--install` of the binary at bin in dir.
func e2eInstall(t *testing.T, bin, dir string) {
	t.Helper()
	install := exec.Command(bin, "resolve", "version-conflicts", "--install")
	install.Dir = dir
	install.Env = e2eGitEnv()
	if out, err := install.CombinedOutput(); err != nil {
		t.Fatalf("golem-semver --install failed: %v\n%s", err, out)
	}
}

// e2eInitConflictRepo is e2eInitConflictRepoWith the shared compiled binary.
func e2eInitConflictRepo(t *testing.T, relPath, ancestor, master, feature string) string {
	t.Helper()
	return e2eInitConflictRepoWith(t, e2eBinary(t), relPath, ancestor, master, feature)
}

// e2eWriteInto writes content to a repo-relative path, creating parent dirs.
func e2eWriteInto(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, full, content)
}

// e2eReadFile reads a file, failing the test on error.
func e2eReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(data)
}

// e2eHasConflictMarkers reports whether the file contains any git conflict
// marker.
func e2eHasConflictMarkers(t *testing.T, path string) bool {
	t.Helper()
	c := e2eReadFile(t, path)
	return strings.Contains(c, "<<<<<<<") || strings.Contains(c, "=======") || strings.Contains(c, ">>>>>>>")
}

// e2eRebaseFeature rebases feature onto master so that a real git process
// invokes the binary as the registered merge driver.
func e2eRebaseFeature(t *testing.T, dir string) int {
	t.Helper()
	e2eGit(t, dir, false, "checkout", "-q", "feature")
	cmd := exec.Command("git", "rebase", "master")
	cmd.Dir = dir
	cmd.Env = e2eGitEnv()
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		t.Fatalf("running git rebase: %v", err)
	}
	return 0
}

const (
	e2eVerAncestor = "major: 0\nminor: 18\npatch: 2\n"
	e2eVerMaster   = "major: 0\nminor: 18\npatch: 4\n"
	e2eVerFeature  = "major: 0\nminor: 18\npatch: 3\nname: alpha\n"
	e2eVerResolved = "major: 0\nminor: 18\npatch: 5\nname: alpha\n"

	e2eChartAncestor    = "name: foo\nversion: 0.18.2\napiVersion: v2\nappVersion: 0.18.2\n"
	e2eChartMasterPure  = "name: foo\nversion: 0.18.4\napiVersion: v2\nappVersion: 0.18.4\n"
	e2eChartFeaturePure = "name: foo\nversion: 0.18.3\napiVersion: v2\nappVersion: 0.18.3\n"
	e2eChartResolved    = "name: foo\nversion: 0.18.5\napiVersion: v2\nappVersion: 0.18.5\n"

	e2eChartAncestorImpure = "name: foo\nversion: 0.18.2\ndescription: BASE\n"
	e2eChartMasterImpure   = "name: foo\nversion: 0.18.4\ndescription: MASTER\n"
	e2eChartFeatureImpure  = "name: foo\nversion: 0.18.3\ndescription: FEATURE\n"
)

// TestE2EDriverAutoResolvesVersionRebase asserts that a real `git rebase`
// invoking the compiled golem-semver binary as the registered merge driver
// auto-resolves a version.yaml conflict: no markers remain, the rebase
// completes, and the resolved content matches the deterministic SemVer engine
// (differs from a plain take-ours/take-theirs).
func TestE2EDriverAutoResolvesVersionRebase(t *testing.T) {
	dir := e2eInitConflictRepo(t, "version.yaml", e2eVerAncestor, e2eVerMaster, e2eVerFeature)
	if code := e2eRebaseFeature(t, dir); code != 0 {
		t.Fatalf("rebase exit = %d, want 0 (auto-resolved)", code)
	}
	path := filepath.Join(dir, "version.yaml")
	if e2eHasConflictMarkers(t, path) {
		t.Fatalf("conflict markers remain: %q", e2eReadFile(t, path))
	}
	got := e2eReadFile(t, path)
	if got != e2eVerResolved {
		t.Errorf("resolved version.yaml = %q, want %q", got, e2eVerResolved)
	}
	if got == e2eVerMaster || got == e2eVerFeature {
		t.Errorf("resolution must differ from a plain take-ours/theirs, got %q", got)
	}
}

// TestE2EDriverAutoResolvesPureChartRebase asserts a pure (version/appVersion-
// only) Chart.yaml conflict auto-resolves during a real rebase via the
// helm-charts/*/Chart.yaml attribute pattern.
func TestE2EDriverAutoResolvesPureChartRebase(t *testing.T) {
	rel := "helm-charts/foo/Chart.yaml"
	dir := e2eInitConflictRepo(t, rel, e2eChartAncestor, e2eChartMasterPure, e2eChartFeaturePure)
	if code := e2eRebaseFeature(t, dir); code != 0 {
		t.Fatalf("rebase exit = %d, want 0 (auto-resolved)", code)
	}
	path := filepath.Join(dir, rel)
	if e2eHasConflictMarkers(t, path) {
		t.Fatalf("conflict markers remain in %s", rel)
	}
	if got := e2eReadFile(t, path); got != e2eChartResolved {
		t.Errorf("resolved %s = %q, want %q", rel, got, e2eChartResolved)
	}
}

// TestE2EDriverFollowsGolemLayout asserts that a chart in the directory named by
// the repository's .golem.yaml auto-resolves during a real rebase.
func TestE2EDriverFollowsGolemLayout(t *testing.T) {
	rel := "deploy/charts/foo/Chart.yaml"
	dir := e2eInitConflictRepo(t, rel, e2eChartAncestor, e2eChartMasterPure, e2eChartFeaturePure)
	e2eWriteInto(t, dir, golemLayoutFile, "dirs:\n  helm-charts: deploy/charts\n")
	e2eInstall(t, e2eBinary(t), dir)
	if code := e2eRebaseFeature(t, dir); code != 0 {
		t.Fatalf("rebase exit = %d, want 0 (auto-resolved)", code)
	}
	if got := e2eReadFile(t, filepath.Join(dir, rel)); got != e2eChartResolved {
		t.Errorf("resolved %s = %q, want %q", rel, got, e2eChartResolved)
	}
}

// TestE2EDriverFailsClosedOnPlainMerge asserts the driver refuses to
// auto-resolve outside a rebase: a real plain `git merge` must leave conflict
// markers. Critically, the markers must carry the driver's own fallback
// labels ("ours"/"theirs", from mergeDriverFallback's `git merge-file -L ours
// -L base -L theirs`) rather than git's native merge labels (branch/ref names,
// e.g. "HEAD"/"feature") — proving the compiled driver was actually invoked
// and itself chose to fall back, not merely that git's own merge machinery
// produced markers because the driver was never invoked at all.
func TestE2EDriverFailsClosedOnPlainMerge(t *testing.T) {
	dir := e2eInitConflictRepo(t, "version.yaml", e2eVerAncestor, e2eVerMaster, e2eVerFeature)
	e2eGit(t, dir, false, "checkout", "-q", "feature")
	e2eGit(t, dir, true, "merge", "master") // expected to stop with a conflict
	path := filepath.Join(dir, "version.yaml")
	got := e2eReadFile(t, path)
	if !e2eHasConflictMarkers(t, path) {
		t.Fatalf("plain merge must leave conflict markers (fail-closed); got %q", got)
	}
	assertDriverFallbackMarkers(t, got)
}

// assertDriverFallbackMarkers asserts content carries the golem-semver merge
// driver's own fallback conflict-marker labels ("<<<<<<< ours" /
// ">>>>>>> theirs", from `git merge-file -L ours -L base -L theirs`) rather
// than git's native merge labels (which name branches/refs, e.g. "HEAD" or a
// branch name — never the literal word "ours"). This is the positive signal
// that the compiled external driver executed and deliberately deferred, as
// opposed to git's built-in merge machinery producing markers because the
// driver was never invoked (e.g. not registered, or registered but the
// pathname/attribute wiring silently failed to route the file to it).
func assertDriverFallbackMarkers(t *testing.T, content string) {
	t.Helper()
	for _, want := range []string{"<<<<<<< ours", ">>>>>>> theirs"} {
		if !strings.Contains(content, want) {
			t.Errorf("conflict markers %q do not carry the driver's own fallback labels (%q); "+
				"git's native merge labels branches/refs, so this content did not pass through the "+
				"compiled golem-semver merge driver's fallback path", content, want)
		}
	}
}

// TestE2EDriverFailsClosedOnImpureChartRebase asserts an impure Chart.yaml
// conflict (a non-version field also differs) falls back to real conflict
// markers during a rebase rather than silently guessing a merge, and that
// those markers again carry the driver's own fallback labels (see
// assertDriverFallbackMarkers), proving the driver itself ran and deferred
// rather than the rebase never routing the file to it at all.
func TestE2EDriverFailsClosedOnImpureChartRebase(t *testing.T) {
	rel := "helm-charts/foo/Chart.yaml"
	dir := e2eInitConflictRepo(t, rel, e2eChartAncestorImpure, e2eChartMasterImpure, e2eChartFeatureImpure)
	if e2eRebaseFeature(t, dir) == 0 {
		t.Fatal("impure chart rebase unexpectedly succeeded; must fail closed")
	}
	path := filepath.Join(dir, rel)
	got := e2eReadFile(t, path)
	if !e2eHasConflictMarkers(t, path) {
		t.Fatalf("impure chart conflict must leave markers (fail-closed); got %q", got)
	}
	assertDriverFallbackMarkers(t, got)
	e2eGit(t, dir, true, "rebase", "--abort")
}

// e2eAwkwardBinary copies the compiled binary to a path holding every character
// the driver command has to escape, so a test can also break or remove it.
func e2eAwkwardBinary(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(e2eBinary(t))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), `it's a "dir" $HOME %A 100%`)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, progName)
	if err := os.WriteFile(bin, data, 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

// TestE2EDriverAwkwardPaths asserts the registered command survives quoting: the
// binary's directory and git's %P both contain spaces.
func TestE2EDriverAwkwardPaths(t *testing.T) {
	cases := map[string][4]string{
		"my dir/it's/version.yaml": {e2eVerAncestor, e2eVerMaster, e2eVerFeature, e2eVerResolved},
		"helm-charts/my chart/Chart.yaml": {
			e2eChartAncestor, e2eChartMasterPure, e2eChartFeaturePure, e2eChartResolved,
		},
	}
	for rel, tc := range cases {
		dir := e2eInitConflictRepoWith(t, e2eAwkwardBinary(t), rel, tc[0], tc[1], tc[2])
		if code := e2eRebaseFeature(t, dir); code != 0 {
			t.Fatalf("%s: rebase exit = %d, want 0", rel, code)
		}
		if got := e2eReadFile(t, filepath.Join(dir, rel)); got != tc[3] {
			t.Errorf("resolved %s = %q, want %q", rel, got, tc[3])
		}
	}
}

// TestE2EUnrunnableDriverLeavesMarkers asserts that when the registered binary
// cannot run, the rebase stops with both sides in the file. Without the script's
// own fallback git would keep one side, unmarked.
func TestE2EUnrunnableDriverLeavesMarkers(t *testing.T) {
	// replace puts a different executable file at bin. It removes first because
	// the kernel can refuse to rewrite a just-executed file in place.
	replace := func(content string) func(*testing.T, string) {
		return func(t *testing.T, bin string) {
			if err := os.Remove(bin); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(bin, []byte(content), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	breakages := map[string]func(*testing.T, string){
		"removed": func(t *testing.T, bin string) {
			if err := os.Remove(bin); err != nil {
				t.Fatal(err)
			}
		},
		"not executable": func(t *testing.T, bin string) {
			if err := os.Chmod(bin, 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"empty":   replace(""),
		"garbage": replace("\x7fELF not really"),
	}
	for name, breakIt := range breakages {
		t.Run(name, func(t *testing.T) {
			bin := e2eAwkwardBinary(t)
			dir := e2eInitConflictRepoWith(t, bin, "version.yaml", e2eVerAncestor, e2eVerMaster, e2eVerFeature)
			breakIt(t, bin)
			assertRebaseStopsWithMarkers(t, dir)
		})
	}
}

// TestE2EBrokenConfigLeavesMarkers covers a binary that exits before the driver
// starts, because the config file in the working tree does not parse.
func TestE2EBrokenConfigLeavesMarkers(t *testing.T) {
	dir := e2eInitConflictRepo(t, "version.yaml", e2eVerAncestor, e2eVerMaster, e2eVerFeature)
	e2eWriteInto(t, dir, configFileName, ": [\n")
	assertRebaseStopsWithMarkers(t, dir)
}

// assertRebaseStopsWithMarkers rebases feature onto master and asserts it stops
// with the fallback's markers around both sides.
func assertRebaseStopsWithMarkers(t *testing.T, dir string) {
	t.Helper()
	if e2eRebaseFeature(t, dir) == 0 {
		t.Fatal("rebase succeeded; it must stop on the conflict")
	}
	got := e2eReadFile(t, filepath.Join(dir, "version.yaml"))
	assertDriverFallbackMarkers(t, got)
	for _, side := range []string{"patch: 4", "name: alpha"} {
		if !strings.Contains(got, side) {
			t.Errorf("conflicted file lost %q: %q", side, got)
		}
	}
}
