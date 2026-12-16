package cmd

import "github.com/spf13/cobra"

// Exit codes. They are a stable part of the CLI contract so non-interactive
// callers (Taskfile, GitHub Actions, git merge drivers) can branch on them.
const (
	// ExitOK indicates success (including the conservative full-build case).
	ExitOK = 0
	// ExitUsage indicates a usage or input error (bad/missing flags, malformed
	// evidence or arguments).
	ExitUsage = 2
	// ExitManifest indicates a component manifest could not be loaded or is invalid.
	ExitManifest = 3
	// ExitRuntime indicates a runtime failure (I/O, git, encoding, resolution).
	ExitRuntime = 4
	// ExitConflict indicates the version.yaml conflict resolver could not
	// deterministically resolve its input, so the caller should fall back to
	// manual/agent resolution.
	ExitConflict = 5
)

// Chart.yaml (`resolve version-conflicts --mode chart`) has its own exit
// contract. The numbers 1, 2 and 0 are frozen because workflows branch on them:
//
//	0  resolved   — a pure version-only conflict was resolved and written.
//	2  impure     — the conflict touches fields other than version:/appVersion:,
//	                or appVersion: differs and is not SemVer on both sides; the
//	                caller must defer that file to the agent/a human.
//	1  hard fail  — the chart's version: is missing/unparseable, or an input
//	                could not be read (fail closed).
//
// These deliberately differ from the version.yaml resolver's richer scheme (in
// particular they never use ExitConflict=5): a caller of chart mode only needs
// to tell "resolved", "defer this file" and "failed" apart.
const (
	ExitChartImpure   = 2
	ExitChartHardFail = 1
)

// ExitDeconflict is the failure code the `deconflict` command returns. It
// returns 1 on any bad input (missing flags, unreadable or unparseable sides) so
// the calling workflow fails closed and hands the file to an agent. `deconflict`
// is a plain 0/1 contract and deliberately does not use the richer version.yaml
// scheme (ExitConflict=5).
const ExitDeconflict = 1

// ExitError carries a process exit code alongside an error so package main can
// map a command failure to a stable exit code while still surfacing the cause.
type ExitError struct {
	Code int
	Err  error
}

// Error implements error.
func (e *ExitError) Error() string { return e.Err.Error() }

// Unwrap exposes the wrapped cause.
func (e *ExitError) Unwrap() error { return e.Err }

func usageErr(err error) error    { return &ExitError{Code: ExitUsage, Err: err} }
func manifestErr(err error) error { return &ExitError{Code: ExitManifest, Err: err} }
func runtimeErr(err error) error  { return &ExitError{Code: ExitRuntime, Err: err} }
func conflictErr(err error) error { return &ExitError{Code: ExitConflict, Err: err} }

// chartImpureErr signals a Chart.yaml conflict that is not a clean version-only
// conflict and must be deferred to the agent/a human (exit 2).
func chartImpureErr(err error) error { return &ExitError{Code: ExitChartImpure, Err: err} }

// chartHardFailErr signals an unrecoverable Chart.yaml resolution failure
// (missing/unparseable version:, or an unreadable input) that fails closed (exit 1).
func chartHardFailErr(err error) error { return &ExitError{Code: ExitChartHardFail, Err: err} }

// deconflictErr signals a `deconflict` failure and maps it to exit code 1 (see
// ExitDeconflict), so a caller keeps failing closed on bad input.
func deconflictErr(err error) error { return &ExitError{Code: ExitDeconflict, Err: err} }

// exitArgs wraps a Cobra positional-argument validator so an argument-count
// failure carries the command's documented exit code. Cobra returns a plain
// error from its validators, which package main cannot map and would otherwise
// report as exit 1, silently breaking the published exit contract.
func exitArgs(validate cobra.PositionalArgs, wrap func(error) error) cobra.PositionalArgs {
	return func(command *cobra.Command, args []string) error {
		if err := validate(command, args); err != nil {
			return wrap(err)
		}
		return nil
	}
}
