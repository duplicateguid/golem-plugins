package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"udit.ca/golem-semver/internal/semvermeta"
	"udit.ca/golem-semver/internal/version"
)

// bumpOptions holds the `bump` positional component and flags.
type bumpOptions struct {
	component string
	path      string
	pre       string
	release   bool
	dryRun    bool
	preSet    bool
}

const bumpLong = `bump rewrites version.yaml in place, advancing the version deterministically.

It performs a canonical rewrite using the shared version.yaml formatter, so keys
always come out in canonical order (major, minor, patch, then tagPrefix, name and
build when present) regardless of the input's layout.

  bump major   increment major, reset minor and patch to 0
  bump minor   increment minor, reset patch to 0
  bump patch   increment patch

The prerelease label is controlled independently of the numeric bump:

  --pre <name>   set (or change) the prerelease "name:" field
  --release      clear the prerelease "name:" field (cut a release)

--pre must be a valid SemVer pre-release label: one or more dot-separated
identifiers drawn from [0-9A-Za-z-], with no empty identifiers and no leading
zeroes on a purely numeric identifier (so "alpha", "rc.1" and "0.3.7-alpha" are
valid but "" and "01" are rejected). An invalid label is a usage error and never
written, so version.yaml stays deterministic and re-parseable.

--release clears the label only when it is actually set (--release or
--release=true). The explicit --release=false form is a deliberate no-op: it does
not cut a release and, on its own, is "nothing to do".

A numeric bump on its own preserves the existing prerelease label (and any
tagPrefix/build metadata), so 'bump patch' on 1.2.3-alpha yields 1.2.4-alpha;
add --release to cut the release instead. bump may be invoked with only
--pre/--release to toggle the label without a numeric bump.

bump never derives a bump from commit titles and never creates git tags — those
stay with 'deconflict' (advisory only) and 'repo-version --tag' respectively.`

// newBumpCmd builds `bump`: an in-place, canonical version.yaml rewrite that
// advances the numeric version and/or toggles the prerelease label. It is the
// net-new authoring counterpart to the read-only repo-version resolver.
func newBumpCmd() *cobra.Command {
	opts := &bumpOptions{}
	command := &cobra.Command{
		Use:           cmdBump + " [major|minor|patch]",
		Short:         "Bump version.yaml in place (canonical rewrite)",
		Long:          bumpLong,
		Args:          exitArgs(cobra.MaximumNArgs(1), usageErr),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(command *cobra.Command, args []string) error {
			if len(args) == 1 {
				opts.component = args[0]
			}
			opts.preSet = command.Flags().Changed("pre")
			return runBump(command, opts)
		},
	}
	command.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	flags := command.Flags()
	flags.StringVar(&opts.path, "path", "version.yaml", "path to the version.yaml to rewrite")
	flags.StringVar(&opts.pre, "pre", "",
		"set the prerelease \"name:\" field to this SemVer pre-release label (e.g. alpha, rc.1)")
	flags.BoolVar(&opts.release, "release", false,
		"clear the prerelease \"name:\" field (cut a release); --release=false is a no-op")
	flags.BoolVar(&opts.dryRun, "dry-run", false, "print the result to stdout without writing the file")
	return command
}

// runBump reads version.yaml, applies the requested numeric bump and label
// toggle, and either prints (--dry-run) or writes the canonical result.
func runBump(command *cobra.Command, opts *bumpOptions) error {
	bump, hasBump, err := parseBumpComponent(opts.component)
	if err != nil {
		return usageErr(err)
	}
	if err := validateBumpFlags(opts, hasBump); err != nil {
		return usageErr(err)
	}

	content, err := os.ReadFile(opts.path)
	if err != nil {
		return runtimeErr(fmt.Errorf("reading %s: %w", opts.path, err))
	}
	current, err := version.ParseYAML(string(content))
	if err != nil {
		return runtimeErr(err)
	}

	result := applyBumpAndLabel(current, bump, hasBump, opts)
	rendered := result.FormatYAML()
	if opts.dryRun {
		if _, err := fmt.Fprint(command.OutOrStdout(), rendered); err != nil {
			return runtimeErr(err)
		}
		return nil
	}
	if err := writeFileFn(opts.path, []byte(rendered), 0o644); err != nil {
		return runtimeErr(err)
	}
	return nil
}

// validateBumpFlags rejects contradictory, empty, or malformed invocations. The
// release action is keyed on the *effective* --release boolean, not merely on
// whether the flag was mentioned, so `--release=false` is a deliberate no-op (it
// neither cuts a release nor, on its own, counts as work to do) rather than
// silently clearing the prerelease label.
func validateBumpFlags(opts *bumpOptions, hasBump bool) error {
	if opts.preSet && opts.release {
		return errors.New("--pre and --release are mutually exclusive")
	}
	if !hasBump && !opts.preSet && !opts.release {
		return errors.New("nothing to do: pass a component (major|minor|patch) and/or --pre/--release")
	}
	if opts.preSet && !semvermeta.IsValidPrerelease(opts.pre) {
		return fmt.Errorf("invalid --pre label %q: must be dot-separated SemVer pre-release identifiers "+
			"([0-9A-Za-z-], no empty identifiers, no leading zeroes on numeric identifiers)", opts.pre)
	}
	return nil
}

// parseBumpComponent maps the optional positional component to a version.Bump.
// hasBump is false when no component was given (a label-only invocation).
func parseBumpComponent(component string) (bump version.Bump, hasBump bool, err error) {
	switch component {
	case "":
		return "", false, nil
	case string(version.BumpMajor):
		return version.BumpMajor, true, nil
	case string(version.BumpMinor):
		return version.BumpMinor, true, nil
	case string(version.BumpPatch):
		return version.BumpPatch, true, nil
	default:
		return "", false, fmt.Errorf("unknown component %q (expected major, minor or patch)", component)
	}
}

// applyBumpAndLabel applies the numeric bump (when requested) and the prerelease
// label toggle. A numeric bump resets the lower components but preserves the
// existing prerelease label plus tagPrefix and build metadata; only --pre and
// --release change the "name:" field.
func applyBumpAndLabel(current version.Version, bump version.Bump, hasBump bool, opts *bumpOptions) version.Version {
	result := current
	if hasBump {
		result = current.ApplyBump(bump)
		result.Name = current.Name
		result.Build = current.Build
		result.TagPrefix = current.TagPrefix
	}
	switch {
	case opts.release:
		result.Name = ""
	case opts.preSet:
		result.Name = opts.pre
	}
	return result
}
