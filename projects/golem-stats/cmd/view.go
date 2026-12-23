package cmd

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/duplicateguid/golem/projects/golem-stats/internal/palette"
	"github.com/duplicateguid/golem/projects/golem-stats/internal/stats"
)

const (
	recentRuns    = 40
	listLength    = 5
	statWidth     = 20
	workNameWidth = 24
	maxRepoWidth  = 44
	goalBarWidth  = 14
	// widthForGoalBar is the terminal width that has room for the bars.
	widthForGoalBar = 95
)

// view writes the report of gol stats.
type view struct {
	strings.Builder
	dark  bool
	width int
	now   time.Time
	// home is shown as ~ in the names of repositories without a remote.
	home string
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

// repo draws the report of one repository. history is all of its runs, and
// runs are those of the period.
func (v *view) repo(runs, history []stats.Run, period string) {
	s := stats.Summarize(runs)
	v.line(v.strong(palette.Brand, v.repoName(runs[0].Repo)) + "  " + v.paint(palette.Muted, period))
	v.totals(s, "typical "+s.Main)
	v.recent(s.Main, stats.OfCommand(runs, s.Main))
	v.work(s)
	v.achievements(stats.Achievements(history))
}

// all draws the report over every repository.
func (v *view) all(runs []stats.Run, period string) {
	groups := stats.ByRepo(runs)
	s := stats.Summarize(runs)
	v.line(v.strong(palette.Brand, "All repositories") + "  " + v.paint(palette.Muted, period))
	v.line("")
	v.stats(
		stat{fmt.Sprint(len(groups)), "repositories", palette.Text},
		stat{fmt.Sprint(s.Runs), "runs", palette.Text},
		stat{percent(s), "passed", palette.Success},
		stat{stats.FormatSeconds(s.Seconds), "spent running", palette.Accent},
	)

	names := make([]string, len(groups))
	w := len("Repository")
	for i, g := range groups {
		names[i] = ansi.TruncateLeft(v.repoName(g[0].Repo), max(0, ansi.StringWidth(v.repoName(g[0].Repo))-maxRepoWidth), "")
		w = max(w, ansi.StringWidth(names[i]))
	}
	v.line("")
	row := func(name, runs, passed, spent, last, typical string) string {
		return fmt.Sprintf("%s  %5s  %6s  %8s  %-10s  %s", padRight(name, w), runs, passed, spent, last, typical)
	}
	v.line(v.strong(palette.Text, row("Repository", "Runs", "Passed", "Spent", "Last run", "Typical")))
	for i, g := range groups {
		r := stats.Summarize(g)
		typical := ""
		if r.Typical > 0 {
			typical = r.Main + " " + stats.FormatSeconds(r.Typical)
		}
		cells := row(names[i], fmt.Sprint(r.Runs), percent(r), stats.FormatSeconds(r.Seconds), v.ago(r.Last), typical)
		v.line(v.paint(palette.SubText, cells))
	}
}

type stat struct {
	value, label string
	role         palette.Role
}

func (v *view) totals(s stats.Summary, typicalLabel string) {
	v.line("")
	all := []stat{
		{fmt.Sprint(s.Runs), "runs", palette.Text},
		{percent(s), "passed", palette.Success},
	}
	if s.Typical > 0 {
		all = append(all, stat{stats.FormatSeconds(s.Typical), typicalLabel, palette.Info})
	}
	v.stats(append(all, stat{stats.FormatSeconds(s.Seconds), "spent running", palette.Accent})...)
}

func (v *view) stats(all ...stat) {
	values, labels := "", ""
	for _, s := range all {
		w := max(min(statWidth, (v.width-1)/len(all)), ansi.StringWidth(s.label)+2)
		values += v.strong(s.role, padRight(s.value, w))
		labels += v.paint(palette.Muted, padRight(s.label, w))
	}
	v.line(values)
	v.line(labels)
}

// recent draws a column for each of the last runs of the main command.
func (v *view) recent(command string, runs []stats.Run) {
	n := min(recentRuns, len(runs), max(1, (v.width-1)/2))
	if n < 2 {
		return
	}
	runs = runs[len(runs)-n:]
	longest, anyFailed := 0.0, false
	for _, r := range runs {
		longest = max(longest, r.Seconds)
		anyFailed = anyFailed || r.Result == stats.Failed
	}
	v.heading(fmt.Sprintf("gol %s, latest %d", command, n))
	top, bottom, marks := "", "", ""
	for _, r := range runs {
		role, mark := palette.Info, " "
		if r.Result == stats.Failed {
			role, mark = palette.Danger, "✗"
		}
		upper, lower := column(r.Seconds, longest)
		top += v.paint(role, upper) + " "
		bottom += v.paint(role, lower) + " "
		marks += v.paint(role, mark) + " "
	}
	v.line(top)
	v.line(bottom)
	if anyFailed {
		v.line(marks)
	}
	v.line(v.paint(palette.Muted, "longest "+stats.FormatSeconds(longest)))
}

var eighths = []rune(" ▁▂▃▄▅▆▇█")

// column is a bar two lines high.
func column(value, longest float64) (upper, lower string) {
	units := 1
	if longest > 0 {
		units = max(1, int(math.Round(value/longest*16)))
	}
	return string(eighths[max(0, units-8)]), string(eighths[min(8, units)])
}

// work draws the slowest work next to what fails most.
func (v *view) work(s stats.Summary) {
	slowest, failsMost := s.Slowest[:min(listLength, len(s.Slowest))], s.FailsMost[:min(listLength, len(s.FailsMost))]
	slow := make([]string, 0, 1+len(slowest))
	slow = append(slow, v.strong(palette.Text, "Slowest"))
	for _, w := range slowest {
		slow = append(slow, v.workLine(w, palette.Accent, stats.FormatSeconds(w.Typical)))
	}
	fails := make([]string, 0, 1+len(failsMost))
	fails = append(fails, v.strong(palette.Text, "Fails most"))
	for _, w := range failsMost {
		fails = append(fails, v.workLine(w, palette.Danger, times(w.Failed)))
	}
	if len(slow) > 1 {
		v.columns(slow, fails)
	} else if len(fails) > 1 {
		v.columns(fails, nil)
	}
}

func (v *view) workLine(w stats.Work, role palette.Role, value string) string {
	return v.paint(palette.SubText, padRight(workName(w), workNameWidth)) + "  " + v.paint(role, value)
}

// columns sets two lists side by side, or below each other when that is too wide.
func (v *view) columns(left, right []string) {
	const gap = 40
	v.line("")
	if len(right) < 2 {
		right = nil
	}
	if v.width < 2*gap-5 {
		for _, l := range left {
			v.line(l)
		}
		if right != nil {
			v.line("")
		}
		left, right = right, nil
	}
	for i := range max(len(left), len(right)) {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
			l = padRight(l, gap)
		}
		v.line(l + r)
	}
}

func (v *view) achievements(all []stats.Achievement) {
	v.heading("Achievements")
	for _, a := range all {
		if a.Earned() {
			name := v.paint(palette.Text, padRight(a.Name, 18))
			v.line(v.strong(palette.Update, "★ ") + name + v.paint(palette.Muted, a.About))
			continue
		}
		start := v.paint(palette.Muted, "☆ "+padRight(a.Name, 18)+padRight(a.About, 36))
		if v.width < widthForGoalBar {
			v.line(start + v.paint(palette.Muted, a.Now))
			continue
		}
		full := int(a.Progress * goalBarWidth)
		left := strings.Repeat("─", goalBarWidth-full)
		v.line(start + v.paint(palette.Update, strings.Repeat("━", full)) + v.paint(palette.Muted, left+"  "+a.Now))
	}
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
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}

func workName(w stats.Work) string {
	return ansi.Truncate(strings.TrimSpace(w.Name+" "+w.Kind), workNameWidth, "…")
}

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}

func percent(s stats.Summary) string {
	if s.Passed+s.Failed == 0 {
		return "–"
	}
	// Rounded down, so that 100% means that nothing failed.
	return fmt.Sprintf("%d%%", int(s.PassRate()*100))
}

func padRight(s string, w int) string {
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}
