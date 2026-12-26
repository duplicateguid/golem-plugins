package cmd

import (
	"github.com/spf13/cobra"

	"udit.ca/golem-stats/internal/stats"
)

func newSecurityCmd(a *app) *cobra.Command {
	return newSectionCmd(a, &cobra.Command{
		Use:   "security",
		Short: "Show the security stats of this repository, or of all with --all",
		Long: `Show the security section of gol stats by itself: what the latest scans found,
what is new, fixed and oldest, and which packages and targets bring the most.

Security scans are saved by gol validate security.`,
		Example: `  gol stats security
  gol stats security --all      # every repository on this machine
  gol stats security --days 7   # the last week`,
	}, daysUsage, func(v *view, runs []stats.Run, scans []stats.Scan, opts sectionOptions) error {
		v.securitySection(scans, runs, opts.days, opts.all)
		return nil
	})
}
