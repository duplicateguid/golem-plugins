package cmd

import (
	"errors"
	"io"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	"github.com/duplicateguid/golem/projects/golem-stats/internal/stats"
)

const (
	envRepository = "GITHUB_REPOSITORY"
	envServerURL  = "GITHUB_SERVER_URL"
	flagDir       = "dir"
)

func newCICmd(a *app) *cobra.Command {
	var dir string
	var list bool
	cmd := &cobra.Command{
		Use:   "ci",
		Short: "Save the times of GitHub Actions runs and draw them as an SVG",
		Long: `Save how long GitHub Actions runs and their jobs took, and draw the history as an
SVG for the README.

The runs are read from standard input, one JSON object after the other:

  {"id":1,"attempt":1,"event":"push","commit":"<sha>","jobs":[<job>, ...]}

A job is what the GitHub API returns for it. The runs are added to runs.jsonl in
the directory, and stats.svg is drawn again. Golem's golem-stats.yaml reusable
workflow runs this and keeps the directory in a branch.

--list prints the runs that are already saved instead, one per line: the id, a
tab and the attempt.`,
		Example: `  gol stats ci --dir stats < runs.json
  gol stats ci --dir stats --list`,
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if dir == "" {
				return exitError{errors.New("--dir is required"), errUsage}
			}
			if list {
				return listCI(cmd.OutOrStdout(), dir)
			}
			return a.saveCI(cmd.InOrStdin(), cmd.OutOrStdout(), dir)
		},
	}
	cmd.Flags().StringVar(&dir, flagDir, "", "Directory that holds the files (required)")
	cmd.Flags().BoolVar(&list, "list", false, "Print the id and attempt of the saved runs, and change nothing")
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

func (a *app) saveCI(in io.Reader, out io.Writer, dir string) error {
	repo := a.getenv(envRepository)
	if repo == "" {
		return errors.New(envRepository + " is not set; run this in GitHub Actions")
	}
	host := "github.com"
	if u, err := url.Parse(a.getenv(envServerURL)); err == nil && u.Host != "" {
		host = u.Host
	}
	runs, err := stats.ReadCI(in, strings.ToLower(host+"/"+repo))
	if err != nil {
		return err
	}
	if err := stats.SaveCI(dir, runs, a.now()); err != nil {
		return err
	}
	say(out, "Runs saved: %d.", len(runs))
	return nil
}
