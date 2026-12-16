package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
	"udit.ca/golem-semver/internal/input"
	"udit.ca/golem-semver/internal/manifest"
	"udit.ca/golem-semver/internal/resolver"
)

// releaseOptions holds the `resolve release` command's flags.
type releaseOptions struct {
	manifestPath     string
	base             string
	head             string
	changedPathsFile string
	evidence         []string
	versionEvidence  []string
}

const releaseLong = `resolve release maps a set of changed repository paths onto a repository-owned
component graph (by convention components.yaml) and prints a stable, deterministic
JSON contract describing which components must build, test, version and release.

The engine is repository-agnostic: every repository-specific decision — which
paths belong to which component, which edges propagate in which modes, and which
opaque evidence keys gate an edge — is data in the manifest, never code here.
Downstream CI must treat the emitted JSON as authoritative and must not re-derive
the dependency graph.`

// newResolveReleaseCmd builds the selective build/test/version/release resolver.
// It is surfaced as `resolve release`, with manifest linting under
// `resolve release validate`.
func newResolveReleaseCmd() *cobra.Command {
	opts := &releaseOptions{}
	command := &cobra.Command{
		Use:           cmdRelease,
		Short:         "Resolve selective build/test/version/release from a changed-path set",
		Long:          releaseLong,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(command *cobra.Command, _ []string) error {
			return runResolveRelease(command, opts)
		},
	}
	command.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	flags := command.Flags()
	flags.StringVar(&opts.manifestPath, "manifest", "components.yaml", "path to the component manifest")
	flags.StringVar(&opts.base, "base", "", "base git revision (used when --changed-paths-file is not given)")
	flags.StringVar(&opts.head, "head", "", "head git revision (used when --changed-paths-file is not given)")
	flags.StringVar(&opts.changedPathsFile, "changed-paths-file", "",
		"file with newline-separated changed paths; '-' reads stdin")
	flags.StringArrayVar(&opts.evidence, "evidence", nil,
		"repeatable <key>=<bool> evidence for gated edges (fail-closed when omitted)")
	flags.StringArrayVar(&opts.versionEvidence, "version-evidence", nil,
		"repeatable <componentID>=<oldVersion>,<newVersion> asserting a version source's "+
			"value change; the advance is computed by comparing the two SemVers. Only valid "+
			"with --changed-paths-file (git mode reads both revisions from base/head instead)")
	command.AddCommand(newResolveReleaseValidateCmd())
	return command
}

// runResolveRelease loads the manifest, resolves the changed-path set and writes
// the JSON contract, mapping every failure to a stable exit code.
func runResolveRelease(command *cobra.Command, opts *releaseOptions) error {
	m, err := manifest.Load(opts.manifestPath)
	if err != nil {
		return manifestErr(err)
	}
	evidence, err := input.ParseEvidence(opts.evidence)
	if err != nil {
		return usageErr(err)
	}
	if opts.changedPathsFile == "" && len(opts.versionEvidence) > 0 {
		return usageErr(errors.New("--version-evidence is only valid with --changed-paths-file"))
	}
	paths, err := input.ChangedPaths(input.Options{
		Base:             opts.base,
		Head:             opts.head,
		ChangedPathsFile: opts.changedPathsFile,
	}, command.InOrStdin())
	if err != nil {
		if errors.Is(err, input.ErrMissingRange) {
			return usageErr(err)
		}
		return runtimeErr(err)
	}
	advanced, err := releaseVersionAdvances(opts, m, paths)
	if err != nil {
		return err
	}
	res, err := resolver.Resolve(m, resolver.Request{
		Base:            opts.base,
		Head:            opts.head,
		ChangedPaths:    paths,
		Evidence:        evidence,
		VersionAdvanced: advancedFlags(advanced),
		VersionValues:   versionValues(advanced),
	})
	if err != nil {
		// A component's tagPrefix (from components.yaml) composes an invalid git
		// ref. That is a manifest content-validity defect, so fail closed for the
		// whole command with ExitManifest and no JSON on stdout, rather than
		// emitting a contract carrying an unusable tag.
		return manifestErr(err)
	}
	if err := res.Write(command.OutOrStdout()); err != nil {
		return runtimeErr(err)
	}
	return nil
}

// advancedFlags projects the per-component advance results to the boolean map
// the resolver uses to decide versionChanged/release membership.
func advancedFlags(advances map[string]input.Advance) map[string]bool {
	out := make(map[string]bool, len(advances))
	for id, a := range advances {
		out[id] = a.Advanced
	}
	return out
}

// versionValues projects the per-component advance results to the canonical
// previous/current version pairs the resolver emits in the versions map.
func versionValues(advances map[string]input.Advance) map[string]resolver.VersionValue {
	out := make(map[string]resolver.VersionValue, len(advances))
	for id, a := range advances {
		out[id] = resolver.VersionValue{Previous: a.Previous, Current: a.Current}
	}
	return out
}

// releaseVersionAdvances determines which components' version sources actually
// advanced. In git mode it compares each changed source's content at the merge
// base and at head; in injected changed-path mode the before/after versions are
// supplied via --version-evidence and compared here (a bare path touch is never
// treated as an advance). It returns an already-classified [ExitError] on
// failure: malformed evidence shape is a usage error, while a version decrease
// or unparseable operand is a runtime validation failure that blocks the release.
func releaseVersionAdvances(
	opts *releaseOptions, m *manifest.Manifest, paths []string,
) (map[string]input.Advance, error) {
	if opts.changedPathsFile != "" {
		advanced, err := input.ParseVersionEvidence(opts.versionEvidence)
		if err != nil {
			if input.IsVersionEvidenceUsage(err) {
				return nil, usageErr(err)
			}
			return nil, runtimeErr(err)
		}
		return advanced, nil
	}
	advanced, err := input.VersionAdvances("", opts.base, opts.head, touchedVersionSources(m, paths))
	if err != nil {
		return nil, runtimeErr(err)
	}
	return advanced, nil
}

// touchedVersionSources maps each versionable component whose version source is
// among the changed paths to that source path, so the git oracle only inspects
// sources that actually changed.
func touchedVersionSources(m *manifest.Manifest, paths []string) map[string]string {
	changed := make(map[string]struct{}, len(paths))
	for _, p := range paths {
		changed[p] = struct{}{}
	}
	out := map[string]string{}
	for _, c := range m.Components {
		if !c.Versionable() {
			continue
		}
		if _, ok := changed[c.VersionSource]; ok {
			out[c.ID] = c.VersionSource
		}
	}
	return out
}

// newResolveReleaseValidateCmd returns `resolve release validate`, which loads
// and validates a manifest and exits without resolving.
func newResolveReleaseValidateCmd() *cobra.Command {
	var manifestPath string
	command := &cobra.Command{
		Use:           "validate",
		Short:         "Validate a component manifest and exit",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(command *cobra.Command, _ []string) error {
			m, err := manifest.Load(manifestPath)
			if err != nil {
				return manifestErr(err)
			}
			_, err = fmt.Fprintf(command.OutOrStdout(),
				"manifest %q is valid (%d components, %d edges)\n",
				manifestPath, len(m.Components), len(m.Edges))
			if err != nil {
				return runtimeErr(err)
			}
			return nil
		},
	}
	command.Flags().StringVar(&manifestPath, "manifest", "components.yaml", "path to the component manifest")
	return command
}
