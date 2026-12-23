package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// chartFixture is a first-party Chart.yaml with a top-level version:/appVersion:
// plus a nested dependencies[].version: and other hand-authored fields.
const chartFixture = `name: mytool-operator
version: 0.51.0
apiVersion: v2
appVersion: 0.51.0
description: some chart
dependencies:
  - name: mytool-common
    version: 2.0.3
`

// runChart drives `resolve version-conflicts --mode chart` via the dispatcher.
func runChart(t *testing.T, opts *versionConflictsOptions) error {
	t.Helper()
	opts.mode = chartMode
	c, _, _ := newTestCmd()
	return runVersionConflicts(c, opts)
}

func TestChartResolvePureWritesOut(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	out := filepath.Join(dir, "Chart.yaml")
	writeFile(t, ours, chartFixture)
	writeFile(t, theirs, strings.Replace(chartFixture, "version: 0.51.0", "version: 0.52.0", 1))

	if err := runChart(t, &versionConflictsOptions{ours: ours, theirs: theirs, out: out}); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	data, _ := os.ReadFile(out)
	if !strings.Contains(string(data), "\nversion: 0.52.0\n") {
		t.Errorf("out did not get resolved version:\n%s", data)
	}
	// Nested dependency version preserved.
	if !strings.Contains(string(data), "    version: 2.0.3") {
		t.Errorf("nested dep version lost:\n%s", data)
	}
}

func TestChartResolveStdoutWhenNoOut(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	writeFile(t, ours, chartFixture)
	writeFile(t, theirs, strings.Replace(chartFixture, "version: 0.51.0", "version: 0.52.0", 1))

	c, out, _ := newTestCmd()
	if err := runVersionConflicts(c, &versionConflictsOptions{
		mode: chartMode, ours: ours, theirs: theirs,
	}); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !strings.Contains(out.String(), "\nversion: 0.52.0\n") {
		t.Errorf("stdout = %q", out.String())
	}
}

func TestChartResolveImpureExit2WritesNothing(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	out := filepath.Join(dir, "Chart.yaml")
	writeFile(t, ours, chartFixture)
	theirsText := strings.Replace(chartFixture, "version: 0.51.0", "version: 0.52.0", 1)
	theirsText = strings.Replace(theirsText, "description: some chart", "description: changed", 1)
	writeFile(t, theirs, theirsText)

	err := runChart(t, &versionConflictsOptions{ours: ours, theirs: theirs, out: out})
	if code := exitCode(t, err); code != ExitChartImpure {
		t.Fatalf("exit code = %d, want %d", code, ExitChartImpure)
	}
	if !strings.Contains(err.Error(), "impure:") {
		t.Errorf("error = %q, want impure message", err.Error())
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Error("impure conflict must not write --out")
	}
}

func TestChartResolveHardFailExit1OnBadVersion(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	writeFile(t, ours, chartFixture)
	writeFile(t, theirs, strings.Replace(chartFixture, "version: 0.51.0", "version: not-semver", 1))

	err := runChart(t, &versionConflictsOptions{ours: ours, theirs: theirs})
	if code := exitCode(t, err); code != ExitChartHardFail {
		t.Fatalf("exit code = %d, want %d", code, ExitChartHardFail)
	}
}

func TestChartResolveHardFailExit1OnUnreadableInput(t *testing.T) {
	dir := t.TempDir()
	err := runChart(t, &versionConflictsOptions{
		ours:   filepath.Join(dir, "missing.yaml"),
		theirs: filepath.Join(dir, "missing2.yaml"),
	})
	if code := exitCode(t, err); code != ExitChartHardFail {
		t.Fatalf("exit code = %d, want %d", code, ExitChartHardFail)
	}
}

func TestUnknownModeIsUsageError(t *testing.T) {
	c, _, _ := newTestCmd()
	err := runVersionConflicts(c, &versionConflictsOptions{mode: "bogus", ours: "x", theirs: "y"})
	if code := exitCode(t, err); code != ExitUsage {
		t.Fatalf("exit code = %d, want %d", code, ExitUsage)
	}
}

func TestModeRejectedWithInstall(t *testing.T) {
	c, _, _ := newTestCmd()
	err := runVersionConflicts(c, &versionConflictsOptions{mode: chartMode, install: true})
	if code := exitCode(t, err); code != ExitUsage {
		t.Fatalf("exit code = %d, want %d", code, ExitUsage)
	}
}

func TestIsChartPath(t *testing.T) {
	cases := map[string]bool{
		"helm-charts/mytool-crds/Chart.yaml": true,
		"helm-charts/foo/Chart.yaml":         true,
		"helm-charts/a/b/Chart.yaml":         true, // git passes %P with '*' matching slashes
		"version.yaml":                       false,
		"helm-charts/foo/values.yaml":        false,
		"Chart.yaml":                         false,
		"deep/helm-charts/foo/Chart.yaml":    false,
		"charts/foo/Chart.yaml":              false, // the directory name before golem 1.2
	}
	for path, want := range cases {
		if got := isChartPath(path); got != want {
			t.Errorf("isChartPath(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestResolveMergeDriverContentSelectsMode(t *testing.T) {
	// Chart path -> surgical resolution.
	theirsChart := strings.Replace(chartFixture, "version: 0.51.0", "version: 0.52.0", 1)
	content, ok := resolveMergeDriverContent(chartFixture, theirsChart, "helm-charts/foo/Chart.yaml")
	if !ok || !strings.Contains(content, "\nversion: 0.52.0\n") {
		t.Errorf("chart path: ok=%v content=%q", ok, content)
	}
	// Chart impure -> not resolvable (driver falls back to markers).
	impure := strings.Replace(theirsChart, "description: some chart", "description: changed", 1)
	if _, ok := resolveMergeDriverContent(chartFixture, impure, "helm-charts/foo/Chart.yaml"); ok {
		t.Error("impure chart conflict must not auto-resolve")
	}
	// Non-chart path -> wholesale version.yaml resolution.
	content, ok = resolveMergeDriverContent("major: 0\nminor: 18\npatch: 2\n", "major: 0\nminor: 18\npatch: 3\n", "version.yaml")
	if !ok || !strings.Contains(content, "patch: 3") {
		t.Errorf("version path: ok=%v content=%q", ok, content)
	}
}

func TestInstallRegistersChartAttribute(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	chdir(t, dir)
	t.Setenv("HOME", t.TempDir())

	c, _, _ := newTestCmd()
	if err := installMergeDriver(c, false); err != nil {
		t.Fatalf("install: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".git", "info", "attributes"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{mergeDriverVersionAttribute, mergeDriverChartAttribute} {
		if !strings.Contains(string(data), want) {
			t.Errorf(".git/info/attributes missing %q:\n%s", want, data)
		}
	}
}

func TestChartResolveMissingSideIsUsageError(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.yaml")
	writeFile(t, ours, chartFixture)
	// Only --ours set: the dispatcher routes to chart resolve, which then rejects
	// the missing --theirs as a usage error.
	c, _, _ := newTestCmd()
	err := runVersionConflicts(c, &versionConflictsOptions{mode: chartMode, ours: ours})
	if code := exitCode(t, err); code != ExitUsage {
		t.Fatalf("exit code = %d, want %d", code, ExitUsage)
	}
}

func TestChartResolveWriteErrorIsHardFail(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "ours.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	writeFile(t, ours, chartFixture)
	writeFile(t, theirs, strings.Replace(chartFixture, "version: 0.51.0", "version: 0.52.0", 1))
	// --out is a directory, so the write fails.
	err := runChart(t, &versionConflictsOptions{ours: ours, theirs: theirs, out: dir})
	if code := exitCode(t, err); code != ExitChartHardFail {
		t.Fatalf("exit code = %d, want %d", code, ExitChartHardFail)
	}
}

func TestMergeDriverChartPathResolvesDuringRebase(t *testing.T) {
	dir := t.TempDir()
	ours := filepath.Join(dir, "Chart.yaml")
	theirs := filepath.Join(dir, "theirs.yaml")
	writeFile(t, ours, chartFixture)
	writeFile(t, theirs, strings.Replace(chartFixture, "version: 0.51.0", "version: 0.52.0", 1))

	restore := conflictRebaseInProgress
	conflictRebaseInProgress = func() bool { return true }
	defer func() { conflictRebaseInProgress = restore }()

	// Route through the hidden merge-driver command with a chart %P so the 4-arg
	// path (path selection) is exercised end to end.
	c, _, _ := newTestCmd()
	root := newResolveVersionConflictsCmd()
	root.SetOut(c.OutOrStdout())
	root.SetErr(c.ErrOrStderr())
	root.SetArgs([]string{"merge-driver", "base", ours, theirs, "helm-charts/foo/Chart.yaml"})
	if err := root.Execute(); err != nil {
		t.Fatalf("merge-driver: %v", err)
	}
	data, _ := os.ReadFile(ours)
	if !strings.Contains(string(data), "\nversion: 0.52.0\n") {
		t.Errorf("chart not resolved in place:\n%s", data)
	}
}
