package cmd

import (
	"github.com/spf13/cobra"

	"udit.ca/golem-stats/internal/stats"
)

// achievementDaysUsage says that the period, taken as gol stats takes it,
// changes nothing here.
const achievementDaysUsage = "Has no effect: achievements look at everything that was saved"

func newAchievementsCmd(a *app) *cobra.Command {
	return newSectionCmd(a, &cobra.Command{
		Use:   "achievements",
		Short: "Show every achievement, its tier and how far it has come",
		Long: `Show the achievements section of gol stats by itself. Every achievement has a
symbol in the colour of its tier, and a check mark once it is earned.

Achievements look at every saved run and security scan.`,
		Example: `  gol stats achievements
  gol stats achievements --all   # every repository on this machine`,
	}, achievementDaysUsage, func(v *view, runs []stats.Run, scans []stats.Scan, opts sectionOptions) {
		v.achievementSection(stats.CollectAchievements(runs, scans, v.loc, opts.all))
	})
}
