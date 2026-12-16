// Package input assembles the pieces of a [resolver.Request] from CLI-supplied
// sources: the changed-path set (either injected via a file/stdin seam or
// computed from git) and the generic evidence map for gated edges. Keeping this
// logic separate from the command layer lets it be unit-tested in isolation
// with explicit inputs, and lets the command layer classify failures into
// stable exit codes.
package input

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
	"udit.ca/golem-semver/internal/semver"
)

// ErrMissingRange is returned by [ChangedPaths] when neither an explicit
// changed-paths file nor a complete base/head revision pair was supplied. It is
// a usage error (the caller gave insufficient input) rather than a runtime
// failure.
var ErrMissingRange = errors.New("either --changed-paths-file or both --base and --head are required")

// safeRevision matches the characters permitted in a git revision reference:
// alphanumerics plus the punctuation used by SHAs, branch/tag names and
// revision selectors (e.g. HEAD~2, origin/main, v1.2.3^{commit}). It is applied
// as a full-string match so no other bytes — whitespace, shell metacharacters or
// option-leading dashes — can reach the git subprocess.
var safeRevision = regexp.MustCompile(`^[A-Za-z0-9_./~^{}@-]+$`)

// validateRevision rejects any revision that could be mis-parsed by git as an
// option or that contains characters outside the safe set. Crucially it refuses
// a leading dash, which would otherwise let a value such as "--output=/etc/x"
// act as a git flag rather than a revision (argument injection). This sanitises
// the operator-supplied input before it is passed to the git subprocess.
func validateRevision(label, rev string) error {
	if rev == "" {
		return fmt.Errorf("%s revision is empty", label)
	}
	if strings.HasPrefix(rev, "-") {
		return fmt.Errorf("%s revision %q may not begin with '-'", label, rev)
	}
	if !safeRevision.MatchString(rev) {
		return fmt.Errorf("%s revision %q contains unsupported characters", label, rev)
	}
	return nil
}

// Advance is the outcome of evaluating one component's version source across the
// diff range. Advanced reports whether the version monotonically advanced (the
// evidence a component actually bumped). Previous and Current are the canonical
// SemVer strings (major.minor.patch[-pre][+build]) at the base (merge base) and
// head revisions; Previous is empty for a component newly added in the diff, and
// Current is empty for a component deleted in the diff. The strings are emitted
// only for auditing/versions output — the advance decision itself is unchanged.
type Advance struct {
	Advanced bool
	Previous string
	Current  string
}

// Options carries the changed-path inputs used to resolve the diff.
type Options struct {
	// Base and Head are the git revisions to diff when ChangedPathsFile is
	// empty.
	Base string
	Head string
	// ChangedPathsFile, when set, supplies newline-separated changed paths and
	// bypasses git; "-" reads the supplied stdin reader.
	ChangedPathsFile string
}

// ChangedPaths resolves the changed path list, preferring the explicit
// changed-paths seam over a git diff. It returns [ErrMissingRange] when no
// usable input was supplied.
func ChangedPaths(opts Options, stdin io.Reader) ([]string, error) {
	if opts.ChangedPathsFile != "" {
		return readChangedPaths(opts.ChangedPathsFile, stdin)
	}
	if opts.Base == "" || opts.Head == "" {
		return nil, ErrMissingRange
	}
	return gitChangedPathsIn("", opts.Base, opts.Head)
}

// readChangedPaths reads newline-separated paths from a file, or from stdin when
// the path is "-".
func readChangedPaths(path string, stdin io.Reader) ([]string, error) {
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(path) //nolint:gosec // path is operator-supplied.
	}
	if err != nil {
		return nil, fmt.Errorf("read changed paths: %w", err)
	}
	return splitLines(string(data)), nil
}

// gitChangedPathsIn returns the paths changed between base and head via git,
// running in dir (an empty dir means the current working directory).
//
// Two git behaviours are deliberately overridden so no component is silently
// dropped from selection:
//
//   - Three-dot range semantics (base...head) diff head against the *merge
//     base* of base and head. Commits that advanced base independently after
//     the branch point are therefore excluded, so an advancing target branch
//     cannot inject unrelated base-only changes. When base is an ancestor of
//     head (a fast-forward push range) the merge base is base itself, so the
//     result is identical to a direct ancestor diff.
//   - --no-renames disables rename detection, so a rename is reported as BOTH
//     the deleted source path and the added destination path. This ensures a
//     rename out of one component into another (or into an unmapped path)
//     affects selection on both sides rather than only the destination.
func gitChangedPathsIn(dir, base, head string) ([]string, error) {
	if err := validateRevision("base", base); err != nil {
		return nil, err
	}
	if err := validateRevision("head", head); err != nil {
		return nil, err
	}
	rangeSpec := base + "..." + head
	// Arguments are passed as an explicit argv (never a shell), the command name
	// is constant, and both revisions are validated above, so no operator input
	// can be interpreted as a git option or shell token. The "--" terminator
	// ensures the range is treated as a revision, not a pathspec/option.
	cmd := exec.Command("git", "diff", "--no-renames", "--name-only", rangeSpec, "--") //nolint:gosec // constant command; revisions validated by validateRevision.
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git diff %s: %w", rangeSpec, err)
	}
	return splitLines(string(out)), nil
}

// ParseEvidence parses repeatable "key=bool" pairs into a map. Duplicate keys
// take the last value. An empty input yields a nil map (which fails closed for
// gated edges). The evidence key names are opaque to the engine; only the
// consuming repository ascribes meaning to them.
func ParseEvidence(pairs []string) (map[string]bool, error) {
	return parseBoolPairs(pairs, "evidence")
}

// versionEvidenceUsageError marks a structural (usage) error in a
// --version-evidence entry — a malformed shape such as a missing '=' or ','.
// It is distinct from a semantic validation failure (a decrease or invalid
// SemVer), so the CLI can map the two to different exit codes.
type versionEvidenceUsageError struct{ err error }

func (e versionEvidenceUsageError) Error() string { return e.err.Error() }
func (e versionEvidenceUsageError) Unwrap() error { return e.err }

// IsVersionEvidenceUsage reports whether err is a structural --version-evidence
// usage error (as opposed to a semantic validation failure such as a version
// decrease or unparseable operand).
func IsVersionEvidenceUsage(err error) bool {
	var u versionEvidenceUsageError
	return errors.As(err, &u)
}

// ParseVersionEvidence parses repeatable "componentID=oldVersion,newVersion"
// pairs supplied in injected changed-path mode, where no git range is available
// to read the version source at two revisions. For each component it decides,
// by parsing both operands as SemVer and comparing them, whether the version
// monotonically advanced — applying the same rules as the git-diff path:
//
//   - newVersion > oldVersion: advance;
//   - newVersion == oldVersion: not an advance;
//   - newVersion < oldVersion: an error (a version must never decrease);
//   - empty oldVersion (a newly added component with no base version): advance,
//     provided newVersion parses;
//   - unparseable operands: an error.
//
// A component that is not listed is treated as not advanced, so a release is
// never asserted without explicit, value-based evidence (fail-closed).
//
// Structural errors (missing '=' or ',', empty id, empty new version) are
// [versionEvidenceUsageError] and should map to the usage exit code; semantic
// errors (decrease, invalid SemVer) are validation failures that block the
// release and should map to the runtime exit code. Use [IsVersionEvidenceUsage]
// to distinguish them.
//
// Each entry's [Advance] also carries the canonical previous/current version
// strings (parsed from the operands) so downstream can emit per-component
// versions consistently with the git-diff path.
func ParseVersionEvidence(pairs []string) (map[string]Advance, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	out := map[string]Advance{}
	for _, raw := range pairs {
		part := strings.TrimSpace(raw)
		if part == "" {
			continue
		}
		id, adv, err := parseVersionEvidencePair(part)
		if err != nil {
			return nil, err
		}
		out[id] = adv
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// parseVersionEvidencePair parses one "componentID=old,new" entry into the
// component id and its [Advance]. Shape problems are usage errors; version
// semantics are validation errors.
func parseVersionEvidencePair(part string) (string, Advance, error) {
	id, spec, found := strings.Cut(part, "=")
	if !found {
		return "", Advance{}, versionEvidenceUsageError{fmt.Errorf("invalid version-evidence entry %q (want componentID=old,new)", part)}
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return "", Advance{}, versionEvidenceUsageError{fmt.Errorf("invalid version-evidence entry %q (empty component id)", part)}
	}
	oldRaw, newRaw, found := strings.Cut(spec, ",")
	if !found {
		return "", Advance{}, versionEvidenceUsageError{fmt.Errorf("invalid version-evidence entry %q (want componentID=old,new)", part)}
	}
	oldVer, newVer := strings.TrimSpace(oldRaw), strings.TrimSpace(newRaw)
	if newVer == "" {
		return "", Advance{}, versionEvidenceUsageError{fmt.Errorf("invalid version-evidence entry %q (empty new version)", part)}
	}
	adv, err := decideStringAdvance(oldVer, newVer)
	if err != nil {
		return "", Advance{}, fmt.Errorf("component %q: %w", id, err)
	}
	return id, adv, nil
}

// decideStringAdvance reports whether newVer strictly advances oldVer, returning
// the canonical previous/current strings alongside the decision. An empty oldVer
// denotes a newly added component (an advance if newVer parses, with an empty
// Previous). A decrease or an unparseable operand is a validation error.
func decideStringAdvance(oldVer, newVer string) (Advance, error) {
	newParsed, err := semver.Parse(newVer)
	if err != nil {
		return Advance{}, fmt.Errorf("new version %q: %w", newVer, err)
	}
	current := newParsed.String()
	if oldVer == "" {
		return Advance{Advanced: true, Current: current}, nil // newly added component
	}
	oldParsed, err := semver.Parse(oldVer)
	if err != nil {
		return Advance{}, fmt.Errorf("old version %q: %w", oldVer, err)
	}
	previous := oldParsed.String()
	switch semver.Compare(newParsed, oldParsed) {
	case 1:
		return Advance{Advanced: true, Previous: previous, Current: current}, nil
	case 0:
		return Advance{Previous: previous, Current: current}, nil
	default:
		return Advance{}, fmt.Errorf("version decreased from %s to %s", oldParsed, newParsed)
	}
}

// parseBoolPairs parses repeatable "key=bool" pairs into a map, labelling errors
// with the flag name so the message identifies the offending flag. An empty
// input yields a nil map.
func parseBoolPairs(pairs []string, label string) (map[string]bool, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	out := map[string]bool{}
	for _, raw := range pairs {
		part := strings.TrimSpace(raw)
		if part == "" {
			continue
		}
		if err := parseBoolPair(part, label, out); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// parseBoolPair parses a single "key=bool" pair into out.
func parseBoolPair(part, label string, out map[string]bool) error {
	key, val, found := strings.Cut(part, "=")
	if !found {
		return fmt.Errorf("invalid %s entry %q (want key=bool)", label, part)
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("invalid %s entry %q (empty key)", label, part)
	}
	b, err := strconv.ParseBool(strings.TrimSpace(val))
	if err != nil {
		return fmt.Errorf("invalid %s bool in %q: %w", label, part, err)
	}
	out[key] = b
	return nil
}

// splitLines splits text into trimmed, non-empty lines.
func splitLines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// VersionAdvances reports, for each supplied version source, whether its version
// monotonically advanced between the merge base of base/head and head. sources
// maps component id to its repository-relative version-source path; callers pass
// only the version sources that actually changed in the diff, so an unchanged
// source is never mistaken for an advance.
//
// The comparison uses the merge base of base and head (not base itself) so it is
// consistent with the three-dot diff used to compute the changed-path set:
// commits that advanced the base branch independently after the branch point are
// excluded from both. Content is read with `git show <rev>:<path>`.
//
// Advance rules per source:
//   - present at head only (new component): advance, provided the head version
//     parses;
//   - present at base only (deleted): not an advance;
//   - present at both, head > base: advance;
//   - present at both, head == base (whitespace/comment-only touch): not an
//     advance;
//   - present at both, head < base: an error (a version must never decrease);
//   - unreadable/invalid version content, or absent at both revisions: an error.
//
// Errors are runtime failures; the caller maps them to the runtime exit code.
//
// Each returned [Advance] carries the canonical previous/current version strings
// (read from the version source at each revision) alongside the advance
// decision, so downstream can emit per-component versions.
func VersionAdvances(dir, base, head string, sources map[string]string) (map[string]Advance, error) {
	out := map[string]Advance{}
	if len(sources) == 0 {
		return out, nil
	}
	if err := validateRevision("base", base); err != nil {
		return nil, err
	}
	if err := validateRevision("head", head); err != nil {
		return nil, err
	}
	mergeBase, err := gitMergeBase(dir, base, head)
	if err != nil {
		return nil, err
	}
	for id, path := range sources {
		adv, err := advanceForSource(dir, mergeBase, head, path)
		if err != nil {
			return nil, fmt.Errorf("component %q version source %q: %w", id, path, err)
		}
		out[id] = adv
	}
	return out, nil
}

// advanceForSource decides whether a single version source advanced between the
// merge base and head revisions, returning the canonical versions at each.
func advanceForSource(dir, mergeBase, head, path string) (Advance, error) {
	baseContent, baseOK := gitShow(dir, mergeBase, path)
	headContent, headOK := gitShow(dir, head, path)
	return decideAdvance(baseContent, baseOK, headContent, headOK)
}

// decideAdvance applies the monotonic-advance rules to the base/head content of
// a version source. baseOK/headOK indicate whether the file existed at each
// revision.
func decideAdvance(baseContent []byte, baseOK bool, headContent []byte, headOK bool) (Advance, error) {
	switch {
	case !baseOK && !headOK:
		return Advance{}, errors.New("version source not found at base or head")
	case baseOK && !headOK:
		return Advance{}, nil // deleted: not a version bump
	case !baseOK && headOK:
		headVer, err := parseVersionContent(headContent)
		if err != nil {
			return Advance{}, err
		}
		return Advance{Advanced: true, Current: headVer.String()}, nil // new component
	default:
		return compareVersions(baseContent, headContent)
	}
}

// compareVersions parses both revisions' content and reports whether head
// strictly advanced over base, returning the canonical versions and erroring on
// a decrease or unparseable content.
func compareVersions(baseContent, headContent []byte) (Advance, error) {
	baseVer, err := parseVersionContent(baseContent)
	if err != nil {
		return Advance{}, err
	}
	headVer, err := parseVersionContent(headContent)
	if err != nil {
		return Advance{}, err
	}
	previous, current := baseVer.String(), headVer.String()
	switch semver.Compare(headVer, baseVer) {
	case 1:
		return Advance{Advanced: true, Previous: previous, Current: current}, nil
	case 0:
		return Advance{Previous: previous, Current: current}, nil
	default:
		return Advance{}, fmt.Errorf("version decreased from %s to %s", baseVer, headVer)
	}
}

// parseVersionContent parses a version file's bytes into a semver.Version.
func parseVersionContent(content []byte) (semver.Version, error) {
	return semver.ParseFile(content, func(b []byte, v any) error { return yaml.Unmarshal(b, v) })
}

// gitMergeBase returns the merge base of base and head. base and head must
// already be validated.
func gitMergeBase(dir, base, head string) (string, error) {
	cmd := exec.Command("git", "merge-base", base, head, "--") //nolint:gosec // constant command; revisions validated by validateRevision.
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git merge-base %s %s: %w", base, head, err)
	}
	mb := strings.TrimSpace(string(out))
	return mb, nil
}

// gitShow returns the content of path at revision rev and whether it existed
// there. A non-zero git exit (the path is absent at that revision) is reported
// as (nil, false); rev is a validated revision or a merge-base SHA and the path
// follows the "rev:" separator, so no operator input can be read as a git
// option.
func gitShow(dir, rev, path string) ([]byte, bool) {
	cmd := exec.Command("git", "show", rev+":"+path) //nolint:gosec // constant command; rev validated, path is manifest data after the "rev:" separator.
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	return out, true
}
