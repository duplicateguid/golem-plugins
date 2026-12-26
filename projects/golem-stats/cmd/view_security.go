package cmd

import (
	"fmt"
	"math"
	"strings"

	"udit.ca/golem-stats/internal/palette"
	"udit.ca/golem-stats/internal/stats"
)

const (
	noScans     = "No security scans saved yet. Run gol validate security (gol 1.18.0 or newer saves them)."
	noneOpen    = "none open"
	sparkPoints = 40
)

// targetName names a target of a repository for people.
type targetName func(repo, target, kind string) string

// securitySection draws every security stat. scans and runs are the whole
// history, of one repository or, with all, of every one. days is the length of
// the period, or 0 when it covers everything.
func (v *view) securitySection(scans []stats.Scan, runs []stats.Run, days int, all bool) {
	v.heading("Security")
	if len(scans) == 0 {
		v.line(v.paint(palette.Muted, noScans))
		return
	}
	s := stats.SummarizeSecurity(scans, runs, since(v.now, days), v.now)
	name := func(repo, target, kind string) string {
		if all {
			target = v.repoName(repo) + " " + target
		}
		return strings.TrimSpace(target + " " + kind)
	}
	v.openFields(s)
	if s.HasFindings {
		v.findingFields(s, name)
	} else {
		v.field("Single findings", v.paint(palette.Muted,
			"not available, the scans keep none: time to fix, oldest, new, fixed, packages"))
	}
	v.targetFields(s, name)
	v.scanFields(s)
}

func (v *view) openFields(s stats.SecuritySummary) {
	v.field("Open findings", v.openFindings(s.Open))
	v.scanHistory(s.History)
	if s.Open.Total() == 0 {
		v.field("Fixable", v.paint(palette.Muted, noneOpen))
		return
	}
	v.field("Fixable", fmt.Sprintf("%d of %d (%d%%)", s.Fixable, s.Open.Total(), int(math.Round(s.FixableShare()*100))))
}

// scanHistory draws what was open after each of the latest scans of the period.
func (v *view) scanHistory(points []stats.OpenPoint) {
	if len(points) < 2 {
		v.field("Over scans", v.paint(palette.Muted, "needs two scans in the period"))
		return
	}
	points = points[max(0, len(points)-sparkPoints):]
	totals := make([]int, len(points))
	for i, p := range points {
		totals[i] = p.Open.Total()
	}
	span := fmt.Sprintf("  from %d to %d open in %d scans", totals[0], totals[len(totals)-1], len(totals))
	v.field("Over scans", v.paint(palette.Info, sparkline(totals))+v.paint(palette.Muted, span))
}

func (v *view) findingFields(s stats.SecuritySummary, name targetName) {
	v.field("New and fixed", fmt.Sprintf("%d new, %d fixed in the period", s.New, s.Fixed))
	v.field("Time to fix", v.timeToFix(s.TimeToFix))
	oldest := v.paint(palette.Muted, noneOpen)
	if o := s.Oldest; o != nil {
		oldest = fmt.Sprintf("%s %s %s in %s, first seen %s",
			o.Finding.ID, o.Finding.Severity, o.Finding.Package, name(o.Repo, o.Target, o.Kind), v.ago(o.First))
	}
	v.field("Oldest open", oldest)
	rows := make([]string, len(s.WorstPackages))
	for i, p := range s.WorstPackages {
		rows[i] = padRight(p.Package, workColumnWidth) + "  " + v.openFindings(p.Counts)
	}
	v.list("Worst packages", noneOpen, rows)
}

func (v *view) timeToFix(all []stats.FixTime) string {
	if len(all) == 0 {
		return v.paint(palette.Muted, "nothing was fixed in the period")
	}
	parts := make([]string, len(all))
	for i, f := range all {
		parts[i] = fmt.Sprintf("%s %.1f days (%d fixed)", f.Severity, f.Days, f.Fixed)
	}
	return "median " + strings.Join(parts, ", ")
}

// list draws a stat with a row for each thing, or says that there is none.
func (v *view) list(label, none string, rows []string) {
	if len(rows) == 0 {
		v.field(label, v.paint(palette.Muted, none))
		return
	}
	v.field(label, "")
	for _, row := range rows[:min(listLength, len(rows))] {
		v.line("  " + row)
	}
	if n := len(rows) - listLength; n > 0 {
		v.line(v.paint(palette.Muted, fmt.Sprintf("  and %d more", n)))
	}
}

func (v *view) targetFields(s stats.SecuritySummary, name targetName) {
	vulnerable := make([]string, len(s.MostVulnerable))
	for i, t := range s.MostVulnerable {
		vulnerable[i] = padRight(name(t.Repo, t.Name, t.Kind), workColumnWidth) + "  " + v.openFindings(t.Counts)
	}
	v.list("Most vulnerable", noneOpen, vulnerable)
	sizes := make([]string, len(s.Sizes))
	for i, t := range s.Sizes {
		sizes[i] = fmt.Sprintf("%s  %d, first %d", padRight(name(t.Repo, t.Name, t.Kind), workColumnWidth), t.Latest, t.First)
	}
	v.list("SBOM packages", "the scans tell no number of packages", sizes)
}

// scanFields are about the scans themselves.
func (v *view) scanFields(s stats.SecuritySummary) {
	f := s.Freshness
	database := "database age unknown"
	if f.DBKnown {
		database = fmt.Sprintf("database %s old at that scan", age(f.DBAge))
	}
	v.field("Last scan", fmt.Sprintf("%s, %s, %s in the period", v.ago(f.Last), database, stats.NounScan.Count(s.Scans)))
	v.field("Scan coverage", v.coverage(s.Coverage))
	v.field("With symbols", fmt.Sprintf("%d of %s (%d%%)",
		s.WithSymbols, stats.NounTarget.Count(s.Targets), int(math.Round(s.SymbolShare()*100))))
}

func (v *view) coverage(c stats.Coverage) string {
	if c.Images == 0 {
		return v.paint(palette.Muted, "not available, the runs of the period name no images")
	}
	have := "have"
	if c.Images == 1 {
		have = "has"
	}
	value := fmt.Sprintf("%d of %s built %s a scan (%d%%)",
		c.Scanned(), stats.NounImage.Count(c.Images), have, int(c.Share()*100))
	if len(c.Missing) > 0 {
		names := make([]string, len(c.Missing))
		for i, m := range c.Missing {
			names[i] = m.Name
		}
		value += ", missing " + listed(names)
	}
	return value
}

// openFindings counts findings by severity, worst first.
func (v *view) openFindings(c stats.Counts) string {
	if c.Total() == 0 {
		return v.paint(palette.Success, "nothing open")
	}
	var parts []string
	for _, s := range []struct {
		n    int
		name string
		role palette.Role
	}{
		{c.Critical, stats.SeverityCritical, palette.Danger},
		{c.High, stats.SeverityHigh, palette.Danger},
		{c.Medium, stats.SeverityMedium, palette.Update},
		{c.Low, stats.SeverityLow, palette.SubText},
		{c.Negligible, stats.SeverityNegligible, palette.SubText},
		{c.Unknown, stats.SeverityUnknown, palette.SubText},
	} {
		if s.n > 0 {
			parts = append(parts, v.paint(s.role, fmt.Sprintf("%d %s", s.n, s.name)))
		}
	}
	return strings.Join(parts, ", ")
}
