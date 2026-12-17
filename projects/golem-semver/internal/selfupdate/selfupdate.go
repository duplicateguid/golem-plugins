// Package selfupdate installs a newer golem-semver release over the running binary.
//
// It consumes the layout .github/scripts/package-plugin.sh releases: one archive
// per platform (`<binary>_<version>_<os>_<arch>.tar.gz`, `.zip` on windows) plus
// a `checksums.txt`. It downloads only the archive for the running platform,
// verifies it against checksums.txt, extracts the binary, and swaps it in
// atomically. It never runs in the background and never relies on a bare
// `<binary>` asset, which carries neither platform nor version in its name and
// so cannot be matched to the running system.
//
// The repository releases several plugins, each under its own tags, so GitHub's
// "latest release" may be another plugin's. The newest release is found by
// listing this plugin's tags instead.
//
// GitHub access goes through the `gh` CLI, so private-repository auth is whatever
// `gh` is already configured with.
package selfupdate

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"udit.ca/golem-semver/internal/semver"
)

// checksumsName is the checksum file attached to every release.
const checksumsName = "checksums.txt"

// goosWindows is the GOOS whose archives are zips and whose binary has .exe.
const goosWindows = "windows"

// tagPrefix is the prefix every installable release tag of this plugin carries.
// Any other tag belongs to another plugin, or is not produced by the release
// pipeline and so is not trusted to carry installable archives.
const tagPrefix = "projects/golem-semver/v"

// refPrefix is how the refs API writes a tag.
const refPrefix = "refs/tags/"

// maxCandidates bounds how many of the newest tags are asked for a release.
const maxCandidates = 5

// notFoundMarker is what gh's error says when the API answers 404.
const notFoundMarker = "HTTP 404"

// errNoRelease reports that none of the newest tags carries a published release.
var errNoRelease = errors.New("no published release")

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

// Update replaces exe with the newest release when it is newer than current.
func (u *Updater) Update(current, exe string) (Result, error) {
	cur, err := semver.Parse(current)
	if err != nil {
		return Result{}, fmt.Errorf("cannot update a development build (version %q); install a release", current)
	}
	if _, err := u.LookPath("gh"); err != nil {
		return Result{}, errors.New("the GitHub CLI (gh) is required: https://cli.github.com")
	}
	newest, err := u.newestRelease(cur)
	if err != nil {
		return Result{}, err
	}
	result := Result{From: cur.String(), To: strings.TrimPrefix(newest.tag, tagPrefix), Tag: newest.tag}
	if semver.Compare(newest.version, cur) <= 0 {
		return result, nil
	}
	if err := u.install(newest.tag, exe); err != nil {
		return result, err
	}
	result.Updated = true
	return result, nil
}

// taggedVersion is a tag of this plugin and the version it names.
type taggedVersion struct {
	tag     string
	version semver.Version
}

// newestRelease returns the newest tag that carries a published release, or the
// first tag that is not newer than current: there is then nothing to install, so
// no release is asked for.
func (u *Updater) newestRelease(current semver.Version) (taggedVersion, error) {
	tags, err := u.releaseTags()
	if err != nil {
		return taggedVersion{}, err
	}
	for _, candidate := range tags[:min(len(tags), maxCandidates)] {
		if semver.Compare(candidate.version, current) <= 0 {
			return candidate, nil
		}
		published, err := u.published(candidate.tag)
		if err != nil {
			return taggedVersion{}, err
		}
		if published {
			return candidate, nil
		}
	}
	return taggedVersion{}, fmt.Errorf("%w among the newest tags of %s, up to %s", errNoRelease, u.Binary, tags[0].tag)
}

// releaseTags lists this plugin's full-release tags, newest version first.
func (u *Updater) releaseTags() ([]taggedVersion, error) {
	refs, err := u.Run("gh", "api", "repos/"+u.Repo+"/git/matching-refs/tags/"+tagPrefix,
		"--paginate", "--jq", ".[].ref")
	if err != nil {
		return nil, fmt.Errorf("listing release tags: %w", err)
	}
	var tags []taggedVersion
	for _, ref := range strings.Fields(refs) {
		tag := strings.TrimPrefix(ref, refPrefix)
		number, ok := strings.CutPrefix(tag, tagPrefix)
		if !ok {
			continue
		}
		version, err := semver.Parse(number)
		if err != nil || version.Pre != "" {
			continue
		}
		tags = append(tags, taggedVersion{tag: tag, version: version})
	}
	if len(tags) == 0 {
		return nil, fmt.Errorf("%s has no %sX.Y.Z tag", u.Repo, tagPrefix)
	}
	slices.SortStableFunc(tags, func(a, b taggedVersion) int { return semver.Compare(b.version, a.version) })
	return tags, nil
}

// published reports whether tag has a release that is neither a draft nor a
// prerelease.
func (u *Updater) published(tag string) (bool, error) {
	hidden, err := u.Run("gh", "api", "repos/"+u.Repo+"/releases/tags/"+url.PathEscape(tag),
		"--jq", ".draft or .prerelease")
	switch {
	case err == nil:
		return hidden == "false", nil
	case strings.Contains(err.Error(), notFoundMarker):
		return false, nil
	default:
		return false, fmt.Errorf("querying release %s: %w", tag, err)
	}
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
// as .github/scripts/package-plugin.sh names it.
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
