package cmd

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// releaseWorkflowPath publishes the releases `update` reads.
const releaseWorkflowPath = "../../../.github/workflows/release.yaml"

// Jobs and step names of the release workflow.
const (
	jobSelect  = "plugins"
	jobPackage = "package"
	jobSign    = "sign"
	jobPublish = "publish"

	stepRefuseRef = "Refuse any ref but main"
	stepSelect    = "Select the plugins to release"
	stepRelease   = "Create the tag and the release"

	releaseCommand = "gh release create"
	notesStartFlag = "--notes-start-tag"
	noReleases     = "releases=[]"
	notSigned      = "sign=false"
)

type workflowStep struct {
	Name string         `yaml:"name"`
	Uses string         `yaml:"uses"`
	Run  string         `yaml:"run"`
	With map[string]any `yaml:"with"`
}

type workflowJob struct {
	Permissions map[string]string `yaml:"permissions"`
	Steps       []workflowStep    `yaml:"steps"`
}

type releaseWorkflow struct {
	Permissions map[string]string      `yaml:"permissions"`
	Env         map[string]string      `yaml:"env"`
	Jobs        map[string]workflowJob `yaml:"jobs"`
}

func loadReleaseWorkflow(t *testing.T) releaseWorkflow {
	t.Helper()
	data, err := os.ReadFile(releaseWorkflowPath)
	if err != nil {
		t.Fatal(err)
	}
	var workflow releaseWorkflow
	if err := yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatalf("parsing %s: %v", releaseWorkflowPath, err)
	}
	return workflow
}

// stepScript returns the script of the step of job called name.
func stepScript(t *testing.T, job, name string) string {
	t.Helper()
	for _, step := range loadReleaseWorkflow(t).Jobs[job].Steps {
		if step.Name == name {
			return step.Run
		}
	}
	t.Fatalf("job %q has no step %q", job, name)
	return ""
}

// Releases must be published where `update` looks for them.
func TestReleaseWorkflowPublishesToUpdateRepo(t *testing.T) {
	workflow := loadReleaseWorkflow(t)
	if got := workflow.Env["RELEASE_REPO"]; got != releaseRepo {
		t.Errorf("release repository = %q, update reads %q", got, releaseRepo)
	}
	creates := 0
	for _, job := range workflow.Jobs {
		for _, step := range job.Steps {
			if !strings.Contains(step.Run, releaseCommand) {
				continue
			}
			creates++
			if !strings.Contains(step.Run, `--repo "$RELEASE_REPO"`) {
				t.Errorf("the release is not created in RELEASE_REPO:\n%s", step.Run)
			}
		}
	}
	if creates != 1 {
		t.Errorf("steps creating a release = %d, want 1", creates)
	}
}

// Each job holds only what it needs: tests and packaging cannot write, and
// only signing can ask for an identity token.
func TestReleaseWorkflowPermissions(t *testing.T) {
	workflow := loadReleaseWorkflow(t)
	readOnly := map[string]string{"contents": "read"}
	want := map[string]map[string]string{
		jobSelect:  readOnly,
		jobPackage: readOnly,
		jobSign:    {"id-token": "write"},
		jobPublish: {"contents": "write"},
	}
	if len(workflow.Jobs) != len(want) {
		t.Errorf("jobs = %d, want %d", len(workflow.Jobs), len(want))
	}
	for name, permissions := range want {
		got := workflow.Jobs[name].Permissions
		if got == nil {
			got = workflow.Permissions
		}
		if !maps.Equal(got, permissions) {
			t.Errorf("job %q permissions = %v, want %v", name, got, permissions)
		}
	}
}

func TestReleaseWorkflowSteps(t *testing.T) {
	for name, job := range loadReleaseWorkflow(t).Jobs {
		for _, step := range job.Steps {
			if strings.Contains(step.Run, "${{") {
				t.Errorf("job %q expands an expression inside a script:\n%s", name, step.Run)
			}
			if strings.HasPrefix(step.Uses, "actions/checkout@") && step.With["persist-credentials"] != false {
				t.Errorf("job %q leaves the token in the checkout", name)
			}
			if strings.Contains(step.Run, " test ") && name != jobPackage {
				t.Errorf("job %q runs tests; only %q may", name, jobPackage)
			}
		}
	}
}

// runStep runs a step's script in dir as the runner would, with env added.
func runStep(t *testing.T, dir, script string, env ...string) (string, error) {
	t.Helper()
	command := exec.Command("bash", "-c", script)
	command.Dir = dir
	command.Env = append(os.Environ(), env...)
	out, err := command.CombinedOutput()
	return string(out), err
}

func TestReleaseWorkflowRefusesOtherRefs(t *testing.T) {
	script := stepScript(t, jobSelect, stepRefuseRef)
	cases := map[string]bool{
		"refs/heads/main":    true,
		"refs/heads/feature": false,
		"refs/tags/main":     false,
	}
	for ref, allowed := range cases {
		out, err := runStep(t, t.TempDir(), script, "GITHUB_REF="+ref)
		if (err == nil) != allowed {
			t.Errorf("ref %q: error = %v, want allowed = %v\n%s", ref, err, allowed, out)
		}
	}
}

// fakeTool puts an executable called name, running script, first on PATH and
// returns the PATH assignment.
func fakeTool(t *testing.T, name, script string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/usr/bin/env bash\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return "PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH")
}

// selectRepo is a repository whose plugin "one" was released at 1.0.0 and now
// says 1.1.0, "two" was never released, and "three" is released as it stands.
func selectRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, role := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+role+"_NAME", "tester")
		t.Setenv("GIT_"+role+"_EMAIL", "tester@example.invalid")
	}
	dir := t.TempDir()
	for plugin, version := range map[string]string{"one": "1.1.0", "two": "0.1.0", "three": "2.0.0"} {
		project := filepath.Join(dir, "projects", "golem-"+plugin)
		if err := os.MkdirAll(project, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(project, "version.yaml"), []byte(version), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "-A"},
		{"commit", "-q", "-m", "one"},
		{"tag", "projects/golem-one/v1.0.0"},
		{"tag", "projects/golem-three/v2.0.0"},
		{"commit", "-q", "--allow-empty", "-m", "two"},
	} {
		command := exec.Command("git", args...)
		command.Dir = dir
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

func TestReleaseWorkflowSelects(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	script := stepScript(t, jobSelect, stepSelect)
	// The fake go answers repo-version with the version file's content.
	fakeGo := fakeTool(t, "go", `cat "${@: -1}"`)

	cases := map[string]struct {
		requested string
		want      []string
		wantErr   bool
	}{
		"with a previous release": {requested: "one", want: []string{
			`releases=[{"plugin":"one","version":"1.1.0","tag":"projects/golem-one/v1.1.0",` +
				`"previous":"projects/golem-one/v1.0.0"}]`, notSigned}},
		"first release": {requested: "two", want: []string{
			`releases=[{"plugin":"two","version":"0.1.0","tag":"projects/golem-two/v0.1.0","previous":""}]`}},
		"already released": {requested: "three", want: []string{noReleases, notSigned}},
		"path traversal":   {requested: "../one", wantErr: true},
		"second line":      {requested: "one\n../two", wantErr: true},
		"leading dash":     {requested: "-one", wantErr: true},
		"upper case":       {requested: "One", wantErr: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := selectRepo(t)
			output := filepath.Join(t.TempDir(), "output")
			out, err := runStep(t, dir, script, fakeGo,
				"REQUESTED="+tc.requested, "BEFORE=", "GITHUB_OUTPUT="+output)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr = %v\n%s", err, tc.wantErr, out)
			}
			if tc.wantErr {
				return
			}
			got, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range tc.want {
				if !strings.Contains(string(got), line+"\n") {
					t.Errorf("output lacks %q:\n%s", line, got)
				}
			}
		})
	}
}

// Release notes start at the plugin's own previous tag, not at whichever
// plugin was released last.
func TestReleaseWorkflowNotesStartTag(t *testing.T) {
	script := stepScript(t, jobPublish, stepRelease)
	cases := map[string]string{
		"with a previous release": "projects/golem-one/v1.0.0",
		"first release":           "",
	}
	for name, previous := range cases {
		t.Run(name, func(t *testing.T) {
			record := filepath.Join(t.TempDir(), "gh.args")
			// The release does not exist yet, so viewing it fails.
			fakeGh := fakeTool(t, "gh", `[ "$2" = view ] && exit 1; echo "$@" >"$GH_ARGS"`)
			out, err := runStep(t, t.TempDir(), script, fakeGh, "GH_ARGS="+record, "PREVIOUS="+previous,
				"TAG=projects/golem-one/v1.1.0", "VERSION=1.1.0", "PLUGIN=one",
				"RELEASE_REPO="+releaseRepo, "GITHUB_SHA=abc")
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			got, err := os.ReadFile(record)
			if err != nil {
				t.Fatal(err)
			}
			has := strings.Contains(string(got), notesStartFlag)
			if has != (previous != "") || (has && !strings.Contains(string(got), notesStartFlag+" "+previous)) {
				t.Errorf("previous %q: gh ran with %s", previous, got)
			}
		})
	}
}
