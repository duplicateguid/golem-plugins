package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"udit.ca/golem-semver/internal/repoversion"
)

// repoVersionGit constructs the Git implementation repo-version uses. It is a
// package variable so tests can substitute a fake without a live repository.
var repoVersionGit = func(workDir string) repoversion.Git {
	return repoversion.ExecGit{WorkDir: workDir}
}

// repoVersionOptions holds the `repo-version` flags.
type repoVersionOptions struct {
	file           string
	json           bool
	prereleaseName string
	tag            bool
	tagPrefix      string
	tagPrefixSet   bool
}

// newRepoVersionCmd computes the repository's deterministic version from
// version.yaml. Tag creation is opt-in (--tag) so the default invocation never
// mutates the working tree.
func newRepoVersionCmd() *cobra.Command {
	opts := &repoVersionOptions{}
	command := &cobra.Command{
		Use:   cmdRepoVersion,
		Short: "Compute the repository version from version.yaml",
		Long: `Compute the repository version deterministically from version.yaml.

version.yaml holds major, minor and patch plus an optional "name". When "name"
is absent the version is a clean release (VERSION_TAG = M.m.p, IS_RELEASE=true).
When "name" is present the version is a prerelease
(VERSION_TAG = M.m.p-<name>.<git-height>.h<short-sha>, IS_RELEASE=false).

--prerelease-name overrides the version.yaml "name". No git tag is created unless
--tag is given, so computing a version never mutates your checkout.

--tag-prefix namespaces the tag for multi-component repositories (e.g.
--tag-prefix 'mytool/v' yields mytool/v0.3.1). It is prepended to VERSION_TAG in
both plain and --json output and to the tag created by --tag, and composes with
prereleases. The prefix may also be set per component via a "tagPrefix" field in
version.yaml; an explicit --tag-prefix flag (including an empty one, to force the
bare M.m.p tag) takes precedence over that field. The default is the bare M.m.p,
so existing single-component consumers are unaffected.`,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(command *cobra.Command, _ []string) error {
			opts.tagPrefixSet = command.Flags().Changed("tag-prefix")
			return runRepoVersion(command, opts)
		},
	}
	flags := command.Flags()
	flags.StringVar(&opts.file, "file", "version.yaml", "path to version.yaml")
	flags.BoolVar(&opts.json, "json", false, "output version information as JSON")
	flags.StringVar(&opts.prereleaseName, "prerelease-name", "", "override the version.yaml \"name\" field")
	flags.BoolVar(&opts.tag, "tag", false, "create a git tag for the computed version if absent (mutates the repo)")
	flags.StringVar(&opts.tagPrefix, "tag-prefix", "",
		"namespace the tag with a prefix (e.g. 'mytool/v'); overrides version.yaml \"tagPrefix\". Default: bare M.m.p")
	return command
}

// runRepoVersion reads version.yaml, computes the version and prints it.
func runRepoVersion(command *cobra.Command, opts *repoVersionOptions) error {
	content, err := os.ReadFile(opts.file)
	if err != nil {
		return runtimeErr(fmt.Errorf("reading %s: %w", opts.file, err))
	}
	workDir := filepath.Dir(opts.file)
	result, err := repoversion.Calculate(string(content), repoVersionGit(workDir), repoversion.Options{
		PrereleaseName: opts.prereleaseName,
		CreateTag:      opts.tag,
		TagPrefix:      opts.tagPrefix,
		TagPrefixSet:   opts.tagPrefixSet,
	})
	if err != nil {
		return runtimeErr(err)
	}

	if opts.json {
		// Marshaling a map of strings/ints and a bool cannot fail, so the
		// encoding is treated as infallible. name/build are emitted only when
		// applicable so a clean release stays uncluttered.
		payload := map[string]any{
			"version_tag":  result.VersionTag,
			"base_version": result.BaseVersion,
			"is_release":   result.IsRelease,
			keyMajor:       result.Major,
			keyMinor:       result.Minor,
			keyPatch:       result.Patch,
		}
		if result.Name != "" {
			payload["name"] = result.Name
		}
		if result.Build != "" {
			payload["build"] = result.Build
		}
		data, _ := json.MarshalIndent(payload, "", "  ")
		if _, err := fmt.Fprintln(command.OutOrStdout(), string(data)); err != nil {
			return runtimeErr(err)
		}
		return nil
	}
	if _, err := fmt.Fprintln(command.OutOrStdout(), result.VersionTag); err != nil {
		return runtimeErr(err)
	}
	return nil
}
