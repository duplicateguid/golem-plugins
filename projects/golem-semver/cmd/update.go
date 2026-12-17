package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
	"udit.ca/golem-semver/internal/selfupdate"
)

// releaseRepo is the GitHub repository golem-semver releases are published to,
// beside the releases of its other plugins.
const releaseRepo = "duplicateguid/golem-plugins"

// envAquaRootDir is the environment variable aqua uses to override its install
// root; aquaRootDirName is the directory name aqua uses by default
// (~/.local/share/aquaproj-aqua, %LOCALAPPDATA%\aquaproj-aqua).
const (
	envAquaRootDir  = "AQUA_ROOT_DIR"
	aquaRootDirName = "aquaproj-aqua"
)

// envGolemPluginDir is set by Golem for the plugin it is running;
// golemManifestName is the file that marks an installed plugin's directory.
const (
	envGolemPluginDir = "GOLEM_PLUGIN_DIR"
	golemManifestName = "plugin.yaml"
)

// Injectable seams so the update flow is unit-testable for any platform and
// install location without gh, the network or replacing the test binary.
var (
	resolveExecFn = resolveExecutable
	platformFn    = func() (goos, goarch string) { return runtime.GOOS, runtime.GOARCH }
	selfUpdateFn  = func(goos, goarch, current, exe string) (selfupdate.Result, error) {
		return selfupdate.New(releaseRepo, progName, goos, goarch).Update(current, exe)
	}
)

// golemUpdateCommand is how a Golem-installed plugin is updated.
const golemUpdateCommand = "gol plugin update " + pluginName

const updateLong = `Download the newest ` + progName + ` release archive for this platform, verify it
against the release's checksums.txt, and replace the running binary.

The binary never updates itself automatically; ` + "`" + progName + " " + cmdUpdate + "`" + ` is the only way it
replaces itself. It refuses to touch a binary managed by Golem (run
` + "`" + golemUpdateCommand + "`" + ` instead) or by aqua (bump the aqua pin and run
` + "`aqua install`" + `).

Requires the GitHub CLI (gh) to be installed and authenticated.`

// newUpdateCmd installs the latest golem-semver release over the running binary.
// It only runs when invoked: the binary never updates itself in the background.
func newUpdateCmd() *cobra.Command {
	command := &cobra.Command{
		Use:           cmdUpdate,
		Short:         "Install the latest " + progName + " release",
		Long:          updateLong,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(command *cobra.Command, _ []string) error {
			return runUpdate(command)
		},
	}
	return command
}

// runUpdate refuses Golem- and aqua-managed installs, otherwise installs the latest
// release and reports the outcome. Any failure carries manual instructions.
func runUpdate(command *cobra.Command) error {
	exe, err := resolveExecFn()
	if err != nil {
		return runtimeErr(fmt.Errorf("resolving the %s executable: %w; %s", progName, err, manualInstructions(progName)))
	}
	if isGolemManaged(exe, os.Getenv(envGolemPluginDir)) {
		return runtimeErr(fmt.Errorf("%s is managed by Golem; run `%s`", exe, golemUpdateCommand))
	}
	if isAquaManaged(exe, os.Getenv(envAquaRootDir)) {
		return runtimeErr(fmt.Errorf("%s is managed by aqua; bump the %s pin in aqua.yaml and run `aqua install`",
			exe, progName))
	}
	goos, goarch := platformFn()
	result, err := selfUpdateFn(goos, goarch, Version, exe)
	if err != nil {
		return runtimeErr(fmt.Errorf("%w; %s", err, manualInstructions(exe)))
	}
	out := command.OutOrStdout()
	if !result.Updated {
		_, _ = fmt.Fprintf(out, "Already up to date (%s).\n", result.From)
		return nil
	}
	_, _ = fmt.Fprintf(out, "Updated %s %s -> %s.\nRelease notes: https://github.com/%s/releases/tag/%s\n",
		progName, result.From, result.To, releaseRepo, url.PathEscape(result.Tag))
	return nil
}

// manualInstructions returns a copy-pasteable way to update exe by hand.
func manualInstructions(exe string) string {
	goos, goarch := platformFn()
	asset := selfupdate.AssetName(progName, "*", goos, goarch)
	// The repository's latest release may be another plugin's, so the tag has
	// to be named.
	return fmt.Sprintf("update manually with `gh release download <tag> --repo %s --pattern \"%s\"`, "+
		"where <tag> is this program's newest tag on https://github.com/%s/releases, "+
		"and replace %s with the binary inside", releaseRepo, asset, releaseRepo, exe)
}

// resolveExecutable returns the running binary's real path, following symlinks.
func resolveExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// isGolemManaged reports whether Golem owns exe: Golem is running it (pluginDir
// is set), or it sits under an installed copy of this plugin. Replacing such a
// binary would leave Golem's recorded version wrong.
func isGolemManaged(exe, pluginDir string) bool {
	if pluginDir != "" {
		return true
	}
	for dir := filepath.Dir(exe); ; dir = filepath.Dir(dir) {
		if isPluginDir(dir) {
			return true
		}
		if dir == filepath.Dir(dir) {
			return false
		}
	}
}

// isPluginDir reports whether dir holds this plugin's manifest. A manifest that
// exists but cannot be read or parsed counts, so that update fails closed.
func isPluginDir(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, golemManifestName))
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	var manifest struct {
		Name string `yaml:"name"`
	}
	if err != nil || yaml.Unmarshal(data, &manifest) != nil {
		return true
	}
	return manifest.Name == pluginName
}

// isAquaManaged reports whether exe lives under an aqua install root: the
// explicit aquaRoot when set, or any directory named aquaproj-aqua.
func isAquaManaged(exe, aquaRoot string) bool {
	if aquaRoot != "" && isWithin(exe, aquaRoot) {
		return true
	}
	for _, segment := range strings.Split(filepath.ToSlash(filepath.Clean(exe)), "/") {
		if segment == aquaRootDirName {
			return true
		}
	}
	return false
}

// isWithin reports whether path is root or a descendant of it.
func isWithin(path, root string) bool {
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
