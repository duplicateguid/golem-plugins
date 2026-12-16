package selfupdate

import (
	"os"
	"strings"
	"testing"
	"text/template"

	"gopkg.in/yaml.v3"
)

// releaseConfigPath is GoReleaser's configuration, at the workspace root.
const releaseConfigPath = "../../../../.goreleaser.yaml"

// releaseConfig is the part of .goreleaser.yaml that `update` depends on.
type releaseConfig struct {
	ProjectName string `yaml:"project_name"`
	Builds      []struct {
		Binary string   `yaml:"binary"`
		GOOS   []string `yaml:"goos"`
		GOARCH []string `yaml:"goarch"`
	} `yaml:"builds"`
	Archives []struct {
		NameTemplate    string   `yaml:"name_template"`
		Formats         []string `yaml:"formats"`
		FormatOverrides []struct {
			GOOS    string   `yaml:"goos"`
			Formats []string `yaml:"formats"`
		} `yaml:"format_overrides"`
	} `yaml:"archives"`
	Checksum struct {
		NameTemplate string `yaml:"name_template"`
		Algorithm    string `yaml:"algorithm"`
	} `yaml:"checksum"`
}

func loadReleaseConfig(t *testing.T) releaseConfig {
	t.Helper()
	data, err := os.ReadFile(releaseConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	var config releaseConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		t.Fatalf("parsing %s: %v", releaseConfigPath, err)
	}
	if len(config.Builds) != 1 || len(config.Archives) != 1 {
		t.Fatalf("want one build and one archive, got %d and %d", len(config.Builds), len(config.Archives))
	}
	return config
}

// releasedName is the archive name GoReleaser would produce for one platform.
func releasedName(t *testing.T, config releaseConfig, goos, goarch string) string {
	t.Helper()
	archive := config.Archives[0]
	format := archive.Formats[0]
	for _, override := range archive.FormatOverrides {
		if override.GOOS == goos {
			format = override.Formats[0]
		}
	}
	name, err := template.New("name").Parse(archive.NameTemplate)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	data := map[string]string{"ProjectName": config.ProjectName, "Version": "1.2.3", "Os": goos, "Arch": goarch}
	if err := name.Execute(&out, data); err != nil {
		t.Fatal(err)
	}
	return out.String() + "." + format
}

func TestReleaseConfigMatchesUpdater(t *testing.T) {
	config := loadReleaseConfig(t)
	build := config.Builds[0]
	if build.Binary != config.ProjectName {
		t.Errorf("binary %q and project_name %q differ", build.Binary, config.ProjectName)
	}
	for _, goos := range build.GOOS {
		for _, goarch := range build.GOARCH {
			want := AssetName(build.Binary, "1.2.3", goos, goarch)
			if got := releasedName(t, config, goos, goarch); got != want {
				t.Errorf("%s/%s: released %q, update downloads %q", goos, goarch, got, want)
			}
		}
	}
	if config.Checksum.NameTemplate != checksumsName || config.Checksum.Algorithm != "sha256" {
		t.Errorf("checksum = %+v, want %s with sha256", config.Checksum, checksumsName)
	}
}
