package cmd

import (
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// releaseWorkflowPath publishes the releases `update` reads.
const releaseWorkflowPath = "../../../.github/workflows/release.yaml"

// Releases must be published where `update` looks for them.
func TestReleaseWorkflowPublishesToUpdateRepo(t *testing.T) {
	data, err := os.ReadFile(releaseWorkflowPath)
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Env  map[string]string `yaml:"env"`
		Jobs map[string]struct {
			Steps []struct {
				Run string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatalf("parsing %s: %v", releaseWorkflowPath, err)
	}
	if got := workflow.Env["RELEASE_REPO"]; got != releaseRepo {
		t.Errorf("release repository = %q, update reads %q", got, releaseRepo)
	}
	creates := 0
	for _, job := range workflow.Jobs {
		for _, step := range job.Steps {
			if !strings.Contains(step.Run, "gh release create") {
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
