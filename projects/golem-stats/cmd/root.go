// Package cmd is the `gol stats` command tree.
package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"charm.land/fang/v2"
	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"gopkg.in/yaml.v3"

	"udit.ca/golem-stats/internal/ident"
)

// Exit statuses, following the plugin authoring guide.
const (
	exitOK                = 0
	exitFailed            = 1
	exitUsage             = 2
	exitUnknownSubcommand = 3
)

const (
	devVersion = "dev"
	flagConfig = "config"
)

var (
	errUsage             = errors.New("usage error")
	errUnknownSubcommand = errors.New("unknown subcommand")
)

// exitError tags an error with its exit status without changing its message.
type exitError struct {
	error
	kind error
}

func (e exitError) Unwrap() []error { return []error{e.error, e.kind} }

func exitCode(err error) int {
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, errUsage):
		return exitUsage
	case errors.Is(err, errUnknownSubcommand):
		return exitUnknownSubcommand
	default:
		return exitFailed
	}
}

// app is the command tree's dependencies, so tests run the real commands.
type app struct {
	getenv func(string) string
	now    func() time.Time
	// loc is where times of day and days are counted.
	loc *time.Location
	// terminal is the width of the terminal stdout is, or 0, and whether its
	// background is dark.
	terminal func() (width int, dark bool)
	// toTerminal reports whether stdout is a terminal.
	toTerminal func() bool
	// openConsole opens the terminal of the process, whatever stdin is.
	openConsole func() (console, error)
}

func newApp() *app {
	return &app{
		getenv: os.Getenv, now: time.Now, loc: time.Local, terminal: stdoutTerminal,
		toTerminal:  func() bool { return term.IsTerminal(int(os.Stdout.Fd())) },
		openConsole: openConsole,
	}
}

func stdoutTerminal() (width int, dark bool) {
	w, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 {
		return 0, true
	}
	return w, lipgloss.HasDarkBackground(os.Stdin, os.Stdout)
}

// configDir is the host's config directory. The host applies --config to
// GOLEM_CONFIG_DIR only when it precedes `stats`; anywhere later it reaches
// the plugin as a flag alone, so the flag wins.
func (a *app) configDir(cmd *cobra.Command) (string, error) {
	if dir, err := cmd.Flags().GetString(flagConfig); err == nil && dir != "" {
		return dir, nil
	}
	if dir := a.getenv(ident.EnvConfigDir); dir != "" {
		return dir, nil
	}
	return "", fmt.Errorf("%s is not set; run this as `%s`, or pass --config", ident.EnvConfigDir, ident.Command)
}

// addHostFlags accepts the Golem root flags the host forwards with a plugin's
// arguments. Only --config means anything here.
func addHostFlags(root *cobra.Command) {
	flags := root.PersistentFlags()
	flags.String(flagConfig, "", "Path to the golem config directory")
	flags.BoolP("verbose", "v", false, "")
	flags.String("prerelease-name", "", "")
	for _, name := range []string{flagConfig, "verbose", "prerelease-name"} {
		_ = flags.MarkHidden(name)
	}
	for _, name := range []string{"no-sudo", "fail-on-drift", "skip-preflight"} {
		flags.Bool(name, false, "")
		_ = flags.MarkHidden(name)
	}
}

// say prints one line; a closed stream is not worth failing a command over.
func say(w io.Writer, format string, args ...any) { _, _ = fmt.Fprintf(w, format+"\n", args...) }

// ParseVersionYAML renders a version.yaml (major/minor/patch) as "X.Y.Z", or
// "dev" when it cannot be read.
func ParseVersionYAML(raw []byte) string {
	var v struct {
		Major *int `yaml:"major"`
		Minor *int `yaml:"minor"`
		Patch *int `yaml:"patch"`
	}
	if err := yaml.Unmarshal(raw, &v); err != nil || v.Major == nil || v.Minor == nil || v.Patch == nil {
		return devVersion
	}
	return fmt.Sprintf("%d.%d.%d", *v.Major, *v.Minor, *v.Patch)
}

// Execute runs the command tree and returns the process exit status.
func Execute(version string) int {
	return execute(newRootCmd(newApp()), version)
}

func execute(root *cobra.Command, version string) int {
	return exitCode(fang.Execute(context.Background(), root,
		fang.WithVersion(version),
		fang.WithoutManpage(),
		fang.WithoutCompletions(),
		fang.WithErrorHandler(renderError),
		fang.WithNotifySignal(os.Interrupt),
	))
}

func newRootCmd(a *app) *cobra.Command {
	root := &cobra.Command{
		Use:                        ident.Plugin,
		Short:                      "Show how long builds take and how often they pass",
		Args:                       cobra.ArbitraryArgs,
		SilenceUsage:               true,
		SilenceErrors:              true,
		SuggestionsMinimumDistance: 2,
		RunE:                       runGroup,
	}
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return exitError{err, errUsage} })
	addHostFlags(root)
	root.AddCommand(newShowCmd(a), newSecurityCmd(a), newAchievementsCmd(a), newCICmd(a))
	return root
}

// runGroup prints help for a bare invocation and rejects a mistyped
// subcommand, which would otherwise look like success. The host adds the
// default subcommand itself, so a bare `gol stats` does not end up here.
func runGroup(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return cmd.Help()
	}
	msg := fmt.Sprintf("unknown command %q for %q", args[0], cmd.Name())
	if s := cmd.SuggestionsFor(args[0]); len(s) > 0 {
		msg += "\n\nDid you mean this?\n\t" + strings.Join(s, "\n\t")
	}
	return exitError{errors.New(msg), errUnknownSubcommand}
}

// usageArgs marks an argument-count error as a usage error.
func usageArgs(check cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := check(cmd, args); err != nil {
			return exitError{err, errUsage}
		}
		return nil
	}
}
