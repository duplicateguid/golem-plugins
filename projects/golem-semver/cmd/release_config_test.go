package cmd

import (
	"os"
	"path"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// releaseConfigPath is GoReleaser's configuration, at the workspace root.
const releaseConfigPath = "../../../.goreleaser.yaml"

type releaseWorkspaceConfig struct {
	ProjectName string `yaml:"project_name"`
	Builds      []struct {
		Dir     string   `yaml:"dir"`
		LDFlags []string `yaml:"ldflags"`
	} `yaml:"builds"`
	Release struct {
		GitHub struct {
			Owner string `yaml:"owner"`
			Name  string `yaml:"name"`
		} `yaml:"github"`
	} `yaml:"release"`
}

func loadReleaseWorkspaceConfig(t *testing.T) releaseWorkspaceConfig {
	t.Helper()
	data, err := os.ReadFile(releaseConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	var config releaseWorkspaceConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		t.Fatalf("parsing %s: %v", releaseConfigPath, err)
	}
	return config
}

// Releases must be published where `update` looks for them, under the binary
// name it installs.
func TestReleaseConfigPublishesToUpdateRepo(t *testing.T) {
	config := loadReleaseWorkspaceConfig(t)
	if got := config.Release.GitHub.Owner + "/" + config.Release.GitHub.Name; got != releaseRepo {
		t.Errorf("release repository = %q, update reads %q", got, releaseRepo)
	}
	if config.ProjectName != progName {
		t.Errorf("project_name = %q, want %q", config.ProjectName, progName)
	}
}

// moduleLine returns the module path go.mod declares.
func moduleLine(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(data)) {
		if rest, ok := strings.CutPrefix(line, "module "); ok {
			return strings.TrimSpace(rest)
		}
	}
	t.Fatal("go.mod has no module line")
	return ""
}

// The linker ignores an -X naming a package that does not exist, so a release
// would ship without its version and nothing would fail.
func TestReleaseConfigBuildsThisModule(t *testing.T) {
	config := loadReleaseWorkspaceConfig(t)
	if len(config.Builds) != 1 {
		t.Fatalf("builds = %d, want 1", len(config.Builds))
	}
	build := config.Builds[0]
	if want := path.Join("projects", progName); build.Dir != want {
		t.Errorf("build dir = %q, want %q", build.Dir, want)
	}
	prefix := "-X " + moduleLine(t) + "/cmd."
	stamped := 0
	for _, flag := range build.LDFlags {
		if !strings.HasPrefix(flag, "-X ") {
			continue
		}
		stamped++
		if !strings.HasPrefix(flag, prefix) {
			t.Errorf("ldflag %q does not target this module (%q)", flag, prefix)
		}
	}
	if stamped == 0 {
		t.Error("the release build stamps no version")
	}
}
