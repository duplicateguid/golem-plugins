package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"udit.ca/golem-semver/internal/selfupdate"
)

const (
	// packageScript builds a plugin's release assets.
	packageScript = "../../.github/scripts/package-plugin.sh"
	// workspaceRoot is the repository root, seen from this module.
	workspaceRoot = "../.."
	// repoDescriptorName names both the committed descriptor and the release one.
	repoDescriptorName = "golem-plugins.yaml"
	// pluginTagPattern is how every plugin of this repository tags a release.
	pluginTagPattern = "projects/golem-{name}/v{version}"
	linuxAMD64       = "linux/amd64"
	windowsARM64     = "windows/arm64"
	binaryName       = "golem-semver"
)

// releaseTag is this plugin's tag for version.
func releaseTag(version string) string { return "projects/golem-semver/v" + version }

// runPackage runs the packaging script for platforms into dir.
func runPackage(t *testing.T, dir, platforms string, args ...string) (string, error) {
	t.Helper()
	command := exec.Command("bash", append([]string{packageScript}, args...)...)
	command.Env = append(os.Environ(), "PLUGIN_OUT_DIR="+dir, "PLUGIN_PLATFORMS="+platforms)
	out, err := command.CombinedOutput()
	return string(out), err
}

// readArchive returns the headers and contents of a tar.gz's regular files.
func readArchive(t *testing.T, file string) (map[string]*tar.Header, map[string][]byte) {
	t.Helper()
	f, err := os.Open(file)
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

// assertPackage checks a plugin package and returns the binary it holds.
func assertPackage(t *testing.T, dir, asset, binary string) []byte {
	t.Helper()
	headers, contents := readArchive(t, filepath.Join(dir, asset))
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
	return contents[binary]
}

func TestPackagePluginAssets(t *testing.T) {
	version := loadManifest(t).Version
	dir := t.TempDir()
	stale := []string{
		"golem-plugin-semver-darwin-amd64.tar.gz",
		"golem-semver_0.0.1_darwin_amd64.tar.gz",
		"golem-semver_0.0.1_windows_amd64.zip",
		"checksums.txt.sig",
	}
	for _, name := range stale {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("stale"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := runPackage(t, dir, linuxAMD64+" "+windowsARM64, pluginName); err != nil {
		t.Fatalf("packaging: %v\n%s", err, out)
	}
	for _, name := range stale {
		if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("an earlier run's %s survived: %v", name, err)
		}
	}

	binaries := map[string][]byte{
		linuxAMD64:   assertPackage(t, dir, "golem-plugin-semver-linux-amd64.tar.gz", "bin/"+binaryName),
		windowsARM64: assertPackage(t, dir, "golem-plugin-semver-windows-arm64.tar.gz", "bin/"+binaryName+".exe"),
	}
	for platform, binary := range binaries {
		t.Run("update "+platform, func(t *testing.T) { assertUpdates(t, dir, platform, version, binary) })
	}
	t.Run("checksums", func(t *testing.T) { assertChecksums(t, dir, version) })
	t.Run("release descriptor", func(t *testing.T) { assertReleaseDescriptor(t, dir, version) })
	t.Run("stamped version", func(t *testing.T) { assertStampedVersion(t, binaries[linuxAMD64], version) })
}

// The stats plugin copies icons whose licence has to go where they go. The
// semver plugin has no attributions, and assertPackage counts its files.
func TestPackagePluginShipsAttributions(t *testing.T) {
	const attributions = "ATTRIBUTIONS.md"
	dir := t.TempDir()
	if out, err := runPackage(t, dir, linuxAMD64, "stats"); err != nil {
		t.Fatalf("packaging: %v\n%s", err, out)
	}
	_, contents := readArchive(t, filepath.Join(dir, "golem-plugin-stats-linux-amd64.tar.gz"))
	want := readFile(t, filepath.Join(workspaceRoot, "projects", "golem-stats", attributions))
	if got := contents[attributions]; !bytes.Equal(got, want) {
		t.Errorf("the package holds %d bytes of %s, want the project's %d", len(got), attributions, len(want))
	}
}

// downloadFrom is a gh that lists one release of version and downloads its
// assets from dir.
func downloadFrom(dir, version string) func(string, ...string) (string, error) {
	return func(_ string, args ...string) (string, error) {
		switch {
		case args[0] == "api" && strings.Contains(args[1], "matching-refs"):
			return "refs/tags/" + releaseTag(version), nil
		case args[0] == "api":
			return "false", nil
		}
		var into string
		var names []string
		for i := 0; i+1 < len(args); i++ {
			switch args[i] {
			case "--dir":
				into = args[i+1]
			case "--pattern":
				names = append(names, args[i+1])
			}
		}
		for _, name := range names {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				return "", err
			}
			if err := os.WriteFile(filepath.Join(into, name), data, 0o600); err != nil {
				return "", err
			}
		}
		return "", nil
	}
}

// assertUpdates runs `update` against the packaged assets: the names, the
// archive layout and checksums.txt are what it reads.
func assertUpdates(t *testing.T, dir, platform, version string, binary []byte) {
	t.Helper()
	goos, goarch, _ := strings.Cut(platform, "/")
	exe := filepath.Join(t.TempDir(), binaryName)
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	updater := &selfupdate.Updater{
		Repo: "o/r", Binary: binaryName, GOOS: goos, GOARCH: goarch,
		Run:      downloadFrom(dir, version),
		LookPath: func(string) (string, error) { return "gh", nil },
		TempDir:  t.TempDir(),
	}
	if _, err := updater.Update("0.0.1", exe); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if got := readFile(t, exe); !bytes.Equal(got, binary) {
		t.Errorf("update installed %d bytes, want the %d-byte binary of the plugin package", len(got), len(binary))
	}
}

// assertChecksums checks that checksums.txt covers every archive, and only those.
func assertChecksums(t *testing.T, dir, version string) {
	t.Helper()
	want := []string{
		"golem-plugin-semver-linux-amd64.tar.gz",
		"golem-plugin-semver-windows-arm64.tar.gz",
		"golem-semver_" + version + "_linux_amd64.tar.gz",
		"golem-semver_" + version + "_windows_arm64.zip",
	}
	var listed []string
	for line := range strings.Lines(string(readFile(t, filepath.Join(dir, "checksums.txt")))) {
		sum, name, _ := strings.Cut(strings.TrimSpace(line), "  ")
		digest := sha256.Sum256(readFile(t, filepath.Join(dir, name)))
		if sum != hex.EncodeToString(digest[:]) {
			t.Errorf("checksum of %s does not match the file", name)
		}
		listed = append(listed, name)
	}
	slices.Sort(listed)
	slices.Sort(want)
	if !slices.Equal(listed, want) {
		t.Errorf("checksums.txt lists %v, want %v", listed, want)
	}
	reader, err := zip.OpenReader(filepath.Join(dir, "golem-semver_"+version+"_windows_arm64.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	entries := make([]string, 0, len(reader.File))
	for _, file := range reader.File {
		entries = append(entries, file.Name)
	}
	if want := []string{"README.md", binaryName + ".exe"}; !slices.Equal(entries, want) {
		t.Errorf("zip entries = %v, want %v", entries, want)
	}
}

type descriptorPlugin struct {
	Name             string   `yaml:"name"`
	Path             string   `yaml:"path"`
	TagPattern       string   `yaml:"tagPattern"`
	ShortDescription string   `yaml:"shortDescription"`
	Version          string   `yaml:"version"`
	GolemVersion     string   `yaml:"golemVersion"`
	Platforms        []string `yaml:"platforms"`
}

type repoDescriptor struct {
	APIVersion string             `yaml:"apiVersion"`
	Kind       string             `yaml:"kind"`
	Plugins    []descriptorPlugin `yaml:"plugins"`
}

// readDescriptor parses a descriptor, refusing unknown keys as gol does.
func readDescriptor(t *testing.T, file string) repoDescriptor {
	t.Helper()
	decoder := yaml.NewDecoder(bytes.NewReader(readFile(t, file)))
	decoder.KnownFields(true)
	var repo repoDescriptor
	if err := decoder.Decode(&repo); err != nil {
		t.Fatalf("parsing %s: %v", file, err)
	}
	if repo.APIVersion != "golem.udit.ca/v1" || repo.Kind != "PluginRepo" {
		t.Errorf("%s is %s %s, want golem.udit.ca/v1 PluginRepo", file, repo.APIVersion, repo.Kind)
	}
	return repo
}

func assertReleaseDescriptor(t *testing.T, dir, version string) {
	t.Helper()
	repo := readDescriptor(t, filepath.Join(dir, repoDescriptorName))
	manifest := loadManifest(t)
	want := descriptorPlugin{
		Name:             pluginName,
		Path:             "projects/" + binaryName,
		TagPattern:       pluginTagPattern,
		ShortDescription: manifest.ShortDescription,
		Version:          version,
		GolemVersion:     fmt.Sprintf(">=%d.0.0-0 <%d.0.0-0", manifest.GolemMajor, manifest.GolemMajor+1),
		Platforms:        []string{linuxAMD64, windowsARM64},
	}
	if len(repo.Plugins) != 1 || fmt.Sprintf("%+v", repo.Plugins[0]) != fmt.Sprintf("%+v", want) {
		t.Errorf("release descriptor = %+v, want only %+v", repo.Plugins, want)
	}
}

// The linker ignores an -X naming a package that does not exist, so a release
// would ship without its version and nothing else would fail.
func assertStampedVersion(t *testing.T, binary []byte, version string) {
	t.Helper()
	if runtime.GOOS+"/"+runtime.GOARCH != linuxAMD64 {
		t.Skipf("cannot run a %s binary here", linuxAMD64)
	}
	exe := filepath.Join(t.TempDir(), binaryName)
	if err := os.WriteFile(exe, binary, 0o700); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(exe, "version")
	command.Dir = t.TempDir()
	out, err := command.CombinedOutput()
	if err != nil || !strings.Contains(string(out), " "+version+"\n") || strings.Contains(string(out), "unknown") {
		t.Errorf("version = %q (%v), want version %s with its commit and date", out, err, version)
	}
}

func TestPackagePluginRefusals(t *testing.T) {
	version := loadManifest(t).Version
	mustBe := "it must be " + releaseTag(version)
	cases := map[string]struct {
		args []string
		want string
	}{
		"no plugin named":          {nil, "usage: package-plugin.sh <name> [TAG]"},
		"a path for a name":        {[]string{"../semver"}, "usage: package-plugin.sh"},
		"unknown plugin":           {[]string{"nope"}, "no plugin nope"},
		"another version's tag":    {[]string{pluginName, releaseTag("999.0.0")}, mustBe},
		"a bare version tag":       {[]string{pluginName, "v" + version}, mustBe},
		"another plugin's tag":     {[]string{pluginName, "projects/golem-other/v" + version}, mustBe},
		"tag without v":            {[]string{pluginName, "projects/golem-semver/" + version}, mustBe},
		"an empty prerelease":      {[]string{pluginName, releaseTag(version) + "-"}, mustBe},
		"overrides on a release":   {[]string{pluginName, releaseTag(version)}, "cannot be set for the release"},
		"overrides on a candidate": {[]string{pluginName, releaseTag(version) + "-rc.1"}, "cannot be set for the release"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			out, err := runPackage(t, dir, linuxAMD64, tc.args...)
			if err == nil || !strings.Contains(out, tc.want) {
				t.Errorf("err = %v, output = %s", err, out)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
				t.Errorf("refused run left %v (%v)", entries, err)
			}
		})
	}
}

// The committed descriptor lists every plugin directory under the path and tag
// pattern that its Go module and its releases share.
func TestRepoDescriptor(t *testing.T) {
	repo := readDescriptor(t, filepath.Join(workspaceRoot, repoDescriptorName))
	listed := make([]string, 0, len(repo.Plugins))
	for _, plugin := range repo.Plugins {
		listed = append(listed, plugin.Path)
		t.Run(plugin.Name, func(t *testing.T) { assertEntry(t, plugin) })
	}
	dirs, err := filepath.Glob(workspaceRoot + "/projects/golem-*")
	if err != nil {
		t.Fatal(err)
	}
	for i, dir := range dirs {
		dirs[i] = "projects/" + filepath.Base(dir)
	}
	slices.Sort(listed)
	if !slices.Equal(listed, dirs) {
		t.Errorf("%s lists %v, the plugin directories are %v", repoDescriptorName, listed, dirs)
	}
}

// assertEntry checks one entry of the committed descriptor against its plugin.
func assertEntry(t *testing.T, plugin descriptorPlugin) {
	t.Helper()
	if want := "projects/golem-" + plugin.Name; plugin.Path != want {
		t.Errorf("path = %q, want %q", plugin.Path, want)
	}
	if plugin.TagPattern != pluginTagPattern {
		t.Errorf("tagPattern = %q, want %q", plugin.TagPattern, pluginTagPattern)
	}
	if plugin.Version != "" || plugin.GolemVersion != "" || plugin.Platforms != nil {
		t.Errorf("the committed descriptor holds release fields: %+v", plugin)
	}
	dir := filepath.Join(workspaceRoot, filepath.FromSlash(plugin.Path))
	var manifest pluginManifest
	if err := yaml.Unmarshal(readFile(t, filepath.Join(dir, "plugin.yaml")), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Name != plugin.Name || manifest.ShortDescription != plugin.ShortDescription {
		t.Errorf("entry %q %q, plugin.yaml says %q %q",
			plugin.Name, plugin.ShortDescription, manifest.Name, manifest.ShortDescription)
	}
	if _, err := os.Stat(filepath.Join(dir, "version.yaml")); err != nil {
		t.Errorf("no version file: %v", err)
	}
	// The go-import subdirectory, and so the tag prefix, is the module's name.
	for line := range strings.Lines(string(readFile(t, filepath.Join(dir, "go.mod")))) {
		module, ok := strings.CutPrefix(line, "module ")
		if ok && path.Base(strings.TrimSpace(module)) != path.Base(plugin.Path) {
			t.Errorf("module %q does not end in %q", strings.TrimSpace(module), path.Base(plugin.Path))
		}
	}
}
