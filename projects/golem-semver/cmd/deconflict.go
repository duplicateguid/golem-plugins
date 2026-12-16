package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
	"udit.ca/golem-semver/internal/conflict"
)

// deconflictReadStage reads a path from a git index stage. It is a package
// variable so tests can substitute a fake index without a live rebase.
var deconflictReadStage = gitShowStage

// deconflictOptions holds the `deconflict` flags.
type deconflictOptions struct {
	ours        string
	theirs      string
	title       string
	out         string
	advisoryOut string
	path        string
}

const deconflictLong = `deconflict deterministically resolves a version.yaml merge conflict.

Given the two conflicting sides plus the PR title it computes the resolved
version.yaml with pure SemVer arithmetic, never leaving the decision to an LLM.
It has two invocation modes:

  Explicit files (the CI path):
    gol semver deconflict --ours ours.yaml --theirs theirs.yaml --title "$PR_TITLE" \
               --out version.yaml --advisory-out advisory.txt

  Git-index convenience mode (no temporary files or git show needed):
    gol semver deconflict --path version.yaml
  reads the base (git show :2:) and PR (git show :3:) stages straight from the
  conflicted index and resolves in place, writing the result back to the path.

--ours is the base/master side, --theirs is the PR side; the resolution is an
asymmetric function of the two. The result is written to --out (or, in --path
mode, back to the path; otherwise stdout). The --title only raises a
breaking-change advisory — deconflict never invents a major/minor bump — which is
echoed to stderr and, when --advisory-out is given, written there too.

It exits 0 on success and non-zero on bad input (missing flags, or an unreadable
or unparseable side), so a caller can fail closed and defer the file to an agent.`

// newDeconflictCmd builds `deconflict`: the top-level version.yaml conflict
// resolver, with explicit-file and git-index (--path) modes.
func newDeconflictCmd() *cobra.Command {
	opts := &deconflictOptions{}
	command := &cobra.Command{
		Use:           cmdDeconflict,
		Short:         "Deterministically resolve a version.yaml conflict",
		Long:          deconflictLong,
		Args:          exitArgs(cobra.NoArgs, deconflictErr),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(command *cobra.Command, _ []string) error {
			return runDeconflict(command, opts)
		},
	}
	command.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return deconflictErr(err) })
	flags := command.Flags()
	flags.StringVar(&opts.ours, "ours", "", "path to the base/ours side (git show :2:version.yaml)")
	flags.StringVar(&opts.theirs, "theirs", "", "path to the PR/theirs side (git show :3:version.yaml)")
	flags.StringVar(&opts.title, "title", "", "PR title (used only for the breaking-change advisory)")
	flags.StringVar(&opts.out, "out", "", "write the resolved version.yaml here (default: stdout, or the --path file)")
	flags.StringVar(&opts.advisoryOut, "advisory-out", "", "write any breaking-change advisory here")
	flags.StringVar(&opts.path, "path", "",
		"resolve a conflicted path in place from the git index stages :2:/:3: (writes back to the path)")
	return command
}

// runDeconflict selects the input mode, resolves the two sides deterministically,
// writes the result, and surfaces any breaking-change advisory. Every failure
// maps to exit code 1.
func runDeconflict(command *cobra.Command, opts *deconflictOptions) error {
	oursText, theirsText, outTarget, err := deconflictSides(opts)
	if err != nil {
		return deconflictErr(err)
	}
	content, advisory, err := conflict.ResolveFiles(oursText, theirsText, opts.title)
	if err != nil {
		return deconflictErr(err)
	}
	if err := writeDeconflictContent(command, outTarget, content); err != nil {
		return deconflictErr(err)
	}
	return emitDeconflictAdvisory(command, opts.advisoryOut, advisory)
}

// deconflictSides resolves the two conflicting sides and the default write target
// for the selected mode: the git index in --path mode, else the explicit
// --ours/--theirs files.
func deconflictSides(opts *deconflictOptions) (ours, theirs, outTarget string, err error) {
	if opts.path != "" {
		return deconflictIndexSides(opts)
	}
	return deconflictFileSides(opts)
}

// deconflictIndexSides reads the base (:2:) and PR (:3:) stages of the conflicted
// path from the git index and defaults the write target to the path itself, so
// the conflict is resolved in place.
func deconflictIndexSides(opts *deconflictOptions) (ours, theirs, outTarget string, err error) {
	if opts.ours != "" || opts.theirs != "" {
		return "", "", "", errors.New("--path cannot be combined with --ours/--theirs")
	}
	ours, err = deconflictReadStage(opts.path, 2)
	if err != nil {
		return "", "", "", err
	}
	theirs, err = deconflictReadStage(opts.path, 3)
	if err != nil {
		return "", "", "", err
	}
	target := opts.out
	if target == "" {
		target = opts.path
	}
	return ours, theirs, target, nil
}

// deconflictFileSides reads the explicit --ours/--theirs files and defaults the
// write target to --out (empty means stdout).
func deconflictFileSides(opts *deconflictOptions) (ours, theirs, outTarget string, err error) {
	if opts.ours == "" || opts.theirs == "" {
		return "", "", "", errors.New("--ours and --theirs are required")
	}
	oursText, err := os.ReadFile(opts.ours)
	if err != nil {
		return "", "", "", err
	}
	theirsText, err := os.ReadFile(opts.theirs)
	if err != nil {
		return "", "", "", err
	}
	return string(oursText), string(theirsText), opts.out, nil
}

// writeDeconflictContent writes the resolved document to the target file, or to
// stdout when the target is empty.
func writeDeconflictContent(command *cobra.Command, target, content string) error {
	if target == "" {
		_, err := fmt.Fprint(command.OutOrStdout(), content)
		return err
	}
	return writeFileFn(target, []byte(content), 0o644)
}

// emitDeconflictAdvisory writes any breaking-change advisory to --advisory-out
// (when given) and always echoes it to stderr.
func emitDeconflictAdvisory(command *cobra.Command, advisoryOut, advisory string) error {
	if advisory == "" {
		return nil
	}
	if advisoryOut != "" {
		if err := writeFileFn(advisoryOut, []byte(advisory+"\n"), 0o644); err != nil {
			return deconflictErr(err)
		}
	}
	_, _ = fmt.Fprintf(command.ErrOrStderr(), "advisory: %s\n", advisory)
	return nil
}

// gitShowStage returns the contents of a path at a git index stage
// (`git show :<stage>:<path>`), the conflicted base (:2:) and PR (:3:) sides
// during a rebase/merge.
func gitShowStage(path string, stage int) (string, error) {
	spec := fmt.Sprintf(":%d:%s", stage, path)
	out, err := exec.Command("git", "show", spec).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return "", fmt.Errorf("git show %s failed: %s", spec, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", fmt.Errorf("git show %s failed: %w", spec, err)
	}
	return string(out), nil
}
