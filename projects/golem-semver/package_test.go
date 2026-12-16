package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const (
	// packageScript builds the plugin release archives.
	packageScript = "../../.github/scripts/package-plugin.sh"
	// releaseDir is where GoReleaser picks those archives up.
	releaseDir = "./artifacts/release/"
	linuxAMD64 = "linux/amd64"
)

// runPackage runs the packaging script for platforms into dir.
func runPackage(t *testing.T, dir, platforms string, args ...string) (string, error) {
	t.Helper()
	command := exec.Command("bash", append([]string{packageScript}, args...)...)
	command.Env = append(os.Environ(), "PLUGIN_OUT_DIR="+dir, "PLUGIN_PLATFORMS="+platforms)
	out, err := command.CombinedOutput()
	return string(out), err
}

// readArchive returns the headers and contents of a tar.gz's regular files.
func readArchive(t *testing.T, path string) (map[string]*tar.Header, map[string][]byte) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	headers, contents := map[string]*tar.Header{}, map[string][]byte{}
	reader := tar.NewReader(gz)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return headers, contents
		}
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(header.Name, ".") {
			t.Errorf("entry %q: gol rejects the archive root", header.Name)
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		data, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		headers[header.Name], contents[header.Name] = header, data
	}
}

func assertPackage(t *testing.T, dir, asset, binary string) {
	t.Helper()
	path := filepath.Join(dir, asset)
	headers, contents := readArchive(t, path)
	for _, name := range []string{"plugin.yaml", "README.md", "Taskfile.yml", binary} {
		if headers[name] == nil {
			t.Fatalf("%s has no %s", asset, name)
		}
	}
	if len(headers) != 4 {
		t.Errorf("%s holds %d files, want 4", asset, len(headers))
	}
	if headers[binary].Mode&0o111 == 0 {
		t.Errorf("%s: %s is not executable", asset, binary)
	}
	var manifest struct {
		pluginManifest `yaml:",inline"`
		Prebuilt       bool `yaml:"prebuilt"`
	}
	if err := yaml.Unmarshal(contents["plugin.yaml"], &manifest); err != nil {
		t.Fatal(err)
	}
	source := loadManifest(t)
	if manifest.Name != pluginName || !manifest.Prebuilt || manifest.Version != source.Version {
		t.Errorf("%s manifest: name %q, prebuilt %v, version %q", asset, manifest.Name, manifest.Prebuilt, manifest.Version)
	}
	if manifest.Command != "./"+binary {
		t.Errorf("%s command = %q, want %q", asset, manifest.Command, "./"+binary)
	}
}

func TestPackagePluginArchives(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, "golem-plugin-semver-darwin-amd64.tar.gz")
	if err := os.WriteFile(stale, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := runPackage(t, dir, linuxAMD64+" windows/arm64"); err != nil {
		t.Fatalf("packaging: %v\n%s", err, out)
	}
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("an earlier run's archive survived: %v", err)
	}
	assertPackage(t, dir, "golem-plugin-semver-linux-amd64.tar.gz", "bin/golem-semver")
	assertPackage(t, dir, "golem-plugin-semver-windows-arm64.tar.gz", "bin/golem-semver.exe")
}

func TestPackagePluginRefusals(t *testing.T) {
	version := loadManifest(t).Version
	cases := map[string]struct{ tag, want string }{
		"another version's tag":  {"v999.0.0", "it must be v" + version + " or v" + version + "-<prerelease>"},
		"tag without v":          {version, "it must be v" + version},
		"overrides on a release": {"v" + version, "cannot be set for the release"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			out, err := runPackage(t, dir, linuxAMD64, tc.tag)
			if err == nil || !strings.Contains(out, tc.want) {
				t.Errorf("err = %v, output = %s", err, out)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
				t.Errorf("refused run left %v (%v)", entries, err)
			}
		})
	}
}

type extraFile struct {
	Glob string `yaml:"glob"`
}

type publishConfig struct {
	Before struct {
		Hooks []string `yaml:"hooks"`
	} `yaml:"before"`
	Builds []struct {
		GOOS   []string `yaml:"goos"`
		GOARCH []string `yaml:"goarch"`
	} `yaml:"builds"`
	Checksum struct {
		ExtraFiles []extraFile `yaml:"extra_files"`
	} `yaml:"checksum"`
	Release struct {
		ExtraFiles []extraFile `yaml:"extra_files"`
	} `yaml:"release"`
}

// scriptPlatforms is the packaging script's default os/arch list.
func scriptPlatforms(t *testing.T) []string {
	t.Helper()
	pattern := regexp.MustCompile(`PLUGIN_PLATFORMS:-([^}]+)\}`)
	for _, match := range pattern.FindAllStringSubmatch(string(readFile(t, packageScript)), -1) {
		if strings.Contains(match[1], "/") {
			return strings.Fields(match[1])
		}
	}
	t.Fatal("the script has no default platform list")
	return nil
}

// packageGlobs are the release paths of the packages for platforms.
func packageGlobs(platforms []string) []string {
	globs := make([]string, 0, len(platforms))
	for _, platform := range platforms {
		globs = append(globs, releaseDir+"golem-plugin-semver-"+strings.ReplaceAll(platform, "/", "-")+".tar.gz")
	}
	slices.Sort(globs)
	return globs
}

func sortedGlobs(files []extraFile) []string {
	globs := make([]string, 0, len(files))
	for _, file := range files {
		globs = append(globs, file.Glob)
	}
	slices.Sort(globs)
	return globs
}

func TestReleasePublishesPluginArchives(t *testing.T) {
	var config publishConfig
	if err := yaml.Unmarshal(readFile(t, "../../.goreleaser.yaml"), &config); err != nil {
		t.Fatal(err)
	}
	script := strings.TrimPrefix(packageScript, "../../")
	if !slices.ContainsFunc(config.Before.Hooks, func(hook string) bool { return strings.Contains(hook, script) }) {
		t.Errorf("no release hook runs %s: %v", script, config.Before.Hooks)
	}
	if len(config.Builds) != 1 {
		t.Fatalf("builds = %d, want 1", len(config.Builds))
	}
	build := config.Builds[0]
	platforms := make([]string, 0, len(build.GOOS)*len(build.GOARCH))
	for _, goos := range build.GOOS {
		for _, goarch := range build.GOARCH {
			platforms = append(platforms, goos+"/"+goarch)
		}
	}
	want := packageGlobs(platforms)
	if got := packageGlobs(scriptPlatforms(t)); !slices.Equal(got, want) {
		t.Errorf("the script packages %v, the release builds %v", got, want)
	}
	for section, files := range map[string][]extraFile{
		"checksum": config.Checksum.ExtraFiles,
		"release":  config.Release.ExtraFiles,
	} {
		if got := sortedGlobs(files); !slices.Equal(got, want) {
			t.Errorf("%s extra_files = %v, want %v", section, got, want)
		}
	}
}
