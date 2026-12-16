// Package selfupdate installs a newer golem-semver release over the running binary.
//
// It consumes the GoReleaser release layout: one archive per platform
// (`<binary>_<version>_<os>_<arch>.tar.gz`, `.zip` on windows) plus a
// `checksums.txt`. It downloads only the archive for the running platform,
// verifies it against checksums.txt, extracts the binary, and swaps it in
// atomically. It never runs in the background and never relies on a bare
// `<binary>` asset, which carries neither platform nor version in its name and
// so cannot be matched to the running system.
//
// GitHub access goes through the `gh` CLI, so private-repository auth is whatever
// `gh` is already configured with.
package selfupdate

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"udit.ca/golem-semver/internal/semver"
)

// checksumsName is the GoReleaser checksum file attached to every release.
const checksumsName = "checksums.txt"

// goosWindows is the GOOS whose archives are zips and whose binary has .exe.
const goosWindows = "windows"

// tagPrefix is the prefix every installable release tag carries. A bare `X.Y.Z`
// tag is not produced by the release pipeline, so it is not trusted to carry
// installable archives.
const tagPrefix = "v"

// Updater installs releases of Binary from Repo for GOOS/GOARCH. Run and
// LookPath are seams so tests drive it without gh or the network.
type Updater struct {
	Repo     string
	Binary   string
	GOOS     string
	GOARCH   string
	Run      func(name string, args ...string) (string, error)
	LookPath func(file string) (string, error)
	// TempDir is where the download directory is created; empty means the
	// system default (os.TempDir).
	TempDir string
}

// Result describes the outcome of Update.
type Result struct {
	// From and To are the current and latest versions, without a leading v.
	From string
	To   string
	// Tag is the release tag that was (or would have been) installed.
	Tag string
	// Updated reports whether the binary was replaced.
	Updated bool
}

// New returns an Updater for repo/binary on the given platform using the real
// gh CLI.
func New(repo, binary, goos, goarch string) *Updater {
	return &Updater{
		Repo:     repo,
		Binary:   binary,
		GOOS:     goos,
		GOARCH:   goarch,
		Run:      runCommand,
		LookPath: exec.LookPath,
	}
}

// runCommand runs name with args and returns its trimmed stdout. Stderr is
// folded into the error so gh's diagnostics reach the user.
func runCommand(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, msg)
		}
		return "", fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

// Update replaces exe with the latest release when it is newer than current.
func (u *Updater) Update(current, exe string) (Result, error) {
	cur, err := semver.Parse(current)
	if err != nil {
		return Result{}, fmt.Errorf("cannot update a development build (version %q); install a release", current)
	}
	if _, err := u.LookPath("gh"); err != nil {
		return Result{}, errors.New("the GitHub CLI (gh) is required: https://cli.github.com")
	}
	tag, latest, err := u.latestRelease()
	if err != nil {
		return Result{}, err
	}
	result := Result{From: cur.String(), To: strings.TrimPrefix(tag, tagPrefix), Tag: tag}
	if semver.Compare(latest, cur) <= 0 {
		return result, nil
	}
	if err := u.install(tag, exe); err != nil {
		return result, err
	}
	result.Updated = true
	return result, nil
}

// latestRelease returns GitHub's latest release tag and its parsed version,
// failing closed on anything that is not a `vX.Y.Z` release.
func (u *Updater) latestRelease() (string, semver.Version, error) {
	tag, err := u.Run("gh", "api", "repos/"+u.Repo+"/releases/latest", "--jq", ".tag_name")
	if err != nil {
		return "", semver.Version{}, fmt.Errorf("querying the latest release: %w", err)
	}
	if !strings.HasPrefix(tag, tagPrefix) {
		return "", semver.Version{}, fmt.Errorf("latest release %q is not a %sX.Y.Z release", tag, tagPrefix)
	}
	v, err := semver.Parse(tag)
	if err != nil {
		return "", semver.Version{}, fmt.Errorf("latest release %q: %w", tag, err)
	}
	return tag, v, nil
}

// install downloads, verifies and extracts the release archive for tag, then
// swaps the extracted binary in for exe.
func (u *Updater) install(tag, exe string) error {
	dir, err := os.MkdirTemp(u.TempDir, u.Binary+"-update-*")
	if err != nil {
		return fmt.Errorf("creating a download directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	asset := AssetName(u.Binary, strings.TrimPrefix(tag, tagPrefix), u.GOOS, u.GOARCH)
	if _, err := u.Run("gh", "release", "download", tag, "--repo", u.Repo,
		"--pattern", asset, "--pattern", checksumsName, "--dir", dir); err != nil {
		return fmt.Errorf("downloading %s from %s: %w", asset, tag, err)
	}
	if err := verifyChecksum(dir, asset); err != nil {
		return err
	}
	bin, err := extractBinary(filepath.Join(dir, asset), dir, BinaryName(u.Binary, u.GOOS))
	if err != nil {
		return err
	}
	return replaceExecutable(exe, bin, u.GOOS)
}

// AssetName is the release archive for binary at version on goos/goarch,
// matching the `name_template` in .goreleaser.yaml.
func AssetName(binary, version, goos, goarch string) string {
	ext := "tar.gz"
	if goos == goosWindows {
		ext = "zip"
	}
	return fmt.Sprintf("%s_%s_%s_%s.%s", binary, version, goos, goarch, ext)
}

// BinaryName is the executable's file name inside the archive on goos.
func BinaryName(binary, goos string) string {
	if goos == goosWindows {
		return binary + ".exe"
	}
	return binary
}
