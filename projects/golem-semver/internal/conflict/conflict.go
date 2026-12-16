// Package conflict resolves version.yaml merge conflicts deterministically.
//
// During a rebase of an open PR onto its base branch, a version.yaml conflict
// has purely numeric semantics that must not be left to an LLM. This package
// computes the resolved version from the two conflicting sides plus the PR's
// conventional-commit title, so the same conflict always resolves the same way.
//
// Inputs map to the git rebase index stages:
//   - ours   = `git show :2:version.yaml` = the base branch being rebased onto.
//   - theirs = `git show :3:version.yaml` = the PR commit being replayed.
package conflict

import (
	"fmt"

	"udit.ca/golem-semver/internal/version"
)

// ResolveVersion resolves a version.yaml rebase conflict deterministically.
//
// The PR's prerelease label expresses intent (master = ours, pr = theirs):
//
//  1. PR keeps a prerelease label: the PR is NOT cutting a release.
//     - If master is also a prerelease, master's number is authoritative
//     (numeric increments are owned by the base branch's release tooling, so
//     the PR's hand-written number is stale): keep master exactly.
//     - If master is a final release, the PR is putting the repo back into
//     prerelease: emit the PR's label on the next patch above master.
//  2. PR drops the prerelease label: the PR is cutting a release. Honour the PR
//     author's own number (the resolver never invents a bump), guarding only against
//     a regression: if the PR's release does not exceed master, fall back to
//     master's numeric tuple as a release, and if that still does not advance,
//     take the next patch above master.
//
// It never applies a major/minor bump on its own; a breaking-change title is
// surfaced via [BreakingChangeAdvisory] instead.
//
// Build metadata: the PR's Build value takes precedence when set, as it is the
// newer intent; when the PR has no Build, master's Build is preserved so it is
// not silently dropped.
func ResolveVersion(master, pr version.Version) version.Version {
	// Rule 1: PR stays in prerelease -> not releasing.
	if pr.Name != "" {
		var result version.Version
		if master.Name != "" {
			result = master.Numeric()
			result.Name = master.Name
		} else {
			result = master.ApplyBump(version.BumpPatch)
			result.Name = pr.Name
		}
		result.Build = resolveBuild(master.Build, pr.Build)
		result.TagPrefix = resolveTagPrefix(master.TagPrefix, pr.TagPrefix)
		return result
	}

	// Rule 2: PR drops the prerelease label -> releasing. Honour the PR's
	// number, never regressing below master.
	result := pr.Numeric()
	if version.Compare(result, master) <= 0 {
		result = master.Numeric()
		if version.Compare(result, master) <= 0 {
			result = master.ApplyBump(version.BumpPatch)
		}
	}
	result.Build = resolveBuild(master.Build, pr.Build)
	result.TagPrefix = resolveTagPrefix(master.TagPrefix, pr.TagPrefix)
	return result
}

// resolveBuild picks the build metadata: the PR's wins when set; otherwise
// master's is preserved.
func resolveBuild(masterBuild, prBuild string) string {
	if prBuild != "" {
		return prBuild
	}
	return masterBuild
}

// resolveTagPrefix preserves the git-tag namespace across a conflict resolution,
// mirroring resolveBuild: the PR's tagPrefix wins when set, otherwise master's
// is kept. Because ResolveVersion rebuilds the version from Numeric()/ApplyBump()
// (which drop metadata), this is required so the merge driver never silently
// drops a tagPrefix line.
func resolveTagPrefix(masterPrefix, prPrefix string) string {
	if prPrefix != "" {
		return prPrefix
	}
	return masterPrefix
}

// BreakingChangeAdvisory returns advisory text when a PR title signals a
// breaking change that the resolved version does not reflect as a major bump,
// and an empty string otherwise.
//
// Major bumps are deliberately never applied automatically; the mismatch is
// flagged so a human can decide. An advisory is returned only when the title signals a
// breaking change and the resolved version still shares master's major component.
func BreakingChangeAdvisory(master, resolved version.Version, title string) string {
	if version.BumpFromTitle(title) != version.BumpMajor {
		return ""
	}
	if resolved.Major != master.Major {
		return ""
	}
	rendered := fmt.Sprintf("%d.%d.%d", resolved.Major, resolved.Minor, resolved.Patch)
	return "The PR title indicates a breaking change, which per semver requires a major version bump. " +
		"version.yaml was resolved to " + rendered + " without changing the major version; please review " +
		"whether a major bump is needed."
}

// ResolveFiles resolves a conflict from raw file contents. It returns the
// resolved version.yaml text and an optional advisory (empty when none).
func ResolveFiles(oursText, theirsText, title string) (content, advisory string, err error) {
	master, err := version.ParseYAML(oursText)
	if err != nil {
		return "", "", err
	}
	pr, err := version.ParseYAML(theirsText)
	if err != nil {
		return "", "", err
	}
	resolved := ResolveVersion(master, pr)
	return resolved.FormatYAML(), BreakingChangeAdvisory(master, resolved, title), nil
}
