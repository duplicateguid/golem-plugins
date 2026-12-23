package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/duplicateguid/golem/projects/golem-stats/internal/stats"
)

const (
	defaultDays = 30
	// pipedWidth is used when the output is not a terminal, where nothing wraps.
	pipedWidth = 120
	configFile = "config.yaml"
)

type showOptions struct {
	all, clear bool
	days       int
}

// source is where the runs are, and the repository that is asked about.
type source struct{ configDir, repo string }

func (s source) dir() string { return filepath.Join(s.configDir, stats.DirName) }

func newShowCmd(a *app) *cobra.Command {
	var opts showOptions
	cmd := &cobra.Command{
		Use:   "show",
		Short: "Show the stats of this repository, or of all with --all",
		Long: `Show how long the builds, deploys and tests of this repository take, how often
they pass, and what is slowest or fails most.

The numbers come from the runs on this machine. Runs in CI are not saved. Set
save-stats to false in config.yaml to stop saving them.`,
		Example: `  gol stats
  gol stats --all        # every repository on this machine
  gol stats --days 7     # the last week
  gol stats --days 0     # everything
  gol stats --clear      # delete the runs of this repository`,
		Args:        usageArgs(cobra.NoArgs),
		Annotations: map[string]string{annotationDefault: "true"},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if opts.days < 0 {
				return exitError{errors.New("--days cannot be negative"), errUsage}
			}
			configDir, err := a.configDir(cmd)
			if err != nil {
				return err
			}
			workDir, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("failed to get working directory: %w", err)
			}
			from := source{configDir, stats.RepoID(cmd.Context(), workDir)}
			if opts.clear {
				return clearRuns(cmd.OutOrStdout(), from, opts.all)
			}
			return a.show(cmd.OutOrStdout(), from, opts)
		},
	}
	cmd.Flags().BoolVar(&opts.all, "all", false, "Cover every repository on this machine")
	cmd.Flags().IntVar(&opts.days, "days", defaultDays, "Cover this many days, or everything with 0")
	cmd.Flags().BoolVar(&opts.clear, "clear", false, "Delete the saved runs of this repository, or of all with --all")
	return cmd
}

func (a *app) show(out io.Writer, from source, opts showOptions) error {
	load := func() ([]stats.Run, error) { return stats.Load(from.dir(), from.repo) }
	if opts.all {
		load = func() ([]stats.Run, error) { return stats.LoadAll(from.dir()) }
	}
	history, err := load()
	if err != nil {
		return err
	}
	runs, period := history, "all time"
	if opts.days > 0 {
		runs = stats.Since(history, a.now().AddDate(0, 0, -opts.days))
		period = fmt.Sprintf("last %d days", opts.days)
	}
	if len(runs) == 0 {
		say(out, "%s", noRuns(from.configDir, len(history), period))
		return nil
	}
	v := a.newView()
	if opts.all {
		v.all(runs, period)
	} else {
		v.repo(runs, history, period)
	}
	_, _ = lipgloss.Fprint(out, v.String())
	return nil
}

// noRuns says why there is nothing to show.
func noRuns(configDir string, older int, period string) string {
	path := filepath.Join(configDir, configFile)
	switch {
	case older > 0:
		return fmt.Sprintf("No runs in the %s. Use --days 0 to see all %d.", period, older)
	case savingIsOff(path):
		return "No runs saved, because save-stats is false in " + path + "."
	default:
		return "No runs saved yet. Run gol build, deploy or test first (gol 1.5.0 or newer saves them)."
	}
}

// savingIsOff reports whether the config file turns the saving of runs off. A
// file that cannot be read does not.
func savingIsOff(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var c struct {
		SaveStats *bool `yaml:"save-stats"`
	}
	return yaml.Unmarshal(raw, &c) == nil && c.SaveStats != nil && !*c.SaveStats
}

func clearRuns(out io.Writer, from source, all bool) error {
	if all {
		if err := stats.ClearAll(from.dir()); err != nil {
			return err
		}
		say(out, "Deleted the saved runs of all repositories.")
		return nil
	}
	if err := stats.Clear(from.dir(), from.repo); err != nil {
		return err
	}
	say(out, "Deleted the saved runs of %s.", from.repo)
	return nil
}

func (a *app) newView() *view {
	v := &view{dark: true, width: pipedWidth, now: a.now()}
	v.home, _ = os.UserHomeDir()
	if w, dark := a.terminal(); w > 0 {
		v.width, v.dark = w, dark
	}
	return v
}
