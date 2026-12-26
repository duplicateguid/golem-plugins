package cmd

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"udit.ca/golem-stats/internal/stats"
)

const (
	cmdSecurity     = "security"
	cmdAchievements = "achievements"
)

func TestSectionCommands(t *testing.T) {
	fx := newFixture(t)
	fx.save(t, fx.repo, stats.Passed, 2*day, 5)
	fx.save(t, otherRepo, stats.Passed, day, 5)
	fx.scan(t, fx.repo, 3*day, stats.Counts{High: 2}, 1)
	fx.scan(t, otherRepo, day, stats.Counts{Critical: 4}, 0)

	tests := []struct {
		name      string
		args      []string
		first     string
		want, not []string
	}{
		{
			"security", []string{cmdSecurity}, "Security",
			[]string{"2 high", "1 of 2 (50%)"},
			[]string{"Achievements", "Reliability", "4 critical", "spent running"},
		},
		{
			"security of all", []string{cmdSecurity, flagAll}, "Security",
			[]string{"4 critical, 2 high", "acme/other web image"},
			[]string{"Achievements"},
		},
		{
			"security of a short period", []string{cmdSecurity, "--days", "1"}, "Security",
			[]string{"0 scans in the period"}, []string{"1 scans"},
		},
		{
			"achievements", []string{cmdAchievements}, "Achievements",
			[]string{"Ten in a row", "Clean sweep"},
			[]string{"Polyglot", "Security\n", "Reliability", "spent running"},
		},
		{
			"achievements of all", []string{cmdAchievements, flagAll}, "Achievements",
			[]string{"Polyglot", "2 repositories"}, nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := fx.mustRun(t, tt.args...)
			if !strings.HasPrefix(out, tt.first) {
				t.Errorf("does not start with %q:\n%s", tt.first, out)
			}
			assertOutput(t, out, tt.want, tt.not)
		})
	}
}

// The commands draw what gol stats draws.
func TestSectionsAreThoseOfShow(t *testing.T) {
	fx := newFixture(t)
	fx.save(t, fx.repo, stats.Passed, day, 5)
	fx.scan(t, fx.repo, day, stats.Counts{High: 2}, 1)
	whole := fx.mustRun(t, cmdShow)
	for _, args := range [][]string{{cmdSecurity}, {cmdAchievements}, {cmdAchievements, "--days", "1"}} {
		if part := fx.mustRun(t, args...); !strings.Contains(whole, part) {
			t.Errorf("%v is not in gol stats:\n%s\n%s", args, part, whole)
		}
	}
}

func TestSectionsWithoutData(t *testing.T) {
	fx := newFixture(t)
	assertOutput(t, fx.mustRun(t, cmdSecurity), []string{noScans}, nil)
	assertOutput(t, fx.mustRun(t, cmdAchievements), []string{"0 of "}, []string{earnedMark})
}

func TestSectionErrors(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		setup func(t *testing.T, fx *fixture)
		usage bool
		want  string
	}{
		{name: "negative days", args: []string{cmdSecurity, "--days", "-1"}, usage: true, want: "negative"},
		{name: "argument", args: []string{cmdAchievements, "extra"}, usage: true, want: "extra"},
		{name: "stats is a file", args: []string{cmdSecurity}, setup: statsIsAFile, want: "stats files"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t)
			if tt.setup != nil {
				tt.setup(t, fx)
			}
			_, err := fx.run(tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want one with %q", err, tt.want)
			}
			if errors.Is(err, errUsage) != tt.usage {
				t.Errorf("usage error = %v, want %v", !tt.usage, tt.usage)
			}
		})
	}
}

// Without colour, an earned achievement still differs from one that is not, and
// with it each symbol has the colour of its tier.
func TestAchievementSymbols(t *testing.T) {
	tiers := []string{stats.TierBronze, stats.TierSilver, stats.TierGold}
	for _, tier := range append([]string{""}, tiers...) {
		a := stats.Achievement{ID: stats.IDTenInARow, Name: "Ten", Tiers: tiers, Tier: tier}
		symbol, role := achievementSymbol(a)
		if symbol != a.Symbol() || role != stats.TierRole(tier) {
			t.Errorf("tier %q: symbol %q, role %v", tier, symbol, role)
		}
		v := &view{width: pipedWidth, dark: true}
		v.achievement(a)
		if got := slices.Contains(strings.Fields(v.String()), earnedMark); got && tier == "" {
			t.Errorf("unearned is marked: %q", v.String())
		}
		if !strings.Contains(v.String(), lipgloss.NewStyle().Foreground(role.Color(true)).Bold(true).Render(symbol+" ")) {
			t.Errorf("tier %q: symbol is not in its colour: %q", tier, v.String())
		}
	}
}
