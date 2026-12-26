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
)

type ciOptions struct {
	dir, scans, golemFile, detail string
	list                          bool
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
--record-dir to scans.jsonl. How much of a scan is kept is stats.ci.detail of the
.golem.yaml named by --golem-file, or --detail: summary, the default, keeps the
counts, and full keeps the ids and packages of the findings too. Every save
applies it to the whole file, so summary removes what full kept earlier.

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
	flags.StringVar(&opts.golemFile, flagGolemFile, "", "Copy of the .golem.yaml that sets stats.ci.detail")
	flags.StringVar(&opts.detail, flagDetail, "", "What to keep of scans, summary or full; wins over --golem-file")
	flags.BoolVar(&opts.list, "list", false, "Print the id and attempt of the saved runs, and change nothing")
	return cmd
}

func listCI(out io.Writer, dir string) error {
	runs, err := stats.LoadCI(dir)
	if err != nil {
		return err
	}
	for _, r := range runs {
		say(out, "%s\t%d", r.ID, r.Attempt)
	}
	return nil
}

func (a *app) saveCI(cmd *cobra.Command, opts ciOptions) error {
	detail, err := ciDetail(cmd, opts)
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
	if err := a.saveCIScans(out, opts, repo, detail); err != nil {
		return err
	}
	if err := stats.SaveCI(opts.dir, runs, a.now()); err != nil {
		return err
	}
	say(out, "Runs saved: %d.", len(runs))
	return nil
}

// ciDetail is how much of the scans is kept: what --detail says, or else the
// file of --golem-file. Whatever is unclear in the file keeps the summary.
func ciDetail(cmd *cobra.Command, opts ciOptions) (stats.CIDetail, error) {
	if cmd.Flags().Changed(flagDetail) {
		detail, err := stats.ParseCIDetail(opts.detail)
		if err != nil {
			return detail, exitError{fmt.Errorf("--%s: %w", flagDetail, err), errUsage}
		}
		return detail, nil
	}
	if opts.golemFile == "" {
		return stats.DetailSummary, nil
	}
	detail, err := stats.ReadCIDetail(opts.golemFile)
	if err != nil {
		say(cmd.ErrOrStderr(), "Warning: %v. Keeping the %s only.", err, detail)
	}
	return detail, nil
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
