package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"udit.ca/golem-semver/internal/conflict"
)

// mergeDriverName is the git merge-driver key golem-semver registers. The driver
// command and the .gitattributes attribute both reference it.
const mergeDriverName = progName + "-version"

// chartMode is the --mode value that selects surgical Chart.yaml resolution;
// an empty mode means the default wholesale version.yaml resolution.
const chartMode = "chart"

// gitConfigSubcommand is the git "config" subcommand token, shared so the
// literal is not repeated across the config helpers and their tests.
const gitConfigSubcommand = "config"

// mergeDriverScript is what git runs, through `sh -c`, for a conflicted path.
// $0 is the absolute path of this binary at --install time, and $1 $2 $3 $4 are
// git's %O %A %B %P: base, ours, theirs and pathname.
//
// A driver that cannot run is dangerous: git reports a conflict but leaves %A
// holding only our side, with no markers, so theirs is silently lost. The script
// therefore hands over only once the binary has proved it starts, by printing its
// version; otherwise it writes the markers itself, with the same labels and exit
// status as mergeDriverFallback. Testing the output, not just the status, also
// rejects an empty executable file, which the shell would run successfully.
const mergeDriverScript = `case $("$0" ` + cmdVersion + ` 2>/dev/null) in "` + versionLinePrefix + `"*) ` +
	`exec "$0" ` + cmdResolve + " " + cmdVersionConflicts + " " + cmdMergeDriver + ` -- "$@";; esac; ` +
	`exec git merge-file -L ours -L base -L theirs "$2" "$1" "$3"`

// mergeDriverCommand builds the merge.<name>.driver value that runs exe. git
// shell-quotes %P itself, so the placeholders stay bare; a % in exe is doubled
// so that git does not read it as a placeholder.
func mergeDriverCommand(exe string) string {
	path := strings.ReplaceAll(filepath.ToSlash(exe), "%", "%%")
	return "sh -c " + shellQuote(mergeDriverScript) + " " + shellQuote(path) + " %O %A %B %P"
}

// shellQuote quotes s as one POSIX shell word.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// mergeDriverVersionAttribute is the .gitattributes line that routes
// version.yaml through the golem-semver merge driver.
const mergeDriverVersionAttribute = "version.yaml merge=" + mergeDriverName

// chartFileName is the base name of the file that describes a Helm chart.
const chartFileName = "Chart.yaml"

// mergeDriverAttributes returns all attribute lines --install registers, so both
// version.yaml and first-party <chartDir>/<name>/Chart.yaml conflicts route
// through the driver.
func mergeDriverAttributes(chartDir string) []string {
	return []string{
		mergeDriverVersionAttribute,
		chartDir + "/*/" + chartFileName + " merge=" + mergeDriverName,
	}
}

// Injectable git seams so the merge-driver logic is unit-testable without a
// live rebase.
var (
	conflictRebaseInProgress = gitRebaseInProgress
	conflictGitMergeFile     = gitMergeFile
)

// versionConflictsOptions holds the `resolve version-conflicts` flags.
type versionConflictsOptions struct {
	install     bool
	global      bool
	mode        string
	ours        string
	theirs      string
	title       string
	out         string
	advisoryOut string
}

const versionConflictsLong = `resolve version-conflicts deterministically reconciles a version.yaml merge
conflict using SemVer math, so two branches that both bumped the version settle
on a single correct result instead of a hand-edited guess.

It has two modes plus a git integration:

  --install            register the git merge-driver in this repository so future
                       rebases resolve version.yaml automatically. Add --global to
                       register it for your user (all repositories). Run this once;
                       you never invoke the driver by hand. git runs this binary
                       by the absolute path recorded at --install; run --install
                       again if the binary moves.
  --ours / --theirs    one-shot resolution of an explicit pair of files (the CI /
                       automation path, e.g. from 'git show :2:version.yaml' and
                       ':3:version.yaml'); prints or writes the resolved file.

With no flags it prints this help. The numeric resolution is derived purely from
the two sides; the PR --title only raises a breaking-change advisory and never
invents a bump.`

// newResolveVersionConflictsCmd builds `resolve version-conflicts`: a one-shot
// deterministic resolver, a one-time git merge-driver installer, and (hidden) the
// driver entry point git itself invokes.
func newResolveVersionConflictsCmd() *cobra.Command {
	opts := &versionConflictsOptions{}
	command := &cobra.Command{
		Use:           cmdVersionConflicts,
		Short:         "Resolve version.yaml conflicts, or install the git merge-driver",
		Long:          versionConflictsLong,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(command *cobra.Command, _ []string) error {
			return runVersionConflicts(command, opts)
		},
	}
	command.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	flags := command.Flags()
	flags.BoolVar(&opts.install, "install", false,
		"register the git merge-driver so rebases resolve version.yaml automatically")
	flags.BoolVar(&opts.global, "global", false, "with --install, register for the current user (all repositories)")
	flags.StringVar(&opts.mode, "mode", "",
		`resolution mode: "" for version.yaml (default) or "chart" for a first-party Chart.yaml`)
	flags.StringVar(&opts.ours, "ours", "", "path to the base/ours side (git show :2:version.yaml)")
	flags.StringVar(&opts.theirs, "theirs", "", "path to the PR/theirs side (git show :3:version.yaml)")
	flags.StringVar(&opts.title, "title", "", "PR title (used only for the breaking-change advisory)")
	flags.StringVar(&opts.out, "out", "", "write the resolved version.yaml here (default: stdout)")
	flags.StringVar(&opts.advisoryOut, "advisory-out", "", "write any breaking-change advisory here")
	command.AddCommand(newVersionConflictsMergeDriverCmd())
	return command
}

// runVersionConflicts dispatches between install mode, one-shot resolve mode and
// help, and rejects nonsensical flag combinations as usage errors.
func runVersionConflicts(command *cobra.Command, opts *versionConflictsOptions) error {
	if opts.mode != "" && opts.mode != chartMode {
		return usageErr(fmt.Errorf("unknown --mode %q (expected %q)", opts.mode, chartMode))
	}
	if opts.install {
		if opts.ours != "" || opts.theirs != "" {
			return usageErr(errors.New("--install cannot be combined with --ours/--theirs"))
		}
		if opts.mode != "" {
			return usageErr(errors.New("--mode is only valid for one-shot resolution, not --install"))
		}
		return installMergeDriver(command, opts.global)
	}
	if opts.global {
		return usageErr(errors.New("--global is only valid with --install"))
	}
	if opts.ours != "" || opts.theirs != "" {
		if opts.mode == chartMode {
			return runVersionConflictsChartResolve(command, opts)
		}
		return runVersionConflictsResolve(command, opts)
	}
	return command.Help()
}

// runVersionConflictsResolve reads both sides, resolves them deterministically and
// writes the result and any advisory. A non-zero exit signals the caller to fall
// back to manual/agent resolution.
func runVersionConflictsResolve(command *cobra.Command, opts *versionConflictsOptions) error {
	if opts.ours == "" || opts.theirs == "" {
		return usageErr(errors.New("--ours and --theirs are both required"))
	}
	oursText, err := os.ReadFile(opts.ours)
	if err != nil {
		return conflictErr(err)
	}
	theirsText, err := os.ReadFile(opts.theirs)
	if err != nil {
		return conflictErr(err)
	}
	content, advisory, err := conflict.ResolveFiles(string(oursText), string(theirsText), opts.title)
	if err != nil {
		return conflictErr(err)
	}
	if opts.out != "" {
		if err := writeFileFn(opts.out, []byte(content), 0o644); err != nil {
			return runtimeErr(err)
		}
	} else if _, err := fmt.Fprint(command.OutOrStdout(), content); err != nil {
		return runtimeErr(err)
	}
	if advisory != "" {
		if opts.advisoryOut != "" {
			if err := writeFileFn(opts.advisoryOut, []byte(advisory+"\n"), 0o644); err != nil {
				return runtimeErr(err)
			}
		}
		_, _ = fmt.Fprintf(command.ErrOrStderr(), "advisory: %s\n", advisory)
	}
	return nil
}

// runVersionConflictsChartResolve is the one-shot `--mode chart` path: it
// surgically resolves a first-party chart's Chart.yaml conflict (see
// [conflict.ResolveChartFiles]) with its own exit contract:
// exit 0 (resolved, content written), exit 2 (impure — nothing written, the
// caller defers to the agent/a human), exit 1 (hard failure — missing/unparseable
// version:, or an unreadable/unwritable file).
func runVersionConflictsChartResolve(command *cobra.Command, opts *versionConflictsOptions) error {
	if opts.ours == "" || opts.theirs == "" {
		return usageErr(errors.New("--ours and --theirs are both required"))
	}
	oursText, err := os.ReadFile(opts.ours)
	if err != nil {
		return chartHardFailErr(err)
	}
	theirsText, err := os.ReadFile(opts.theirs)
	if err != nil {
		return chartHardFailErr(err)
	}
	content, pure, err := conflict.ResolveChartFiles(string(oursText), string(theirsText))
	if err != nil {
		return chartHardFailErr(err)
	}
	if !pure {
		return chartImpureErr(errors.New(
			"impure: Chart.yaml conflict touches fields other than version/appVersion; " +
				"deferring to agent/manual resolution"))
	}
	if opts.out != "" {
		if err := writeFileFn(opts.out, []byte(content), 0o644); err != nil {
			return chartHardFailErr(err)
		}
		return nil
	}
	if _, err := fmt.Fprint(command.OutOrStdout(), content); err != nil {
		return chartHardFailErr(err)
	}
	return nil
}

// installMergeDriver registers the merge driver via git config and adds the
// version.yaml + chart attributes, so a rebase routes those paths through
// golem-semver. The driver command names this binary by absolute path, so
// --install must be run again if the binary moves. A local install writes the clone-local .git/info/attributes (never a
// tracked worktree .gitattributes); --global writes the user's global attributes
// file. It is idempotent. Only a local install follows the repository's
// golemLayoutFile: a --global one serves every repository.
func installMergeDriver(command *cobra.Command, global bool) error {
	exe, err := resolveExecFn()
	if err != nil {
		return runtimeErr(fmt.Errorf("resolving the %s executable: %w", progName, err))
	}
	chartDir := defaultChartDir
	if !global {
		if chartDir, err = repoChartDir(); err != nil {
			return runtimeErr(err)
		}
	}
	if err := gitConfigSet(global, "merge."+mergeDriverName+".name",
		progName+" deterministic version.yaml resolver"); err != nil {
		return runtimeErr(err)
	}
	if err := gitConfigSet(global, "merge."+mergeDriverName+".driver", mergeDriverCommand(exe)); err != nil {
		return runtimeErr(err)
	}
	attrs, err := attributesFile(global)
	if err != nil {
		return runtimeErr(err)
	}
	for _, attr := range mergeDriverAttributes(chartDir) {
		if err := ensureAttributeLine(attrs, attr); err != nil {
			return runtimeErr(err)
		}
	}
	scope := "this repository"
	if global {
		scope = "your user (all repositories)"
	}
	_, _ = fmt.Fprintf(command.OutOrStdout(),
		"installed the version.yaml merge-driver for %s\n  merge driver: %s\n  attributes:   %s\n"+
			"  binary:       %s (run --install again if it moves)\n",
		scope, mergeDriverName, attrs, exe)
	return nil
}

// attributesFile returns the gitattributes path to manage. A local install
// targets the clone-local .git/info/attributes (resolved via `git rev-parse
// --git-path info/attributes`, which is correct in worktrees, subdirectories and
// linked git-worktrees) so installation never creates or dirties a tracked
// worktree .gitattributes and unconfigured clones stay opt-out. A --global
// install writes the user's global attributes file (honouring core.attributesFile,
// else $XDG_CONFIG_HOME/git/attributes).
func attributesFile(global bool) (string, error) {
	if !global {
		return gitPath("info/attributes")
	}
	if configured, err := gitConfigGet("core.attributesFile"); err == nil && configured != "" {
		return expandHome(configured), nil
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "git", "attributes"), nil
}

// expandHome resolves a leading ~/ against the user's home directory.
func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(path, "~"))
		}
	}
	return path
}

// ensureAttributeLine appends the given merge-driver attribute to the attributes
// file unless it is already present, creating the file (and parent directories)
// if necessary.
func ensureAttributeLine(path, attribute string) error {
	existing, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, l := range strings.Split(string(existing), "\n") {
		if strings.TrimSpace(l) == attribute {
			return nil
		}
	}
	if err := mkdirAllFn(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	body := string(existing)
	if len(body) > 0 && !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	body += attribute + "\n"
	return writeFileFn(path, []byte(body), 0o644)
}

// gitConfigArgs builds a `config [--global] <rest...>` argument list.
func gitConfigArgs(global bool, rest ...string) []string {
	args := []string{gitConfigSubcommand}
	if global {
		args = append(args, "--global")
	}
	return append(args, rest...)
}

// gitConfigSet sets a git config key, at global or local (repository) scope.
func gitConfigSet(global bool, key, value string) error {
	cmd := exec.Command("git", gitConfigArgs(global, key, value)...) //nolint:gosec // git subcommand is fixed
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// gitConfigGet reads a global git config key; a missing key returns ("", nil).
func gitConfigGet(key string) (string, error) {
	cmd := exec.Command("git", gitConfigArgs(true, "--get", key)...) //nolint:gosec // git subcommand is fixed
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return "", nil // key not set
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// gitPath resolves a path inside the git directory via `git rev-parse
// --git-path <name>`. It returns the location git itself would use, correctly
// handling subdirectories, linked worktrees and separate git dirs, so callers
// never assume a literal ".git/" layout.
func gitPath(name string) (string, error) {
	out, err := exec.Command("git", "rev-parse", "--git-path", name).Output() //nolint:gosec // name is a fixed literal
	if err != nil {
		return "", fmt.Errorf("not inside a git repository: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// newVersionConflictsMergeDriverCmd is the git merge-driver entry point. git
// invokes it as `merge-driver %O %A %B [%P]` (base, ours, theirs, [pathname]) via
// the installed config; the resolved result is written back to %A (ours). It is
// hidden because users configure it once with --install and never call it
// directly. It fails closed: it only auto-resolves during an active rebase and
// otherwise — or on any resolver failure — falls back to git's own three-way
// merge markers, so an unconfigured/failed run behaves as if no driver existed.
func newVersionConflictsMergeDriverCmd() *cobra.Command {
	command := &cobra.Command{
		Use:           cmdMergeDriver + " <base> <ours> <theirs> [<pathname>]",
		Short:         "Git-invoked merge driver for version.yaml (rebase-only, fail-closed)",
		Hidden:        true,
		Args:          cobra.RangeArgs(3, 4),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(_ *cobra.Command, args []string) error {
			path := ""
			if len(args) > 3 {
				path = args[3]
			}
			return runVersionConflictsMergeDriver(args[0], args[1], args[2], path)
		},
	}
	return command
}

// runVersionConflictsMergeDriver implements the merge-driver behaviour for the
// given base (%O), ours (%A), theirs (%B) file paths and pathname (%P). The
// pathname selects surgical resolution for a Chart.yaml and the wholesale
// version.yaml resolution otherwise.
func runVersionConflictsMergeDriver(base, ours, theirs, path string) error {
	if ours == "" || theirs == "" {
		return usageErr(errors.New("ours and theirs paths are required"))
	}
	if !conflictRebaseInProgress() {
		return mergeDriverFallback(base, ours, theirs)
	}
	oursText, err := os.ReadFile(ours)
	if err != nil {
		return mergeDriverFallback(base, ours, theirs)
	}
	theirsText, err := os.ReadFile(theirs)
	if err != nil {
		return mergeDriverFallback(base, ours, theirs)
	}
	content, ok := resolveMergeDriverContent(string(oursText), string(theirsText), path)
	if !ok {
		return mergeDriverFallback(base, ours, theirs)
	}
	if writeFileFn(ours, []byte(content), 0o644) != nil {
		return mergeDriverFallback(base, ours, theirs)
	}
	return nil
}

// resolveMergeDriverContent resolves the merged file content for the merge
// driver, selecting Chart.yaml (surgical) vs version.yaml (wholesale) resolution
// from the pathname git passes as %P. It returns ok=false whenever the conflict
// cannot be auto-resolved — a chart impure conflict or any resolver error — so
// the driver falls back to git's own three-way markers (there is no agent to
// defer to locally, so the developer hand-resolves exactly as if the driver were
// not installed).
func resolveMergeDriverContent(oursText, theirsText, path string) (string, bool) {
	if isChartPath(path) {
		content, pure, err := conflict.ResolveChartFiles(oursText, theirsText)
		if err != nil || !pure {
			return "", false
		}
		return content, true
	}
	// Title is unavailable to a local driver; it only feeds the advisory, never
	// the numeric resolution, so the resolved version is identical regardless.
	content, _, err := conflict.ResolveFiles(oursText, theirsText, "")
	if err != nil {
		return "", false
	}
	return content, true
}

// isChartPath reports whether a %P pathname is a chart's Chart.yaml. The
// attributes already chose which charts reach the driver, so the directory is not
// checked again: .golem.yaml, which can rename it, may itself be in conflict now.
func isChartPath(name string) bool {
	return name == chartFileName || strings.HasSuffix(name, "/"+chartFileName)
}

// mergeDriverFallback reproduces git's default conflict markers in ours (%A) and
// exits with git's conflict status, so a fail-closed path is indistinguishable
// from having no driver registered at all.
func mergeDriverFallback(base, ours, theirs string) error {
	code, err := conflictGitMergeFile(ours, base, theirs)
	if err != nil {
		return runtimeErr(err)
	}
	if code == 0 {
		return nil
	}
	return &ExitError{Code: code, Err: errors.New("merge left conflicts")}
}

// gitRebaseInProgress reports whether a rebase is currently in progress by
// checking for git's rebase-merge / rebase-apply state directories.
func gitRebaseInProgress() bool {
	for _, name := range []string{"rebase-merge", "rebase-apply"} {
		out, err := exec.Command("git", "rev-parse", "--git-path", name).Output()
		if err != nil {
			continue
		}
		dir := strings.TrimSpace(string(out))
		if info, statErr := os.Stat(dir); statErr == nil && info.IsDir() {
			return true
		}
	}
	return false
}

// gitMergeFile runs `git merge-file`, writing standard conflict markers into
// ours in place. It returns git's exit code (0 = clean merge, non-zero = the
// number of remaining conflicts).
func gitMergeFile(ours, base, theirs string) (int, error) {
	cmd := exec.Command("git", "merge-file", "-L", "ours", "-L", "base", "-L", "theirs", ours, base, theirs)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), nil
	}
	return 1, err
}
