package cmd

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"udit.ca/golem-semver/internal/repoversion"
)

// fakeRepoGit is a scripted repoversion.Git for cmd tests.
type fakeRepoGit struct {
	height int
	sha    string
}

func (f fakeRepoGit) Height() (int, error)           { return f.height, nil }
func (f fakeRepoGit) ShortSHA() (string, error)      { return f.sha, nil }
func (f fakeRepoGit) TagExists(string) (bool, error) { return false, nil }
func (f fakeRepoGit) CreateTag(string) error         { return nil }

func withFakeRepoGit(t *testing.T, g repoversion.Git) {
	t.Helper()
	prev := repoVersionGit
	repoVersionGit = func(string) repoversion.Git { return g }
	t.Cleanup(func() { repoVersionGit = prev })
}

func TestRepoVersionReleasePlain(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 1\nminor: 2\npatch: 3\n")
	withFakeRepoGit(t, fakeRepoGit{})

	c, out, _ := newTestCmd()
	if err := runRepoVersion(c, &repoVersionOptions{file: f}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "1.2.3" {
		t.Errorf("plain output = %q", out.String())
	}
}

func TestRepoVersionPrereleaseJSON(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 1\nminor: 2\npatch: 3\nname: alpha\n")
	withFakeRepoGit(t, fakeRepoGit{height: 5, sha: "3b51683d"})

	c, out, _ := newTestCmd()
	if err := runRepoVersion(c, &repoVersionOptions{file: f, json: true}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		`"version_tag": "1.2.3-alpha.5.h3b51683d"`,
		`"base_version": "1.2.3"`,
		`"is_release": false`,
		`"major": 1`,
		`"minor": 2`,
		`"patch": 3`,
		`"name": "alpha"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("json output %q missing %q", got, want)
		}
	}
	if strings.Contains(got, `"build"`) {
		t.Errorf("json output %q should omit build when absent", got)
	}
}

func TestRepoVersionReleaseBuildJSON(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 1\nminor: 2\npatch: 3\nbuild: ci.42\n")
	withFakeRepoGit(t, fakeRepoGit{})

	c, out, _ := newTestCmd()
	if err := runRepoVersion(c, &repoVersionOptions{file: f, json: true}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		`"version_tag": "1.2.3+ci.42"`,
		`"base_version": "1.2.3"`,
		`"is_release": true`,
		`"major": 1`,
		`"minor": 2`,
		`"patch": 3`,
		`"build": "ci.42"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("json output %q missing %q", got, want)
		}
	}
	// A clean release has no prerelease name, so name must be omitted.
	if strings.Contains(got, `"name"`) {
		t.Errorf("json output %q should omit name for a clean release", got)
	}
}

func TestRepoVersionPrereleaseNameFlag(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 1\nminor: 2\npatch: 3\n")
	withFakeRepoGit(t, fakeRepoGit{height: 7, sha: "deadbeef"})

	c, out, _ := newTestCmd()
	if err := runRepoVersion(c, &repoVersionOptions{file: f, prereleaseName: "rc"}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "1.2.3-rc.7.hdeadbeef" {
		t.Errorf("override output = %q", out.String())
	}
}

func TestRepoVersionReadError(t *testing.T) {
	withFakeRepoGit(t, fakeRepoGit{})
	c, _, _ := newTestCmd()
	if code := exitCode(t, runRepoVersion(c, &repoVersionOptions{file: filepath.Join(t.TempDir(), "nope.yaml")})); code != ExitRuntime {
		t.Errorf("read error code = %d, want %d", code, ExitRuntime)
	}
}

func TestRepoVersionParseError(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "not-a-version\n")
	withFakeRepoGit(t, fakeRepoGit{})
	c, _, _ := newTestCmd()
	if code := exitCode(t, runRepoVersion(c, &repoVersionOptions{file: f})); code != ExitRuntime {
		t.Errorf("parse error code = %d, want %d", code, ExitRuntime)
	}
}

func TestRepoVersionInvalidTagPrefixFailsClosed(t *testing.T) {
	// Without --tag, an invalid prefix must still fail closed (exit 4) rather
	// than emitting a version_tag git can never create.
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 0\nminor: 3\npatch: 1\n")
	withFakeRepoGit(t, fakeRepoGit{})
	c, out, _ := newTestCmd()
	err := runRepoVersion(c, &repoVersionOptions{file: f, tagPrefix: "mytool v/", tagPrefixSet: true})
	if code := exitCode(t, err); code != ExitRuntime {
		t.Errorf("invalid prefix code = %d, want %d", code, ExitRuntime)
	}
	if strings.TrimSpace(out.String()) != "" {
		t.Errorf("no version_tag should be emitted on validation failure, got %q", out.String())
	}
}

func TestRepoVersionWriteErrors(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 1\nminor: 2\npatch: 3\n")
	withFakeRepoGit(t, fakeRepoGit{})

	// Plain output writer fails.
	c := &cobra.Command{}
	c.SetOut(failWriter{})
	c.SetErr(&bytes.Buffer{})
	if code := exitCode(t, runRepoVersion(c, &repoVersionOptions{file: f})); code != ExitRuntime {
		t.Errorf("plain write error code = %d, want %d", code, ExitRuntime)
	}
	// JSON output writer fails.
	c2 := &cobra.Command{}
	c2.SetOut(failWriter{})
	c2.SetErr(&bytes.Buffer{})
	if code := exitCode(t, runRepoVersion(c2, &repoVersionOptions{file: f, json: true})); code != ExitRuntime {
		t.Errorf("json write error code = %d, want %d", code, ExitRuntime)
	}
}

func TestRepoVersionThroughRoot(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 4\nminor: 0\npatch: 0\n")
	withFakeRepoGit(t, fakeRepoGit{})

	root := NewRootCmd()
	root.PersistentPreRunE = nil
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{cmdRepoVersion, "--file", f})
	if err := root.Execute(); err != nil {
		t.Fatalf("repo-version via root: %v", err)
	}
	if strings.TrimSpace(out.String()) != "4.0.0" {
		t.Errorf("root output = %q", out.String())
	}
}

// runGit runs a git command in dir and returns trimmed combined output.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// TestRepoVersionCreateTagRealRepo exercises the default ExecGit seam and --tag
// against a throwaway repository.
func TestRepoVersionCreateTagRealRepo(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 2\nminor: 5\npatch: 1\n")
	// Need at least one commit for a tag to attach to.
	runGit(t, dir, "commit", "--allow-empty", "-q", "-m", "init")

	c, out, _ := newTestCmd()
	if err := runRepoVersion(c, &repoVersionOptions{file: f, tag: true}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "2.5.1" {
		t.Errorf("output = %q", out.String())
	}
	tags := runGit(t, dir, "tag", "--list")
	if !strings.Contains(tags, "2.5.1") {
		t.Errorf("tag not created; tags = %q", tags)
	}
}

func TestRepoVersionTagPrefixPlain(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\n")
	withFakeRepoGit(t, fakeRepoGit{})

	c, out, _ := newTestCmd()
	if err := runRepoVersion(c, &repoVersionOptions{file: f}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "mytool/v0.3.1" {
		t.Errorf("plain output = %q, want mytool/v0.3.1", out.String())
	}
}

func TestRepoVersionTagPrefixJSON(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\nname: alpha\n")
	withFakeRepoGit(t, fakeRepoGit{height: 2, sha: "58992ac"})

	c, out, _ := newTestCmd()
	if err := runRepoVersion(c, &repoVersionOptions{file: f, json: true}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	// The prefix is carried on version_tag; base_version stays bare.
	if !strings.Contains(got, `"version_tag": "mytool/v0.3.1-alpha.2.h58992ac"`) {
		t.Errorf("json version_tag missing prefix: %q", got)
	}
	if !strings.Contains(got, `"base_version": "0.3.1"`) {
		t.Errorf("json base_version should stay bare: %q", got)
	}
}

func TestRepoVersionTagPrefixFlagOverrides(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\n")
	withFakeRepoGit(t, fakeRepoGit{})

	// Explicit --tag-prefix beats the version.yaml tagPrefix field.
	c, out, _ := newTestCmd()
	if err := runRepoVersion(c, &repoVersionOptions{file: f, tagPrefix: "cli/v", tagPrefixSet: true}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "cli/v0.3.1" {
		t.Errorf("flag override output = %q, want cli/v0.3.1", out.String())
	}
}

func TestRepoVersionTagPrefixEmptyFlagForcesBare(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\n")
	withFakeRepoGit(t, fakeRepoGit{})

	// An explicit empty --tag-prefix forces the bare tag despite version.yaml.
	c, out, _ := newTestCmd()
	if err := runRepoVersion(c, &repoVersionOptions{file: f, tagPrefix: "", tagPrefixSet: true}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "0.3.1" {
		t.Errorf("empty flag output = %q, want 0.3.1", out.String())
	}
}

func TestRepoVersionTagPrefixThroughRoot(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 0\nminor: 3\npatch: 1\n")
	withFakeRepoGit(t, fakeRepoGit{})

	// Exercises the flags.Changed("tag-prefix") wiring end to end.
	root := NewRootCmd()
	root.PersistentPreRunE = nil
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{cmdRepoVersion, "--file", f, "--tag-prefix", "mytool/v"})
	if err := root.Execute(); err != nil {
		t.Fatalf("repo-version via root: %v", err)
	}
	if strings.TrimSpace(out.String()) != "mytool/v0.3.1" {
		t.Errorf("root output = %q, want mytool/v0.3.1", out.String())
	}
}

func TestRepoVersionCreateTagPrefixedRealRepo(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\n")
	runGit(t, dir, "commit", "--allow-empty", "-q", "-m", "init")

	c, out, _ := newTestCmd()
	if err := runRepoVersion(c, &repoVersionOptions{file: f, tag: true}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "mytool/v0.3.1" {
		t.Errorf("output = %q, want mytool/v0.3.1", out.String())
	}
	tags := runGit(t, dir, "tag", "--list")
	if !strings.Contains(tags, "mytool/v0.3.1") {
		t.Errorf("prefixed tag not created; tags = %q", tags)
	}
}
