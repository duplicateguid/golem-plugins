package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseChartDir(t *testing.T) {
	cases := map[string]string{
		"":                                    "helm-charts",
		"dirs:\n  images: docker\n":           "helm-charts",
		"dirs:\n  helm-charts: charts\n":      "charts",
		"dirs:\n  helm-charts: ./deploy/k8s/": "deploy/k8s",
	}
	for content, want := range cases {
		if got, err := parseChartDir([]byte(content)); err != nil || got != want {
			t.Errorf("parseChartDir(%q) = %q, %v; want %q", content, got, err, want)
		}
	}
	for _, bad := range []string{"../out", "a/../b", ".", "/abs", "my charts", "*"} {
		if got, err := parseChartDir([]byte("dirs:\n  helm-charts: '" + bad + "'\n")); err == nil {
			t.Errorf("parseChartDir accepted %q as %q", bad, got)
		}
	}
	if _, err := parseChartDir([]byte("dirs: [")); err == nil {
		t.Error("parseChartDir accepted malformed YAML")
	}
}

func TestInstallMergeDriverChartDir(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	isolateGitGlobal(t, t.TempDir())
	sub := filepath.Join(dir, "deploy", "charts")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, golemLayoutFile), "dirs:\n  helm-charts: deploy/charts\n")
	chdir(t, sub)

	c, _, _ := newTestCmd()
	if err := installMergeDriver(c, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".git", "info", "attributes"))
	if err != nil {
		t.Fatal(err)
	}
	want := "version.yaml merge=golem-semver-version\ndeploy/charts/*/Chart.yaml merge=golem-semver-version\n"
	if string(data) != want {
		t.Errorf("attributes = %q, want %q", data, want)
	}
}

func TestInstallMergeDriverInvalidLayout(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	isolateGitGlobal(t, t.TempDir())
	writeFile(t, filepath.Join(dir, golemLayoutFile), "dirs:\n  helm-charts: ../elsewhere\n")
	chdir(t, dir)

	c, _, _ := newTestCmd()
	err := installMergeDriver(c, false)
	if code := exitCode(t, err); code != ExitRuntime || !strings.Contains(err.Error(), golemLayoutFile) {
		t.Errorf("code = %d, err = %v; want %d naming %s", code, err, ExitRuntime, golemLayoutFile)
	}
	if _, statErr := os.Stat(filepath.Join(dir, ".git", "info", "attributes")); statErr == nil {
		t.Error("a refused install must register nothing")
	}
}
