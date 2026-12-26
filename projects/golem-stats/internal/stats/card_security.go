package stats

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	securityTitle = "Security"
	noneOpen      = "none open"
	nothingOpen   = "✓ nothing open"
	// sparkScans is how many scans the sparkline of a card shows.
	sparkScans = 40
)

// severityCount is a number of findings of one severity, and its colour.
type severityCount struct {
	n           int
	name, class string
}

func severityCounts(c Counts) []severityCount {
	return []severityCount{
		{c.Critical, SeverityCritical, classFailed},
		{c.High, SeverityHigh, classFailed},
		{c.Medium, SeverityMedium, classWarn},
		{c.Low, SeverityLow, classSub},
		{c.Negligible, SeverityNegligible, classSub},
		{c.Unknown, SeverityUnknown, classSub},
	}
}

// openPieces counts findings by severity, worst first.
func openPieces(counts []severityCount) []piece {
	var out []piece
	for _, s := range counts {
		if s.n > 0 {
			if len(out) > 0 {
				out[len(out)-1].text += ","
			}
			out = append(out, piece{s.class, fmt.Sprintf("%d %s", s.n, s.name)})
		}
	}
	if len(out) == 0 {
		return []piece{{classOK, nothingOpen}}
	}
	return out
}

// briefCounts adds the severities below low up, so that a row of the card has
// room for them.
func briefCounts(c Counts) []severityCount {
	all := severityCounts(c)
	const kept = 4
	return append(all[:kept:kept], severityCount{c.Negligible + c.Unknown, "other", classSub})
}

// securityRow is one line: what is open, how much of it has a fix and how old
// the last scan is.
func (c *card) securityRow(s SecuritySummary) {
	c.y += 32
	c.text("b text", cardPad, securityTitle)
	c.spans("s", cardPad+float64(len(securityTitle)+2)*charWidth, openPieces(briefCounts(s.Open)))
	note := "scanned " + ago(s.Freshness.Age)
	if s.Open.Total() > 0 {
		note = fmt.Sprintf("%d of %d fixable · %s", s.Fixable, s.Open.Total(), note)
	}
	c.right("s muted", cardWidth-cardPad, note)
}

// securitySection draws every security stat of the repository. Those about
// single findings are left out when the scans keep none.
func (c *card) securitySection(s SecuritySummary) {
	c.heading(securityTitle, "")
	c.openFields(s)
	if s.HasFindings {
		c.findingFields(s)
	}
	c.targetFields(s)
	c.scanFields(s)
}

func (c *card) openFields(s SecuritySummary) {
	c.field("Open findings", openPieces(severityCounts(s.Open))...)
	c.scanHistory(s.History)
	if s.Open.Total() == 0 {
		c.field("Fixable", piece{classMuted, noneOpen})
		return
	}
	c.field("Fixable", piece{classText, fmt.Sprintf("%d of %d (%d%%)", s.Fixable, s.Open.Total(), int(math.Round(s.FixableShare()*100)))})
}

// scanHistory draws what was open after each of the latest scans of the period.
func (c *card) scanHistory(points []OpenPoint) {
	const label = "Over scans"
	if len(points) < 2 {
		c.field(label, piece{classMuted, "needs two scans in the period"})
		return
	}
	points = points[max(0, len(points)-sparkScans):]
	totals := make([]int, len(points))
	for i, p := range points {
		totals[i] = p.Open.Total()
	}
	c.spark(label, totals, 6, fmt.Sprintf("from %d to %d open in %d scans", totals[0], totals[len(totals)-1], len(totals)))
}

func (c *card) findingFields(s SecuritySummary) {
	c.field("New and fixed", piece{classText, fmt.Sprintf("%d new, %d fixed in the period", s.New, s.Fixed)})
	c.field("Time to fix", timeToFixPiece(s.TimeToFix))
	oldest := piece{classMuted, noneOpen}
	if o := s.Oldest; o != nil {
		oldest = piece{classText, fmt.Sprintf("%s %s %s in %s, first seen %s",
			o.Finding.ID, o.Finding.Severity, o.Finding.Package, targetLabel(o.Target, o.Kind), ago(s.Freshness.Last.Add(s.Freshness.Age).Sub(o.First)))}
	}
	c.field("Oldest open", oldest)
	rows := make([]listRow, len(s.WorstPackages))
	for i, p := range s.WorstPackages {
		rows[i] = listRow{p.Package, openPieces(severityCounts(p.Counts))}
	}
	c.list("Worst packages", noneOpen, rows)
}

func timeToFixPiece(all []FixTime) piece {
	if len(all) == 0 {
		return piece{classMuted, "nothing was fixed in the period"}
	}
	parts := make([]string, len(all))
	for i, f := range all {
		parts[i] = fmt.Sprintf("%s %.1f days (%d fixed)", f.Severity, f.Days, f.Fixed)
	}
	return piece{classText, "median " + strings.Join(parts, ", ")}
}

func targetLabel(name, kind string) string { return strings.TrimSpace(name + " " + kind) }

func (c *card) targetFields(s SecuritySummary) {
	vulnerable := make([]listRow, len(s.MostVulnerable))
	for i, t := range s.MostVulnerable {
		vulnerable[i] = listRow{targetLabel(t.Name, t.Kind), openPieces(severityCounts(t.Counts))}
	}
	c.list("Most vulnerable", noneOpen, vulnerable)
	sizes := make([]listRow, len(s.Sizes))
	for i, t := range s.Sizes {
		sizes[i] = listRow{targetLabel(t.Name, t.Kind), []piece{{classText, fmt.Sprintf("%d, first %d", t.Latest, t.First)}}}
	}
	c.list("SBOM packages", "the scans tell no number of packages", sizes)
}

// scanFields are about the scans themselves. The CI runs name no images, so
// which of those that were built have a scan is not known.
func (c *card) scanFields(s SecuritySummary) {
	f := s.Freshness
	database := "database age unknown"
	if f.DBKnown {
		database = fmt.Sprintf("database %s old at that scan", age(f.DBAge))
	}
	c.field("Last scan", piece{classText, fmt.Sprintf("%s, %s, %s in the period", ago(f.Age), database, NounScan.Count(s.Scans))})
	c.field("Scan coverage", piece{classMuted, "not available, CI runs name no images"})
	c.field("With symbols", piece{classText, fmt.Sprintf("%d of %s (%d%%)",
		s.WithSymbols, NounTarget.Count(s.Targets), int(math.Round(s.SymbolShare()*100)))})
}

func ago(d time.Duration) string {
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
	case d < day:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d/day))
	}
}
