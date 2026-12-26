package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"udit.ca/golem-stats/internal/stats"
)

const (
	defaultDays = 30
	// pipedWidth is used when the output is not a terminal, where nothing wraps.
	pipedWidth = 120
	configFile = "config.yaml"
	daysUsage  = "Cover this many days, or everything with 0"
)

type showOptions struct {
	all, clear bool
	days       int
}

// source is where the runs are, and the repository that is asked about.
type source struct{ configDir, repo string }

func (s source) dir() string { return filepath.Join(s.configDir, stats.DirName) }

func (s source) scanDir() string { return filepath.Join(s.configDir, stats.ScanDirName) }

// load returns the runs and the security scans of the repository, or of every
// repository.
func (s source) load(all bool) ([]stats.Run, []stats.Scan, error) {
	loadRuns := func() ([]stats.Run, error) { return stats.Load(s.dir(), s.repo) }
	loadScans := func() ([]stats.Scan, error) { return stats.LoadScans(s.scanDir(), s.repo) }
	if all {
		loadRuns = func() ([]stats.Run, error) { return stats.LoadAll(s.dir()) }
		loadScans = func() ([]stats.Scan, error) { return stats.LoadAllScans(s.scanDir()) }
	}
	runs, err := loadRuns()
	if err != nil {
		return nil, nil, err
	}
	scans, err := loadScans()
	return runs, scans, err
}

func newShowCmd(a *app) *cobra.Command {
	var opts showOptions
	cmd := &cobra.Command{
		Use:   "show",
		Short: "Show the stats of this repository, or of all with --all",
		Long: `Show how long the builds, deploys and tests of this repository take, how often
they pass, and what is slowest, fails most or is flaky. The security stats, the
reliability and time stats and every achievement follow.

The numbers come from the runs on this machine. Runs in CI are not saved. Set
save-stats to false in config.yaml to stop saving them.

Security scans are saved by gol validate security.`,
		Example: `  gol stats
  gol stats --all        # every repository on this machine
  gol stats --days 7     # the last week
  gol stats --days 0     # everything
  gol stats --clear      # delete the runs and scans of this repository`,
		Args:        usageArgs(cobra.NoArgs),
		Annotations: map[string]string{annotationDefault: "true"},
		RunE: func(cmd *cobra.Command, _ []string) error {
			from, err := a.source(cmd, opts.days)
			if err != nil {
				return err
			}
			if opts.clear {
				return clearRuns(cmd.OutOrStdout(), from, opts.all)
			}
			return a.show(cmd.OutOrStdout(), from, opts)
		},
	}
	addScopeFlags(cmd, &opts.all, &opts.days, daysUsage)
	cmd.Flags().BoolVar(&opts.clear, "clear", false, "Delete the runs and scans of this repository, or of all with --all")
	return cmd
}

// addScopeFlags adds the flags that choose what a report covers.
func addScopeFlags(cmd *cobra.Command, all *bool, days *int, daysHelp string) {
	cmd.Flags().BoolVar(all, "all", false, "Cover every repository on this machine")
	cmd.Flags().IntVar(days, "days", defaultDays, daysHelp)
}

// source checks the period and finds the files and the repository a command is
// about.
func (a *app) source(cmd *cobra.Command, days int) (source, error) {
	if days < 0 {
		return source{}, exitError{errors.New("--days cannot be negative"), errUsage}
	}
	configDir, err := a.configDir(cmd)
	if err != nil {
		return source{}, err
	}
	workDir, err := os.Getwd()
	if err != nil {
		return source{}, fmt.Errorf("failed to get working directory: %w", err)
	}
	return source{configDir, stats.RepoID(cmd.Context(), workDir)}, nil
}

func (a *app) show(out io.Writer, from source, opts showOptions) error {
	history, scans, err := from.load(opts.all)
	if err != nil {
		return err
	}
	runs, period := history, "all time"
	if opts.days > 0 {
		runs = stats.Since(history, a.now().AddDate(0, 0, -opts.days))
		period = fmt.Sprintf("last %d days", opts.days)
	}
	v := a.newView()
	r := report{runs: runs, history: history, scans: scans, days: opts.days, period: period}
	switch {
	case len(runs) == 0:
		say(out, "%s", noRuns(from.configDir, len(history), period))
		// What was saved before is still worth showing.
		if len(history)+len(scans) == 0 {
			return nil
		}
		v.sections(r, opts.all)
	case opts.all:
		v.all(r)
	default:
		v.repo(r)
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

// clearRuns deletes the saved runs and security scans.
func clearRuns(out io.Writer, from source, all bool) error {
	clearDir := func(dir string) error { return stats.Clear(dir, from.repo) }
	of := from.repo
	if all {
		clearDir, of = stats.ClearAll, "all repositories"
	}
	for _, dir := range []string{from.dir(), from.scanDir()} {
		if err := clearDir(dir); err != nil {
			return err
		}
	}
	say(out, "Deleted the saved runs and security scans of %s.", of)
	return nil
}

func (a *app) newView() *view {
	v := &view{dark: true, width: pipedWidth, now: a.now(), loc: time.Local}
	v.home, _ = os.UserHomeDir()
	if w, dark := a.terminal(); w > 0 {
		v.width, v.dark = w, dark
	}
	return v
}
