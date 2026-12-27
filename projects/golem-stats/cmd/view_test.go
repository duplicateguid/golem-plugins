package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"udit.ca/golem-stats/internal/stats"
)

const (
	headFlaky = "Flaky"
	flagAll   = "--all"
	flagClear = "--clear"
)

func appendLine(t *testing.T, dir, repo string, record any) {
	t.Helper()
	line, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(dir, filepath.Base(repo)+".jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(append(line, '\n')); err != nil {
		t.Fatal(err)
	}
}

func (fx *fixture) scan(t *testing.T, repo string, ago time.Duration, counts stats.Counts, fixable int) {
	t.Helper()
	appendLine(t, filepath.Join(fx.configDir, stats.ScanDirName), repo, stats.Scan{
		Schema: stats.ScanSchema, Repo: repo, At: testNow.Add(-ago),
		Targets: []stats.Target{{Name: "web", Kind: stats.KindImage, Counts: counts, Fixable: fixable}},
	})
}

func (fx *fixture) commit(t *testing.T, commit, result string, ago time.Duration) {
	t.Helper()
	appendLine(t, filepath.Join(fx.configDir, stats.DirName), fx.repo, stats.Run{
		Schema: stats.Schema, Repo: fx.repo, At: testNow.Add(-ago), Command: "build", Commit: commit,
		Result: result, Seconds: 10,
		Steps: []stats.Step{{Name: "Build", Result: result, Items: []stats.Item{
			{Kind: stats.KindImage, Name: "web", Seconds: 10, Result: result}}}},
	})
}

func TestOverviewTrend(t *testing.T) {
	tests := []struct {
		name          string
		before, after float64
		result        string
		args          []string
		want, not     []string
	}{
		{
			"faster and passing more", 100, 80, stats.Failed, nil,
			[]string{"↓ 20%", "↑ 50 pts", "arrows against"},
			nil,
		},
		{"slower", 100, 125, stats.Passed, nil, []string{"↑ 25%"}, []string{"pts"}},
		{"no change", 100, 100, stats.Passed, nil, nil, []string{"arrows", "↑", "↓"}},
		{"everything has no trend", 100, 80, stats.Failed, []string{"--days", "0"}, nil, []string{"arrows", "↓"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t)
			fx.save(t, fx.repo, tt.result, 40*day, tt.before)
			fx.save(t, fx.repo, stats.Passed, 40*day, tt.before)
			fx.save(t, fx.repo, stats.Passed, day, tt.after)
			assertOutput(t, fx.mustRun(t, append([]string{cmdShow}, tt.args...)...), tt.want, tt.not)
		})
	}
}

// flakyHeading returns the line that heads the list of flaky work, if any.
func flakyHeading(out string) string {
	for l := range strings.Lines(out) {
		if strings.HasSuffix(strings.TrimSpace(l), headFlaky) {
			return l
		}
	}
	return ""
}

func TestOverviewUnstable(t *testing.T) {
	fx := newFixture(t)
	fx.commit(t, "a", stats.Failed, 2*time.Hour)
	if l := flakyHeading(fx.mustRun(t, cmdShow)); l != "" {
		t.Errorf("a list without flaky work: %q", l)
	}
	fx.commit(t, "a", stats.Passed, time.Hour)
	if l := flakyHeading(fx.mustRun(t, cmdShow)); !strings.Contains(l, "Fails most") {
		t.Errorf("Flaky is not beside Fails most on a wide terminal: %q", l)
	}
	fx.app.terminal = func() (int, bool) { return 80, true }
	if l := flakyHeading(fx.mustRun(t, cmdShow)); strings.TrimSpace(l) != headFlaky {
		t.Errorf("Flaky does not wrap at 80 columns: %q", l)
	}
}

func TestOverviewSecurity(t *testing.T) {
	tests := []struct {
		name      string
		counts    stats.Counts
		fixable   int
		want, not []string
	}{
		{
			"open findings",
			stats.Counts{Critical: 1, High: 2, Medium: 3, Low: 4, Negligible: 5, Unknown: 6}, 7,
			[]string{
				"1 critical, 2 high, 3 medium, 4 low, 5 negligible, 6 unknown", "7 of 21 (33%)",
				"web image", "2d ago, database age unknown", "Single findings", "not available",
				"runs of the period name no images", "no number of packages", "0 of 1 target (0%)",
			},
			[]string{"Time to fix  "},
		},
		{"clean", stats.Counts{}, 0, []string{"nothing open", noneOpen}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t)
			fx.scan(t, fx.repo, 90*day, stats.Counts{Critical: 9}, 9)
			fx.scan(t, fx.repo, 2*day, tt.counts, tt.fixable)
			// Runs or not, the section is there.
			assertOutput(t, fx.mustRun(t, cmdShow), append([]string{"No runs saved yet", "Achievements"}, tt.want...), tt.not)
		})
	}
}

func TestOverviewFindings(t *testing.T) {
	fx := newFixture(t)
	findings := make([]stats.Finding, 0, 7)
	for i := range 7 {
		findings = append(findings, stats.Finding{
			ID: fmt.Sprintf("CVE-%d", i), Severity: stats.SeverityHigh, Package: fmt.Sprintf("pkg%d", i), Fixed: "2",
		})
	}
	save := func(ago time.Duration, packages int, found []stats.Finding) {
		appendLine(t, filepath.Join(fx.configDir, stats.ScanDirName), fx.repo, stats.Scan{
			Schema: stats.ScanSchema, Repo: fx.repo, At: testNow.Add(-ago), DB: testNow.Add(-ago - day),
			Targets: []stats.Target{{
				Name: "web", Kind: stats.KindImage, Symbols: true, Packages: packages, Findings: found,
				Counts: stats.Counts{High: len(found)}, Fixable: len(found),
			}},
		})
	}
	fx.save(t, fx.repo, stats.Passed, time.Hour, 5)
	save(10*day, 400, findings)
	save(day, 300, findings[1:])
	assertOutput(t, fx.mustRun(t, cmdShow), []string{
		"from 7 to 6 open in 2 scans", "0 new, 1 fixed", "median high 9.0 days (1 fixed)", "CVE-1 high pkg1 in web image",
		"first seen 10d ago", "and 1 more", "300, first 400", "database 1d old", "1 of 1 image built has a scan (100%)",
		"1 of 1 target (100%)",
	}, []string{"Single findings"})
	assertOutput(t, fx.mustRun(t, cmdShow, flagAll), []string{filepath.Base(fx.repo) + " web image"}, nil)
}

func TestOverviewNoData(t *testing.T) {
	fx := newFixture(t)
	fx.save(t, fx.repo, stats.Passed, time.Hour, 5)
	assertOutput(t, fx.mustRun(t, cmdShow), []string{
		noScans, "no failure was followed", "no run failed", "no failed run", "no run was stopped",
		"no runs in the period before", "none in this period", "no passing run has steps", "tells its gol version",
	}, []string{"Crit/High"})
	assertOutput(t, fx.mustRun(t, cmdShow, "--days", "0"), []string{"all time has no period before it"}, nil)
}

func TestReliabilitySection(t *testing.T) {
	at := func(ago time.Duration, command, result, commit string) stats.Run {
		return stats.Run{
			Repo: "r", At: testNow.Add(-ago), Command: command, Result: result, Commit: commit, Seconds: 60, Gol: "1.17.0",
			Steps: []stats.Step{{Name: "Build", Result: result, Seconds: 60, Items: []stats.Item{
				{Kind: stats.KindImage, Name: "web", Seconds: 60, Result: result},
				{Kind: stats.KindImage, Name: "api", Seconds: 60, Result: stats.Passed},
			}}},
		}
	}
	history := []stats.Run{
		at(40*day, "build", stats.Passed, "z"),
		at(5*day, "build", stats.Failed, "a"),
		at(4*day, "build", stats.Stopped, "a"),
		at(3*day, "build", stats.Passed, "a"),
		at(2*day, "deploy", stats.Passed, "a"),
	}
	history[4].Source, history[4].Attempt = stats.SourceCI, 2
	r := report{runs: history[1:], history: history, days: 30}
	one := []string{
		"same commit: once", "1 CI run passed on a rerun", "1m 00s in failed runs", "from a failure to the next pass",
		"1 of 4 runs (25%), typically after 1m 00s", "(was 1m 00s)", "(was 100%)", "1, 0.2 a week", "after a build",
		"most at 12:00", "Mon-Sun, most on ", "2.0 at once", "1.17.0",
	}
	tests := []struct {
		name      string
		all       bool
		want, not []string
	}{
		{"one repository", false, one, []string{perRepository}},
		{"all", true, []string{perRepository, "(r web image once)"}, []string{"1.17.0"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := &view{width: 200, now: testNow, loc: time.UTC}
			v.reliabilitySection(r, tt.all)
			assertOutput(t, ansi.Strip(v.String()), tt.want, tt.not)
		})
	}
}

func TestSparklineAndListed(t *testing.T) {
	if got := sparkline([]int{0, 1, 8}); got != " ▁█" {
		t.Errorf("sparkline = %q", got)
	}
	if got := listed([]string{"a", "b", "c", "d", "e", "f", "g"}); got != "a, b, c, d, e and 2 more" {
		t.Errorf("listed = %q", got)
	}
}

func TestOverviewAllFindings(t *testing.T) {
	fx := newFixture(t)
	const clean = "github.com/acme/clean"
	for _, repo := range []string{fx.repo, otherRepo, clean} {
		fx.save(t, repo, stats.Passed, time.Hour, 5)
	}
	fx.scan(t, otherRepo, 3*day, stats.Counts{Critical: 5, High: 5}, 0)
	fx.scan(t, otherRepo, day, stats.Counts{Critical: 1, High: 3, Medium: 8}, 0)
	fx.scan(t, clean, day, stats.Counts{}, 0)
	out := fx.mustRun(t, cmdShow, flagAll)
	assertOutput(t, out, []string{"Crit/High"}, nil)
	want := map[string]string{"acme/other": "1/3", "acme/clean": "0/0", filepath.Base(fx.repo): noValue}
	for name, cell := range want {
		if !slices.ContainsFunc(slices.Collect(strings.Lines(out)), func(l string) bool {
			return strings.Contains(l, name) && strings.Contains(l, "100%") && strings.Contains(l, " "+cell+" ")
		}) {
			t.Errorf("no row of %s with %s:\n%s", name, cell, out)
		}
	}
}

func TestClearDeletesScans(t *testing.T) {
	fx := newFixture(t)
	for _, repo := range []string{fx.repo, otherRepo} {
		fx.save(t, repo, stats.Passed, time.Hour, 5)
		fx.scan(t, repo, time.Hour, stats.Counts{High: 1}, 0)
	}
	scans := func() []stats.Scan {
		all, err := stats.LoadAllScans(filepath.Join(fx.configDir, stats.ScanDirName))
		if err != nil {
			t.Fatal(err)
		}
		return all
	}
	assertOutput(t, fx.mustRun(t, cmdShow, flagClear), []string{"runs and security scans of " + fx.repo}, nil)
	if left := scans(); len(left) != 1 || left[0].Repo != otherRepo {
		t.Errorf("scans left = %v, want those of %s", left, otherRepo)
	}
	assertOutput(t, fx.mustRun(t, cmdShow, flagClear, flagAll), []string{"runs and security scans of all repositories"}, nil)
	if left := scans(); len(left) != 0 {
		t.Errorf("scans left = %v, want none", left)
	}
}

func TestScansThatCannotBeRead(t *testing.T) {
	tests := map[string][]string{"show": nil, "clear": {flagClear}, "clear all": {flagClear, flagAll}}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			fx := newFixture(t)
			if err := os.WriteFile(filepath.Join(fx.configDir, stats.ScanDirName), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := fx.run(append([]string{cmdShow}, args...)...); err == nil {
				t.Fatal("want an error")
			}
		})
	}
}

// achievementLine is an achievement and what its line shows.
type achievementLine struct {
	name      string
	width     int
	a         stats.Achievement
	want, not []string
}

func TestAchievementLines(t *testing.T) {
	tiers := []string{stats.TierBronze, stats.TierSilver, stats.TierGold}
	var (
		thisYear = time.Date(2026, 2, 12, 20, 0, 0, 0, time.UTC)
		lastYear = time.Date(2025, 12, 12, 0, 0, 0, 0, time.UTC)
	)
	tests := []achievementLine{
		{
			"first tier", pipedWidth, stats.Achievement{ID: stats.IDTenInARow, Name: "Keeper", About: "500 runs", Tiers: tiers, Progress: 0.5, Now: "250"},
			[]string{"  ≡ Keeper", "500 runs", "━━━━━━━───────", "250"}, []string{"bronze"},
		},
		{
			"next tier", pipedWidth, stats.Achievement{ID: stats.IDTenInARow, Name: "Keeper", About: "500 runs", Tiers: tiers, Tier: stats.TierBronze},
			[]string{"✓ ≡ Keeper", "bronze next: silver"}, []string{"500 runs"},
		},
		{
			"every tier", pipedWidth, stats.Achievement{ID: stats.IDTenInARow, Name: "Keeper", Tiers: tiers, Tier: stats.TierGold, Progress: 1},
			[]string{"✓ ≡ Keeper", "gold   every tier earned", "━━━━━━━━━━━━━━"}, []string{"─"},
		},
		{
			"no tiers, narrow", 80, stats.Achievement{ID: stats.IDQuickFix, Name: "Quick fix", About: "fast", Progress: 0.5, Now: "fastest 4m"},
			[]string{"  ↯ Quick fix", "fast", "fastest 4m"}, []string{"━"},
		},
		{
			"earned, without tiers", 80,
			stats.Achievement{ID: stats.IDQuickFix, Name: "Quick fix", About: "fast", Progress: 1, EarnedAt: thisYear},
			[]string{"✓ ↯ Quick fix", "earned 13 Feb"}, []string{"fast"},
		},
		{
			"earned a tier in another year", 80,
			stats.Achievement{ID: stats.IDTenInARow, Name: "Keeper", Tiers: tiers, Tier: stats.TierBronze, EarnedAt: lastYear},
			[]string{"bronze next: silver, earned Dec 2025"}, nil,
		},
		{
			"earned the last tier", 80,
			stats.Achievement{ID: stats.IDTenInARow, Name: "Keeper", Tiers: tiers, Tier: stats.TierGold, Progress: 1, EarnedAt: thisYear},
			[]string{"gold   every tier earned 13 Feb"}, nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The date is the one of where the machine is.
			v := &view{width: tt.width, now: testNow, loc: time.FixedZone("", 5*3600)}
			v.achievement(tt.a)
			assertOutput(t, ansi.Strip(v.String()), tt.want, tt.not)
		})
	}
}

// What the files hold reaches the terminal without what could control it. JSON
// keeps it, escaped.
func TestSavedTextCannotControlTheTerminal(t *testing.T) {
	const (
		clear = "\x1b[2J"
		bell  = "\x07"
	)
	fx := newFixture(t)
	appendLine(t, filepath.Join(fx.configDir, stats.DirName), fx.repo, stats.Run{
		Schema: stats.Schema, Repo: fx.repo, At: testNow.Add(-time.Hour), Command: "build", Result: stats.Passed,
		Seconds: 5, Gol: "1.18.0" + clear + bell, Commit: "abc" + bell,
		Steps: []stats.Step{{Name: "Build" + clear, Result: stats.Passed, Seconds: 5, Items: []stats.Item{
			{Kind: stats.KindImage, Name: "web" + clear, Seconds: 5, Result: stats.Passed}}}},
	})
	appendLine(t, filepath.Join(fx.configDir, stats.ScanDirName), fx.repo, stats.Scan{
		Schema: stats.ScanSchema, Repo: fx.repo, At: testNow.Add(-time.Hour),
		Targets: []stats.Target{{
			Name: "web" + clear, Kind: stats.KindImage, Counts: stats.Counts{High: 1},
			Findings: []stats.Finding{{ID: "CVE-1" + clear, Severity: stats.SeverityHigh, Package: "pkg" + bell}},
		}},
	})
	raw := func(args ...string) string {
		t.Helper()
		root := newRootCmd(fx.app)
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&out)
		root.SetArgs(args)
		if err := root.Execute(); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return out.String()
	}
	for _, args := range [][]string{{cmdShow}, {cmdShow, flagAll}, {cmdSecurity}, {cmdAchievements}} {
		out := raw(args...)
		assertOutput(t, out, nil, []string{clear, bell})
		if args[0] == cmdAchievements {
			continue
		}
		assertOutput(t, out, []string{"web[2J"}, nil)
	}
	assertOutput(t, raw(cmdShow), []string{"1.18.0[2J", "CVE-1[2J high pkg in web[2J image"}, nil)
	assertOutput(t, raw(cmdShow, "--json"), []string{`1.18.0\u001b[2J\u0007`}, []string{clear, bell})
}
