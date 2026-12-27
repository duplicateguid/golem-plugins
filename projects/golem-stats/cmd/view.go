package cmd

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"udit.ca/golem-stats/internal/palette"
	"udit.ca/golem-stats/internal/stats"
)

const (
	recentRuns    = 40
	listLength    = 5
	statWidth     = 20
	workNameWidth = 24
	// workColumnWidth has room for a name, its value and the space between two
	// lists.
	workColumnWidth = 36
	maxRepoWidth    = 44
	goalBarWidth    = 14
	// noValue stands for a number that there is none of.
	noValue = "–"
	// widthForGoalBar is the terminal width that has room for the bars.
	widthForGoalBar = 107
	achievementName = 16
	achievementTier = 7
	achievementText = 38
	// earnedMark precedes an earned achievement, so that it can be told from
	// one that is not without colour.
	earnedMark   = "✓"
	unearnedMark = " "
	// earnedWord precedes the date an achievement was earned, written with
	// dayLayout, or with monthLayout once that year is over.
	earnedWord  = "earned "
	dayLayout   = "2 Jan"
	monthLayout = "Jan 2006"
)

// view writes the report of gol stats.
type view struct {
	strings.Builder
	dark  bool
	width int
	now   time.Time
	// loc is where times of day and days are counted.
	loc *time.Location
	// home is shown as ~ in the names of repositories without a remote.
	home string
	// badges draws the badges of the achievements as images, or is nil where
	// their symbols are drawn.
	badges *badgeImages
	// images are the escape sequences of the images in the report.
	images []placedImage
}

func (v *view) line(s string) {
	v.WriteString(ansi.Truncate(s, max(1, v.width-1), "…") + "\n")
}

func (v *view) paint(r palette.Role, s string) string {
	return lipgloss.NewStyle().Foreground(r.Color(v.dark)).Render(s)
}

func (v *view) strong(r palette.Role, s string) string {
	return lipgloss.NewStyle().Foreground(r.Color(v.dark)).Bold(true).Render(s)
}

func (v *view) heading(s string) {
	v.line("")
	v.line(v.strong(palette.Text, s))
}

// report is what the report of one repository is drawn from.
type report struct {
	// history is every saved run, and runs are those of the period.
	runs, history []stats.Run
	// scans is every saved security scan.
	scans []stats.Scan
	// days is the length of the period, or 0 when it covers everything.
	days   int
	period string
}

// repo draws the report of one repository.
func (v *view) repo(r report) {
	s := stats.Summarize(r.runs)
	trend := v.trend(r.history, r.days)
	head := v.strong(palette.Brand, v.repoName(r.runs[0].Repo)) + "  " + v.paint(palette.Muted, r.period)
	if trend.any() {
		head += v.paint(palette.Muted, ", arrows against the "+stats.NounDay.Count(r.days)+" before")
	}
	v.line(head)
	v.totals(s, "typical "+s.Main, trend)
	v.recent(s.Main, latestRuns(r.runs, s.Main))
	v.work(s, stats.SummarizeReliability(r.runs).Flaky)
	v.sections(r, false)
}

// sections draws what follows the totals and lists of runs.
func (v *view) sections(r report, all bool) {
	v.securitySection(r.scans, r.history, r.days, all)
	if len(r.runs) > 0 {
		v.reliabilitySection(r, all)
	}
	v.achievementSection(stats.CollectAchievements(r.history, r.scans, v.loc, all))
}

// all draws the report over every repository.
func (v *view) all(r report) {
	runs, scans, period := r.runs, r.scans, r.period
	groups := stats.ByRepo(runs)
	s := stats.Summarize(runs)
	v.line(v.strong(palette.Brand, "All repositories") + "  " + v.paint(palette.Muted, period))
	v.line("")
	v.stats(
		stat{value: fmt.Sprint(len(groups)), label: "repositories", role: palette.Text},
		stat{value: fmt.Sprint(s.Runs), label: "runs", role: palette.Text},
		stat{value: percent(s), label: "passed", role: palette.Success},
		stat{value: stats.FormatSeconds(s.Seconds), label: "spent running", role: palette.Accent},
	)

	names := make([]string, len(groups))
	w := len("Repository")
	for i, g := range groups {
		names[i] = ansi.TruncateLeft(v.repoName(g[0].Repo), max(0, ansi.StringWidth(v.repoName(g[0].Repo))-maxRepoWidth), "")
		w = max(w, ansi.StringWidth(names[i]))
	}
	v.line("")
	row := func(name, runs, passed, open, spent, last, typical string) string {
		if len(scans) > 0 {
			passed += fmt.Sprintf("  %9s", open)
		}
		return fmt.Sprintf("%s  %5s  %6s  %8s  %-10s  %s", padRight(name, w), runs, passed, spent, last, typical)
	}
	v.line(v.strong(palette.Text, row("Repository", "Runs", "Passed", "Crit/High", "Spent", "Last run", "Typical")))
	for i, g := range groups {
		t := stats.Summarize(g)
		typical := ""
		if t.Typical > 0 {
			typical = t.Main + " " + stats.FormatSeconds(t.Typical)
		}
		cells := row(names[i], fmt.Sprint(t.Runs), percent(t), v.criticalHigh(scans, g[0].Repo),
			stats.FormatSeconds(t.Seconds), v.ago(t.Last), typical)
		v.line(v.paint(palette.SubText, cells))
	}
	v.sections(r, true)
}

// openOf is what is open in a repository, and whether it was ever scanned.
func openOf(scans []stats.Scan, repo string, now time.Time) (stats.Counts, bool) {
	of := slices.DeleteFunc(slices.Clone(scans), func(s stats.Scan) bool { return s.Repo != repo })
	if len(of) == 0 {
		return stats.Counts{}, false
	}
	return stats.SummarizeSecurity(of, nil, time.Time{}, now).Open, true
}

// criticalHigh is the open critical and high findings of a repository, as
// "1/3", or a dash when it was never scanned.
func (v *view) criticalHigh(scans []stats.Scan, repo string) string {
	open, scanned := openOf(scans, repo, v.now)
	if !scanned {
		return noValue
	}
	return fmt.Sprintf("%d/%d", open.Critical, open.High)
}

type stat struct {
	value, label string
	role         palette.Role
	// note is painted text that follows the value.
	note string
}

func (v *view) stats(all ...stat) {
	values, labels := "", ""
	for _, s := range all {
		value := v.strong(s.role, s.value)
		if s.note != "" {
			value += " " + s.note
		}
		w := max(min(statWidth, (v.width-1)/len(all)), ansi.StringWidth(s.label)+2, ansi.StringWidth(value)+2)
		values += padRight(value, w)
		labels += v.paint(palette.Muted, padRight(s.label, w))
	}
	v.line(values)
	v.line(labels)
}

// achievementSection draws every achievement with its tier and how far it has
// come towards the next one.
func (v *view) achievementSection(all []stats.Achievement) {
	earned := 0
	for _, a := range all {
		if a.Earned() {
			earned++
		}
	}
	v.heading("Achievements  " + v.paint(palette.Muted, fmt.Sprintf("%d of %d earned", earned, len(all))))
	for _, a := range all {
		v.achievement(a)
	}
}

// achievementSymbol is the terminal symbol of an achievement's badge, in the
// colour of its tier.
func achievementSymbol(a stats.Achievement) (string, palette.Role) {
	return a.Symbol(), stats.TierRole(a.BadgeTier())
}

// achievementMark tells whether an achievement was earned.
func achievementMark(a stats.Achievement) string {
	if a.Earned() {
		return earnedMark
	}
	return unearnedMark
}

// nextTier tells what an achievement is for, or once it has a tier, which one is
// next. It also tells when an earned one was earned, which takes the place of
// what it is for.
func (v *view) nextTier(a stats.Achievement) string {
	date := v.earnedDate(a.EarnedAt)
	next := slices.Index(a.Tiers, a.Tier) + 1
	switch {
	case a.Tier == "" && date != "":
		return earnedWord + date
	case a.Tier == "":
		return a.About
	case next >= len(a.Tiers):
		return strings.TrimSpace("every tier " + earnedWord + date)
	}
	text := "next: " + a.Tiers[next]
	if date != "" {
		text += ", " + earnedWord + date
	}
	return text
}

// earnedDate is the local day of t, or the month and year of one of another
// year, or nothing for the zero time.
func (v *view) earnedDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	layout := dayLayout
	if t = t.In(v.loc); t.Year() != v.now.In(v.loc).Year() {
		layout = monthLayout
	}
	return t.Format(layout)
}

// achievement draws one: the tier it reached, what is next and how far that is.
func (v *view) achievement(a stats.Achievement) {
	if v.badges != nil && v.achievementImage(a) {
		return
	}
	symbol, role := achievementSymbol(a)
	v.line(v.paint(palette.Success, achievementMark(a)+" ") + v.strong(role, symbol+" ") +
		v.achievementTitle(a) + v.paint(palette.Muted, padRight(v.nextTier(a), achievementText)) + v.achievementProgress(a))
}

// achievementTitle is the name of an achievement and the tier it reached.
func (v *view) achievementTitle(a stats.Achievement) string {
	return v.paint(palette.Text, padRight(a.Name, achievementName)) +
		v.paint(palette.SubText, padRight(a.Tier, achievementTier))
}

// achievementProgress is how far an achievement has come, with a bar where there
// is room for it.
func (v *view) achievementProgress(a stats.Achievement) string {
	if v.width < widthForGoalBar {
		return v.paint(palette.Muted, a.Now)
	}
	full := int(a.Progress * goalBarWidth)
	left := strings.Repeat("─", goalBarWidth-full)
	return v.paint(palette.Update, strings.Repeat("━", full)) + v.paint(palette.Muted, left+"  "+a.Now)
}

// repoName shortens the name of a repository for people.
func (v *view) repoName(repo string) string {
	if v.home != "" {
		if rel, err := filepath.Rel(v.home, repo); err == nil && filepath.IsAbs(repo) && !strings.HasPrefix(rel, "..") {
			return filepath.Join("~", rel)
		}
	}
	return strings.TrimPrefix(repo, "github.com/")
}

func (v *view) ago(t time.Time) string {
	d := v.now.Sub(t)
	if d < time.Minute {
		return "just now"
	}
	return age(d) + " ago"
}

// age is a length of time in its largest unit, from minutes to days.
func age(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func workName(w stats.Work) string {
	return ansi.Truncate(strings.TrimSpace(w.Name+" "+w.Kind), workNameWidth, "…")
}

func percent(s stats.Summary) string {
	if s.Passed+s.Failed == 0 {
		return noValue
	}
	// Rounded down, so that 100% means that nothing failed.
	return fmt.Sprintf("%d%%", int(s.PassRate()*100))
}

func padRight(s string, w int) string {
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}
