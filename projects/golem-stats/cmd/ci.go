package cmd

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"udit.ca/golem-stats/internal/stats"
)

const (
	envRepository = "GITHUB_REPOSITORY"
	envServerURL  = "GITHUB_SERVER_URL"
	envRunID      = "GITHUB_RUN_ID"
	envRunAttempt = "GITHUB_RUN_ATTEMPT"
	flagDir       = "dir"
	flagScans     = "scans"
	flagGolemFile = "golem-file"
	flagDetail    = "detail"
	flagCard      = "card"
)

type ciOptions struct {
	dir, scans, golemFile, detail, card string
	list                                bool
}

func newCICmd(a *app) *cobra.Command {
	var opts ciOptions
	cmd := &cobra.Command{
		Use:   "ci",
		Short: "Save the times and scans of GitHub Actions runs and draw them as an SVG",
		Long: `Save how long GitHub Actions runs and their jobs took, and draw the history as an
SVG for the README.

The runs are read from standard input, one JSON object after the other:

  {"id":1,"attempt":1,"event":"push","commit":"<sha>","jobs":[<job>, ...]}

A job is what the GitHub API returns for it. The runs are added to runs.jsonl in
the directory, and stats.svg is drawn again. Golem's golem-stats.yaml reusable
workflow runs this and keeps the directory in a branch.

--scans adds the security scans that gol validate security saved with
--record-dir to scans.jsonl. The .golem.yaml named by --golem-file sets two
things, and --detail and --card win over it.

stats.ci.detail is how much of a scan is kept: full, the default, keeps the
counts and the ids and packages of the findings, and summary keeps the counts
only, for a smaller file. Every save applies it to the whole file, so summary
removes what full kept earlier.

stats.ci.card is what stats.svg draws: summary, the default, for a short picture,
or full for every section of the stats.

--list prints the runs that are already saved instead, one per line: the id, a
tab and the attempt.`,
		Example: `  gol stats ci --dir stats < runs.json
  gol stats ci --dir stats --scans scans --golem-file .golem.yaml < runs.json
  gol stats ci --dir stats --list`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if opts.dir == "" {
				return exitError{errors.New("--dir is required"), errUsage}
			}
			if opts.list {
				return listCI(cmd.OutOrStdout(), opts.dir)
			}
			return a.saveCI(cmd, opts)
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&opts.dir, flagDir, "", "Directory that holds the files (required)")
	flags.StringVar(&opts.scans, flagScans, "", "Directory with the scan records to add to scans.jsonl")
	flags.StringVar(&opts.golemFile, flagGolemFile, "", "Copy of the .golem.yaml that sets stats.ci")
	flags.StringVar(&opts.detail, flagDetail, "", "What to keep of scans, full or summary; wins over --golem-file")
	flags.StringVar(&opts.card, flagCard, "", "What the SVG draws, summary or full; wins over --golem-file")
	flags.BoolVar(&opts.list, "list", false, "Print the id and attempt of the saved runs, and change nothing")
	return cmd
}

func listCI(out io.Writer, dir string) error {
	runs, err := stats.LoadCI(dir)
	if err != nil {
		return err
	}
	for _, r := range runs {
		say(out, "%s\t%d", stats.Printable(r.ID), r.Attempt)
	}
	return nil
}

func (a *app) saveCI(cmd *cobra.Command, opts ciOptions) error {
	settings, err := ciSettings(cmd, opts)
	if err != nil {
		return err
	}
	repo, err := a.actionsRepo()
	if err != nil {
		return err
	}
	runs, err := stats.ReadCI(cmd.InOrStdin(), repo)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	// The scans go first, so that nothing else is written when findings that
	// must be removed cannot be.
	if err := a.saveCIScans(out, opts, repo, settings.Detail); err != nil {
		return err
	}
	if err := stats.SaveCI(opts.dir, runs, settings.Card, a.now()); err != nil {
		return err
	}
	say(out, "Runs saved: %d.", len(runs))
	return nil
}

// ciSettings is what is kept and drawn: what --detail and --card say, or else
// the file of --golem-file, or else the defaults.
func ciSettings(cmd *cobra.Command, opts ciOptions) (stats.CIOptions, error) {
	file := stats.DefaultCIOptions()
	var detailErr, cardErr error
	if opts.golemFile != "" {
		file, detailErr, cardErr = stats.ReadCIOptions(opts.golemFile)
	}
	detail, err := ciSetting(cmd, flagDetail, opts.detail, stats.ParseCIDetail, file.Detail, detailErr)
	if err != nil {
		return stats.CIOptions{}, err
	}
	card, err := ciSetting(cmd, flagCard, opts.card, stats.ParseCICard, file.Card, cardErr)
	if err != nil {
		return stats.CIOptions{}, err
	}
	return stats.CIOptions{Detail: detail, Card: card}, nil
}

// ciSetting is one setting: value when the flag is given, or else fromFile.
// fileErr is why the file could not be used, which only warns, and only when the
// file has the say.
func ciSetting[T ~string](
	cmd *cobra.Command, flag, value string, parse func(string) (T, error), fromFile T, fileErr error,
) (T, error) {
	if cmd.Flags().Changed(flag) {
		v, err := parse(value)
		if err != nil {
			return v, exitError{fmt.Errorf("--%s: %w", flag, err), errUsage}
		}
		return v, nil
	}
	if fileErr != nil {
		say(cmd.ErrOrStderr(), "Warning: %v. Using the default %s: %s.", fileErr, flag, fromFile)
	}
	return fromFile, nil
}

// actionsRepo names the repository of the workflow, as the repo field does.
func (a *app) actionsRepo() (string, error) {
	repo := a.getenv(envRepository)
	if repo == "" {
		return "", errors.New(envRepository + " is not set; run this in GitHub Actions")
	}
	host := "github.com"
	if u, err := url.Parse(a.getenv(envServerURL)); err == nil && u.Hostname() != "" {
		host = u.Hostname()
	}
	return strings.ToLower(host + "/" + repo), nil
}

func (a *app) actionsRun(repo string) (stats.ActionsRun, error) {
	id := a.getenv(envRunID)
	attempt, err := strconv.Atoi(a.getenv(envRunAttempt))
	if id == "" || err != nil {
		return stats.ActionsRun{}, errors.New(envRunID + " and " + envRunAttempt + " are not set; run this in GitHub Actions")
	}
	return stats.ActionsRun{Repo: repo, ID: id, Attempt: attempt}, nil
}

// saveCIScans adds the scans of --scans to the scan file. Without the flag the
// file is still brought down to the detail that is asked for.
func (a *app) saveCIScans(out io.Writer, opts ciOptions, repo string, detail stats.CIDetail) error {
	var scans []stats.Scan
	others := 0
	if opts.scans != "" {
		run, err := a.actionsRun(repo)
		if err != nil {
			return err
		}
		if scans, others, err = stats.ReadRunScans(opts.scans, run); err != nil {
			return err
		}
	}
	if err := stats.SaveCIScans(opts.dir, scans, detail); err != nil {
		return err
	}
	if opts.scans != "" {
		say(out, "Scans saved: %d.", len(scans))
	}
	if others > 0 {
		say(out, "Scans of other repositories left out: %d.", others)
	}
	return nil
}
