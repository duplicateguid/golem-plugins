// Package repoversion computes a repository's deterministic version from its
// version.yaml.
//
// The version.yaml "name" field decides release vs. prerelease:
//   - name absent  → clean release: VersionTag = M.m.p (+ +build if set), IsRelease = true.
//   - name present → prerelease: VersionTag = M.m.p-<name>.<gitHeight>.h<shortSHA>
//     (+ +build if set), IsRelease = false.
//
// When the version.yaml "build" field is set, its value is appended as SemVer
// 2.0.0 build metadata ("+build") at the very end of VersionTag for both paths.
// Build metadata does not affect IsRelease or BaseVersion.
//
// An optional tag prefix namespaces the tag for multi-component repositories:
// with a prefix "mytool/v" the VersionTag becomes "mytool/v0.3.1" (and composes
// with prerelease/build suffixes). The prefix comes from the version.yaml
// "tagPrefix" field or an explicit --tag-prefix override (Options.TagPrefix,
// which wins); the default is empty, so the bare M.m.p tag is unchanged. The
// [ComposeTag] helper is the single seam used to construct a prefixed tag and is
// shared with resolve release; it validates the composed tag ([ValidateTag]) as
// it builds it, so an illegal git ref fails closed instead of being emitted.
//
// gitHeight is the first-parent commit count from HEAD and shortSHA is HEAD's
// abbreviated hash, so a prerelease tag is monotonic and traceable. Tag creation
// is opt-in (Options.CreateTag) so computing a version never mutates the
// repository by default.
package repoversion

import (
	"errors"
	"fmt"
	"strings"

	"udit.ca/golem-semver/internal/version"
)

// Result holds the computed version details.
type Result struct {
	// VersionTag is the full computed version (e.g. 1.2.3 or
	// 1.2.3-alpha.5.h3b51683d).
	VersionTag string
	// BaseVersion is the numeric base version (major.minor.patch).
	BaseVersion string
	// IsRelease reports whether this is a clean release (name absent).
	IsRelease bool
	// Major, Minor and Patch are the parsed numeric components of the base
	// version.
	Major int
	Minor int
	Patch int
	// Name is the effective prerelease label (the version.yaml "name", or the
	// PrereleaseName override when set). It is empty for a clean release.
	Name string
	// Build is the SemVer build metadata from version.yaml (empty when absent).
	Build string
	// TagPrefix is the effective git-tag namespace applied to VersionTag (from
	// the --tag-prefix override or the version.yaml "tagPrefix" field). It is
	// empty for the default bare M.m.p tag.
	TagPrefix string
}

// Git abstracts the git queries repo-version needs, so the computation is unit
// testable without a live repository.
type Git interface {
	// Height returns the first-parent commit count from HEAD.
	Height() (int, error)
	// ShortSHA returns HEAD's abbreviated commit hash.
	ShortSHA() (string, error)
	// TagExists reports whether the given tag already exists.
	TagExists(tag string) (bool, error)
	// CreateTag creates a lightweight tag at HEAD.
	CreateTag(tag string) error
}

// Options tunes the computation.
type Options struct {
	// PrereleaseName, when non-empty, overrides the version.yaml "name" field.
	PrereleaseName string
	// CreateTag, when true, creates a git tag named VersionTag if absent.
	CreateTag bool
	// TagPrefix is the explicit git-tag namespace override (from --tag-prefix).
	// It is consulted only when TagPrefixSet is true, so an explicit empty prefix
	// can force the bare M.m.p default even when version.yaml sets tagPrefix.
	TagPrefix string
	// TagPrefixSet reports whether TagPrefix was explicitly supplied. When true
	// TagPrefix wins over the version.yaml "tagPrefix" field; when false the
	// version.yaml field (or the bare default) is used.
	TagPrefixSet bool
}

// ComposeTag builds the git tag for a computed version tag under a tag prefix
// and validates the result in one step, returning an error instead of a tag git
// could never create. It is the single safe seam for naming a component tag:
// repo-version and resolve release must both go through it, so an illegal ref
// fails closed at construction time rather than being emitted to stdout/--json or
// propagated into the resolve release JSON contract. There is deliberately no
// exported unvalidated concatenation helper — composition and validation cannot
// be separated by a caller who forgets to validate.
//
// The prefix is prepended verbatim so it composes with prerelease and build
// suffixes (e.g. ComposeTag("mytool/v", "0.3.1-alpha.2.h58992ac") yields
// "mytool/v0.3.1-alpha.2.h58992ac"). An empty prefix returns versionTag unchanged
// (still validated), preserving the default bare M.m.p contract. On failure the
// error names the offending prefix and the composed tag.
func ComposeTag(tagPrefix, versionTag string) (string, error) {
	tag := tagPrefix + versionTag
	if err := ValidateTag(tag); err != nil {
		if tagPrefix != "" {
			return "", fmt.Errorf("tag prefix %q produces an %w", tagPrefix, err)
		}
		return "", err
	}
	return tag, nil
}

// forbiddenTagChars are the ASCII characters git check-ref-format rejects
// anywhere in a reference name (control characters are checked separately).
const forbiddenTagChars = " ~^:?*[\\"

// ValidateTag reports whether tag is a legal git tag name, enforcing the same
// rules as `git check-ref-format --allow-onelevel refs/tags/<tag>` in pure Go
// (it never shells out to git, so Calculate stays unit-testable without a live
// repository). It fails closed: any tag git would reject is returned as an error
// naming the offending tag, so an invalid prefix is never emitted as a
// version_tag — in plain output, --json, or the resolve release contract — that
// can never be turned into a real tag.
//
// The enforced rules: a tag may not be empty or the single character "@"; may
// not contain a control character, a space, or any of ~ ^ : ? * [ \; may not
// contain the sequences "..", "//", or "@{"; may not begin or end with "/",
// begin with "-", or end with "."; and no "/"-separated path component may begin
// with "." or end with ".lock".
func ValidateTag(tag string) error {
	if tag == "" {
		return errors.New("invalid git tag: must not be empty")
	}
	if err := checkTagChars(tag); err != nil {
		return err
	}
	if err := checkTagSequences(tag); err != nil {
		return err
	}
	return checkTagComponents(tag)
}

// checkTagChars rejects control characters and the individually forbidden ASCII
// characters anywhere in the tag.
func checkTagChars(tag string) error {
	for _, r := range tag {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("invalid git tag %q: contains a control character", tag)
		}
		if strings.ContainsRune(forbiddenTagChars, r) {
			return fmt.Errorf("invalid git tag %q: contains forbidden character %q", tag, r)
		}
	}
	return nil
}

// checkTagSequences rejects forbidden substrings and boundary characters.
func checkTagSequences(tag string) error {
	switch {
	case tag == "@":
		return fmt.Errorf("invalid git tag %q: must not be the single character %q", tag, "@")
	case strings.Contains(tag, ".."):
		return fmt.Errorf(`invalid git tag %q: must not contain ".."`, tag)
	case strings.Contains(tag, "//"):
		return fmt.Errorf(`invalid git tag %q: must not contain "//"`, tag)
	case strings.Contains(tag, "@{"):
		return fmt.Errorf(`invalid git tag %q: must not contain "@{"`, tag)
	case strings.HasPrefix(tag, "/"), strings.HasSuffix(tag, "/"):
		return fmt.Errorf(`invalid git tag %q: must not begin or end with "/"`, tag)
	case strings.HasPrefix(tag, "-"):
		return fmt.Errorf(`invalid git tag %q: must not begin with "-"`, tag)
	case strings.HasSuffix(tag, "."):
		return fmt.Errorf(`invalid git tag %q: must not end with "."`, tag)
	}
	return nil
}

// checkTagComponents rejects "/"-separated components that begin with "." or end
// with ".lock".
func checkTagComponents(tag string) error {
	for _, comp := range strings.Split(tag, "/") {
		if strings.HasPrefix(comp, ".") {
			return fmt.Errorf(`invalid git tag %q: path component %q must not begin with "."`, tag, comp)
		}
		if strings.HasSuffix(comp, ".lock") {
			return fmt.Errorf(`invalid git tag %q: path component %q must not end with ".lock"`, tag, comp)
		}
	}
	return nil
}

// effectiveTagPrefix resolves the tag prefix precedence: an explicit
// --tag-prefix flag (opts.TagPrefixSet) beats the version.yaml "tagPrefix"
// field, which beats the bare default.
func effectiveTagPrefix(fileTagPrefix string, opts Options) string {
	if opts.TagPrefixSet {
		return opts.TagPrefix
	}
	return fileTagPrefix
}

// Calculate computes the version from version.yaml content and git state.
//
// On prerelease builds a failure to read git height or short SHA is tolerated
// (height defaults to 0, SHA to "unknown") so the command still produces a
// deterministic tag in degraded environments. Tag creation, being opt-in,
// surfaces its errors to the caller.
func Calculate(versionYAML string, git Git, opts Options) (Result, error) {
	v, err := version.ParseYAML(versionYAML)
	if err != nil {
		return Result{}, err
	}
	base := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)

	effectiveName := opts.PrereleaseName
	if effectiveName == "" {
		effectiveName = v.Name
	}

	result := Result{
		BaseVersion: base,
		Major:       v.Major,
		Minor:       v.Minor,
		Patch:       v.Patch,
		Name:        effectiveName,
		Build:       v.Build,
		TagPrefix:   effectiveTagPrefix(v.TagPrefix, opts),
	}
	if effectiveName == "" {
		result.VersionTag = base
		result.IsRelease = true
	} else {
		result.VersionTag = prereleaseTag(base, effectiveName, git)
		result.IsRelease = false
	}
	if v.Build != "" {
		result.VersionTag += "+" + v.Build
	}
	// Compose the tag prefix last so it validates against the full prerelease and
	// build suffix (e.g. "mytool/v0.3.1-alpha.2.h58992ac+ci.1"), and fail closed on
	// an illegal ref before it is emitted (plain/--json) or created (--tag).
	tag, err := ComposeTag(result.TagPrefix, result.VersionTag)
	if err != nil {
		return Result{}, err
	}
	result.VersionTag = tag

	if opts.CreateTag {
		if err := ensureTag(git, result.VersionTag); err != nil {
			return Result{}, err
		}
	}
	return result, nil
}

// prereleaseTag builds a deterministic prerelease tag, tolerating git failures
// by defaulting height to 0 and short SHA to "unknown".
func prereleaseTag(base, name string, git Git) string {
	height, err := git.Height()
	if err != nil {
		height = 0
	}
	sha, err := git.ShortSHA()
	if err != nil {
		sha = "unknown"
	}
	return fmt.Sprintf("%s-%s.%d.h%s", base, name, height, sha)
}

// ensureTag creates the git tag when it does not already exist.
func ensureTag(git Git, tag string) error {
	exists, err := git.TagExists(tag)
	if err != nil {
		return fmt.Errorf("checking git tag %s: %w", tag, err)
	}
	if exists {
		return nil
	}
	if err := git.CreateTag(tag); err != nil {
		return fmt.Errorf("creating git tag %s: %w", tag, err)
	}
	return nil
}
