package cmd

import (
	"github.com/spf13/cobra"

	"udit.ca/golem-stats/internal/stats"
)

// sectionOptions are the flags of a command that prints one section of
// gol stats.
type sectionOptions struct {
	all  bool
	days int
}

// sectionDrawer draws a section from the whole history of runs and scans.
type sectionDrawer func(v *view, runs []stats.Run, scans []stats.Scan, opts sectionOptions) error

// newSectionCmd completes cmd into a command that prints one section.
func newSectionCmd(a *app, cmd *cobra.Command, daysHelp string, draw sectionDrawer) *cobra.Command {
	var opts sectionOptions
	cmd.Args = usageArgs(cobra.NoArgs)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		from, err := a.source(cmd, opts.days)
		if err != nil {
			return err
		}
		runs, scans, err := from.load(opts.all)
		if err != nil {
			return err
		}
		v := a.newView()
		if err := draw(v, stats.PrintableRuns(runs), stats.PrintableScans(scans), opts); err != nil {
			return err
		}
		v.print(cmd.OutOrStdout())
		return nil
	}
	addScopeFlags(cmd, &opts.all, &opts.days, daysHelp)
	return cmd
}
