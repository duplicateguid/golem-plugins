package stats

import (
	"fmt"
	"math"
	"slices"
	"time"
)

const (
	stepNameChars = 36
	stepBarX      = cardPad + 300
	stepBarWidth  = 140
)

// reliabilitySection draws how reliable the runs of the period were and where
// their time went. history is every saved run, and runs those of the period.
func (c *card) reliabilitySection(history, runs []Run, now time.Time) {
	c.heading("Reliability and time", "")
	rel := SummarizeReliability(runs)
	c.field("Flaky", rerunsPiece(rel.FlakyReruns))
	c.field("Time lost", lostPiece(rel.TimeLost))
	c.field("Recovery", recoveryPiece(rel))
	c.field("Stopped", stoppedPiece(rel))
	c.field("Trend", trendPiece(history, now))
	c.field("Deploys", deploysPiece(SummarizeDeploys(history, now, cardDays)))
	c.busiest(BusiestTimes(runs, now.Location()))
	c.stepShare(StepTimings(runs))
	c.versions(TypicalByVersion(runs))
}

// rerunsPiece tells of flaky CI runs, which are those that passed on a later
// attempt.
func rerunsPiece(n int) piece {
	if n == 0 {
		return piece{classMuted, "no run passed on a rerun"}
	}
	return piece{classText, fmt.Sprintf("runs that passed on a rerun: %d", n)}
}

func lostPiece(seconds float64) piece {
	if seconds == 0 {
		return piece{classMuted, "none, no run failed"}
	}
	return piece{classText, FormatSeconds(seconds) + " in failed runs"}
}

func recoveryPiece(rel Reliability) piece {
	if rel.Recoveries == 0 {
		return piece{classMuted, "no failed run was followed by a pass"}
	}
	return piece{classText, fmt.Sprintf("typically %s from a failure to the next pass (%s)",
		FormatSeconds(rel.Recovery), Times(rel.Recoveries))}
}

func stoppedPiece(rel Reliability) piece {
	if rel.Stopped == 0 {
		return piece{classMuted, "no run was stopped"}
	}
	return piece{classText, fmt.Sprintf("%d of %s (%d%%), typically after %s",
		rel.Stopped, NounRun.Count(rel.Runs), int(math.Round(rel.StoppedShare()*100)), FormatSeconds(rel.StoppedTypical))}
}

func trendPiece(history []Run, now time.Time) piece {
	t, ok := TrendOf(history, now, cardDays)
	if !ok {
		return piece{classMuted, "not available, no runs in the period before"}
	}
	took := "typical run " + FormatSeconds(t.Now.Typical)
	if t.Now.Typical == 0 {
		took = "no passing run"
	}
	if t.Before.Typical > 0 {
		took += " (was " + FormatSeconds(t.Before.Typical) + ")"
	}
	return piece{classText, fmt.Sprintf("%s, %d%% passed (was %d%%), over %d days",
		took, int(t.Now.PassRate()*100), int(t.Before.PassRate()*100), cardDays)}
}

func deploysPiece(d Deploys) piece {
	if d.Count == 0 {
		return piece{classMuted, "none in this period"}
	}
	value := fmt.Sprintf("%d, %.1f a week", d.Count, d.PerWeek)
	if d.Gaps > 0 {
		value += ", typically " + FormatSeconds(d.Gap) + " after a build"
	}
	return piece{classText, value}
}

// busiest draws the runs by hour of day and by weekday, Monday first.
func (c *card) busiest(b Busiest) {
	days := append(slices.Clone(b.Weekdays[1:]), b.Weekdays[0])
	hourNote, dayNote := "no runs in the period", "no runs in the period"
	if most := slices.Max(b.Hours[:]); most > 0 {
		hourNote = fmt.Sprintf("0-23h, most at %02d:00", slices.Index(b.Hours[:], most))
		day := time.Weekday((slices.Index(days, slices.Max(days)) + 1) % len(b.Weekdays))
		dayNote = "Mon-Sun, most on " + day.String()
	}
	c.spark("Runs by hour", b.Hours[:], 8, hourNote)
	c.spark("Runs by weekday", days, 14, dayNote)
}

// stepShare draws how much of a typical run each job takes.
func (c *card) stepShare(steps []StepTiming) {
	const label = "Step share"
	if len(steps) == 0 {
		c.field(label, piece{classMuted, "no passing run has steps that took time"})
		return
	}
	c.field(label, piece{classMuted, "of a typical passing run"})
	for _, s := range steps {
		c.y += rowHeight
		c.text("s sub", rowIndent, shorten(s.Name, stepNameChars))
		c.bar(classTrack, stepBarX, c.y-7, stepBarWidth, 5)
		c.bar(classAccent, stepBarX, c.y-7, max(5, stepBarWidth*s.Share), 5)
		value := fmt.Sprintf("%d%%  %s", int(math.Round(s.Share*100)), FormatSeconds(s.Seconds))
		if s.Parallelism > 0 {
			value += fmt.Sprintf("  %.1f at once", s.Parallelism)
		}
		c.text("s muted", stepBarX+stepBarWidth+2*charWidth, value)
	}
}

func (c *card) versions(all []VersionTiming) {
	const label = "By gol version"
	if len(all) == 0 {
		c.field(label, piece{classMuted, "no passing run tells its gol version"})
		return
	}
	rows := make([]listRow, len(all))
	for i, t := range all {
		rows[i] = listRow{t.Version, []piece{
			{classText, FormatSeconds(t.Typical)}, {classMuted, "typical of " + NounRun.Count(t.Runs)},
		}}
	}
	// The latest versions tell the most.
	slices.Reverse(rows)
	c.list(label, "", rows)
}
