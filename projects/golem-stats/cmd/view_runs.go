package cmd

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"udit.ca/golem-stats/internal/palette"
	"udit.ca/golem-stats/internal/stats"
)

const (
	// labelWidth is the width of the names of the stats in a section.
	labelWidth    = 18
	stepNameWidth = 32
	perRepository = "per repository only, run gol stats in one"
)

// ciRun is a run of a workflow in CI.
var ciRun = stats.Noun{One: "CI run", Many: "CI runs"}

// trendNotes are how the pass rate and the typical time changed, painted, or
// empty when that is not known or nothing changed.
type trendNotes struct{ passed, typical string }

func (n trendNotes) any() bool { return n.passed != "" || n.typical != "" }

func (v *view) trend(history []stats.Run, days int) trendNotes {
	t, ok := stats.TrendOf(history, v.now, days)
	if !ok {
		return trendNotes{}
	}
	var n trendNotes
	if change, ok := t.PassChange(); ok {
		n.passed = v.change(change, " pts", change > 0)
	}
	if change, ok := t.TimeChange(); ok {
		n.typical = v.change(change, "%", change < 0)
	}
	return n
}

// change is an arrow and the size of a change of a share, coloured by whether
// it is for the better.
func (v *view) change(by float64, unit string, better bool) string {
	size := int(math.Round(math.Abs(by) * 100))
	if size == 0 {
		return ""
	}
	arrow, role := "↑", palette.Danger
	if by < 0 {
		arrow = "↓"
	}
	if better {
		role = palette.Success
	}
	return v.paint(role, fmt.Sprintf("%s %d%s", arrow, size, unit))
}

func (v *view) totals(s stats.Summary, typicalLabel string, trend trendNotes) {
	v.line("")
	all := []stat{
		{value: fmt.Sprint(s.Runs), label: "runs", role: palette.Text},
		{value: percent(s), label: "passed", role: palette.Success, note: trend.passed},
	}
	if s.Typical > 0 {
		all = append(all, stat{stats.FormatSeconds(s.Typical), typicalLabel, palette.Info, trend.typical})
	}
	v.stats(append(all, stat{value: stats.FormatSeconds(s.Seconds), label: "spent running", role: palette.Accent})...)
}

// latestRuns are the last runs of command that ended by themselves, which are
// all that gol stats draws of them.
func latestRuns(runs []stats.Run, command string) []stats.Run {
	of := stats.OfCommand(runs, command)
	return of[max(0, len(of)-recentRuns):]
}

// mondayFirst are the runs by weekday, from Monday to Sunday.
func mondayFirst(b stats.Busiest) []int {
	return append(slices.Clone(b.Weekdays[1:]), b.Weekdays[0])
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

// work draws the slowest work next to what fails most and what is flaky.
func (v *view) work(s stats.Summary, flaky []stats.FlakyWork) {
	slow := make([]string, 0, 1+listLength)
	slow = append(slow, v.strong(palette.Text, "Slowest"))
	for _, w := range s.Slowest[:min(listLength, len(s.Slowest))] {
		slow = append(slow, v.workLine(w, palette.Accent, stats.FormatSeconds(w.Typical)))
	}
	fails := make([]string, 0, 1+listLength)
	fails = append(fails, v.strong(palette.Text, "Fails most"))
	for _, w := range s.FailsMost[:min(listLength, len(s.FailsMost))] {
		fails = append(fails, v.workLine(w, palette.Danger, stats.Times(w.Failed)))
	}
	flakes := make([]string, 0, 1+listLength)
	flakes = append(flakes, v.strong(palette.Text, "Flaky"))
	for _, f := range flaky[:min(listLength, len(flaky))] {
		flakes = append(flakes, v.workLine(stats.Work{Kind: f.Kind, Name: f.Name}, palette.Update, stats.Times(f.Times)))
	}
	v.columns(slow, fails, flakes)
}

func (v *view) workLine(w stats.Work, role palette.Role, value string) string {
	return v.paint(palette.SubText, padRight(workName(w), workNameWidth)) + "  " + v.paint(role, value)
}

// columns sets lists side by side, as many as the terminal has room for, and
// the rest below them. A list that has only its heading is left out.
func (v *view) columns(lists ...[]string) {
	lists = slices.DeleteFunc(lists, func(l []string) bool { return len(l) < 2 })
	// The last column needs no space after it.
	perRow := max(1, (v.width+1)/workColumnWidth)
	for row := range slices.Chunk(lists, perRow) {
		v.line("")
		v.sideBySide(row)
	}
}

func (v *view) sideBySide(lists [][]string) {
	height := 0
	for _, l := range lists {
		height = max(height, len(l))
	}
	for i := range height {
		line := ""
		for n, l := range lists {
			if i < len(l) {
				line = padRight(line, n*workColumnWidth) + l[i]
			}
		}
		v.line(line)
	}
}

// field draws one stat of a section: its name and what it is.
func (v *view) field(label, value string) {
	v.line(v.paint(palette.SubText, padRight(label, labelWidth)) + value)
}

// reliabilitySection draws how reliable the runs of the period were and where
// their time went. Over all repositories the times of steps and versions are
// left out, since the runs of different repositories cannot be compared.
func (v *view) reliabilitySection(r report, all bool) {
	v.heading("Reliability and time")
	rel := stats.SummarizeReliability(r.runs)
	v.flakyField(rel, all)
	v.field("Time lost", v.lost(rel))
	v.field("Recovery", v.recovery(rel))
	v.field("Stopped", v.stopped(rel))
	v.field("Trend", v.trendText(r.history, r.days))
	v.field("Deploys", v.deploys(stats.SummarizeDeploys(r.history, v.now, r.days)))
	v.busiest(stats.BusiestTimes(r.runs, v.loc))
	if all {
		v.field("Step share", v.paint(palette.Muted, perRepository))
		v.field("By gol version", v.paint(palette.Muted, perRepository))
		return
	}
	v.stepTimings(stats.StepTimings(r.runs))
	v.versions(stats.TypicalByVersion(r.runs))
}

func (v *view) flakyField(rel stats.Reliability, all bool) {
	value, total := v.paint(palette.Muted, "no failure was followed by a pass on the same commit"), 0
	names := make([]string, 0, len(rel.Flaky))
	for _, f := range rel.Flaky {
		total += f.Times
		work := workName(stats.Work{Kind: f.Kind, Name: f.Name})
		names = append(names, v.repoName(f.Repo)+" "+work+" "+stats.Times(f.Times))
	}
	if total > 0 {
		value = "failed, then passed on the same commit: " + stats.Times(total)
		// The list of one repository already names the flaky work.
		if all {
			value += " (" + listed(names) + ")"
		}
	}
	if rel.FlakyReruns > 0 {
		value += " · " + ciRun.Count(rel.FlakyReruns) + " passed on a rerun"
	}
	v.field("Flaky", value)
}

// listed joins the first names and counts the rest.
func listed(names []string) string {
	more := ""
	if n := len(names) - listLength; n > 0 {
		names, more = names[:listLength], fmt.Sprintf(" and %d more", n)
	}
	return strings.Join(names, ", ") + more
}

func (v *view) lost(rel stats.Reliability) string {
	if rel.TimeLost == 0 {
		return v.paint(palette.Muted, "none, no run failed")
	}
	return stats.FormatSeconds(rel.TimeLost) + " in failed runs"
}

func (v *view) recovery(rel stats.Reliability) string {
	if rel.Recoveries == 0 {
		return v.paint(palette.Muted, "no failed run was followed by a pass")
	}
	return fmt.Sprintf("typically %s from a failure to the next pass (%s)",
		stats.FormatSeconds(rel.Recovery), stats.Times(rel.Recoveries))
}

func (v *view) stopped(rel stats.Reliability) string {
	if rel.Stopped == 0 {
		return v.paint(palette.Muted, "no run was stopped")
	}
	return fmt.Sprintf("%d of %s (%d%%), typically after %s",
		rel.Stopped, stats.NounRun.Count(rel.Runs),
		int(math.Round(rel.StoppedShare()*100)), stats.FormatSeconds(rel.StoppedTypical))
}

func (v *view) trendText(history []stats.Run, days int) string {
	t, ok := stats.TrendOf(history, v.now, days)
	if !ok {
		why := "no runs in the period before"
		if days == 0 {
			why = "all time has no period before it"
		}
		return v.paint(palette.Muted, "not available, "+why)
	}
	typical := "typical " + t.Command + " " + stats.FormatSeconds(t.Now.Typical)
	if t.Now.Typical == 0 {
		typical = "no passing " + t.Command
	}
	if t.Before.Typical > 0 {
		typical += " (was " + stats.FormatSeconds(t.Before.Typical) + ")"
	}
	return fmt.Sprintf("%s, %d%% passed (was %d%%), over %s",
		typical, int(t.Now.PassRate()*100), int(t.Before.PassRate()*100), stats.NounDay.Count(days))
}

func (v *view) deploys(d stats.Deploys) string {
	if d.Count == 0 {
		return v.paint(palette.Muted, "none in this period")
	}
	value := fmt.Sprintf("%d, %.1f a week", d.Count, d.PerWeek)
	if d.Gaps > 0 {
		value += ", typically " + stats.FormatSeconds(d.Gap) + " after a build"
	}
	return value
}

// busiest draws the runs by hour of day and by weekday, Monday first.
func (v *view) busiest(b stats.Busiest) {
	hour := slices.Index(b.Hours[:], slices.Max(b.Hours[:]))
	days := mondayFirst(b)
	day := time.Weekday((slices.Index(days, slices.Max(days)) + 1) % len(b.Weekdays))
	v.field("Runs by hour", v.paint(palette.Info, sparkline(b.Hours[:]))+fmt.Sprintf("  0-23h, most at %02d:00", hour))
	v.field("Runs by weekday", v.paint(palette.Info, sparkline(days))+"  Mon-Sun, most on "+day.String())
}

// sparkline is a column one line high for each value, empty for 0.
func sparkline(values []int) string {
	highest := 0
	for _, n := range values {
		highest = max(highest, n)
	}
	out := make([]rune, len(values))
	for i, n := range values {
		out[i] = eighths[0]
		if n > 0 {
			out[i] = eighths[max(1, int(math.Round(float64(n)/float64(highest)*8)))]
		}
	}
	return string(out)
}

func (v *view) stepTimings(steps []stats.StepTiming) {
	if len(steps) == 0 {
		v.field("Step share", v.paint(palette.Muted, "no passing run has steps that took time"))
		return
	}
	v.field("Step share", v.paint(palette.Muted, "of a typical passing run"))
	for _, s := range steps {
		parallel := ""
		if s.Parallelism > 0 {
			parallel = fmt.Sprintf("  %.1f at once", s.Parallelism)
		}
		v.line(fmt.Sprintf("  %s %3d%%  %8s", padRight(ansi.Truncate(s.Name, stepNameWidth, "…"), stepNameWidth),
			int(math.Round(s.Share*100)), stats.FormatSeconds(s.Seconds)) + v.paint(palette.Muted, parallel))
	}
}

func (v *view) versions(all []stats.VersionTiming) {
	if len(all) == 0 {
		v.field("By gol version", v.paint(palette.Muted, "no passing run tells its gol version"))
		return
	}
	v.field("By gol version", v.paint(palette.Muted, "typical passing run"))
	for _, t := range all {
		v.line(fmt.Sprintf("  %s %8s", padRight(t.Version, achievementName), stats.FormatSeconds(t.Typical)) +
			v.paint(palette.Muted, "  "+stats.NounRun.Count(t.Runs)))
	}
}
