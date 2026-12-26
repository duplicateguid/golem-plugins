package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"udit.ca/golem-stats/internal/stats"
)

// achievementDaysUsage says that the period, taken as gol stats takes it,
// changes nothing here.
const achievementDaysUsage = "Has no effect: achievements look at everything that was saved"

const (
	flagIcons = "icons"
	// iconEarned names the badge of an earned achievement without tiers.
	iconEarned = "earned"
)

func newAchievementsCmd(a *app) *cobra.Command {
	var icons string
	cmd := newSectionCmd(a, &cobra.Command{
		Use:   "achievements",
		Short: "Show every achievement, its tier and how far it has come",
		Long: `Show the achievements section of gol stats by itself. Every achievement has a
symbol in the colour of its tier, and a check mark once it is earned.

Achievements look at every saved run and security scan.

With --icons it writes the badge of every achievement in every state as an SVG
file instead, whatever was saved.`,
		Example: `  gol stats achievements
  gol stats achievements --all   # every repository on this machine
  gol stats achievements --icons badges   # write every badge into badges/`,
	}, achievementDaysUsage, func(v *view, runs []stats.Run, scans []stats.Scan, opts sectionOptions) {
		v.achievementSection(stats.CollectAchievements(runs, scans, v.loc, opts.all))
	})
	cmd.Flags().StringVar(&icons, flagIcons, "", "Write every badge as an SVG file into this directory")
	section := cmd.RunE
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if !cmd.Flags().Changed(flagIcons) {
			return section(cmd, args)
		}
		return exportIcons(cmd, icons)
	}
	return cmd
}

// exportIcons writes the badges into dir, which needs nothing that was saved.
func exportIcons(cmd *cobra.Command, dir string) error {
	days, err := cmd.Flags().GetInt("days")
	if err != nil {
		return err
	}
	if err := checkDays(days); err != nil {
		return err
	}
	if dir == "" {
		return exitError{errors.New("--icons needs a directory"), errUsage}
	}
	return writeIcons(cmd.OutOrStdout(), dir)
}

// writeIcons writes <id>.svg for every achievement as it is before it was
// earned, <id>-<tier>.svg for each of its tiers, or <id>-earned.svg when it has
// none.
func writeIcons(out io.Writer, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to create the badge directory: %w", err)
	}
	n := 0
	for _, a := range stats.Catalogue() {
		for _, state := range a.States() {
			path := filepath.Join(dir, iconName(state))
			if err := os.WriteFile(path, []byte(stats.Badge(state)), 0o644); err != nil {
				return fmt.Errorf("failed to write a badge: %w", err)
			}
			n++
		}
	}
	say(out, "Wrote %d badges to %s.", n, dir)
	return nil
}

// iconName is the file name of the badge of a in the state it is in.
func iconName(a stats.Achievement) string {
	switch {
	case a.Tier != "":
		return a.ID + "-" + a.Tier + ".svg"
	case a.Earned():
		return a.ID + "-" + iconEarned + ".svg"
	default:
		return a.ID + ".svg"
	}
}
