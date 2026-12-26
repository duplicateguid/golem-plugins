package stats

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"
)

const (
	day = 24 * time.Hour
	// pushPrefix begins the name of a step that pushes images, which does not
	// build them.
	pushPrefix = "Push "
)

// severities are all severities, worst first.
var severities = []string{
	SeverityCritical, SeverityHigh, SeverityMedium, SeverityLow, SeverityNegligible, SeverityUnknown,
}

// SecuritySummary is what the scans add up to.
//
// Open, Fixable, History, MostVulnerable, Freshness, Coverage, Sizes, Targets
// and WithSymbols need only the counts. The rest is not available when
// HasFindings is false, and is then left empty.
type SecuritySummary struct {
	// Scans counts the scans of the period.
	Scans int
	// HasFindings says that records keep their findings.
	HasFindings bool

	// Open is what the latest scan of each target found, and Fixable how many
	// of those have a fix.
	Open    Counts
	Fixable int
	// History is Open after each scan of the period, for a sparkline.
	History []OpenPoint
	// MostVulnerable are the targets with open findings, worst first.
	MostVulnerable []TargetRisk

	// TimeToFix has the severities of which findings were fixed in the period,
	// worst first.
	TimeToFix []FixTime
	// Oldest is the open finding first seen longest ago, or nil.
	Oldest *Lifecycle
	// New and Fixed count the findings that appeared and disappeared in the
	// period. A finding that the first scan of a target already had did not
	// appear.
	New, Fixed int
	// WorstPackages are the packages with open findings, the most first.
	WorstPackages []PackageRisk

	Freshness Freshness
	Coverage  Coverage
	// Sizes has the targets of which the number of packages is known.
	Sizes []TargetSize
	// WithSymbols of the Targets were last scanned from the scan SBOM.
	WithSymbols, Targets int
}

// FixableShare is the part of the open findings that have a fix.
func (s SecuritySummary) FixableShare() float64 { return share(s.Fixable, s.Open.Total()) }

// SymbolShare is the part of the targets that were scanned from the scan SBOM.
func (s SecuritySummary) SymbolShare() float64 { return share(s.WithSymbols, s.Targets) }

func share(n, of int) float64 {
	if of == 0 {
		return 0
	}
	return float64(n) / float64(of)
}

// OpenPoint is what was open after the scan at At.
type OpenPoint struct {
	At   time.Time
	Open Counts
}

// TargetRisk is a target and what its latest scan found.
type TargetRisk struct {
	Repo, Kind, Name string
	Counts           Counts
}

// PackageRisk is a package and the open findings it brings, over all targets.
type PackageRisk struct {
	Package string
	Counts  Counts
}

// FixTime is how long findings of a severity took to be fixed.
type FixTime struct {
	Severity string
	// Days is the median.
	Days  float64
	Fixed int
}

// Freshness is how old the latest scan is.
type Freshness struct {
	// Last is when the latest scan was made, or zero without scans.
	Last time.Time
	// Age is the time since then.
	Age time.Duration
	// DBAge is how old the vulnerability database was at that scan, and
	// DBKnown says that the record tells.
	DBAge   time.Duration
	DBKnown bool
}

// Coverage says which of the images that were built have a scan.
type Coverage struct {
	// Images counts the images built, each once per repository. It is 0 when
	// the runs name none, as CI runs do not.
	Images int
	// Missing are those without a scan, ordered by repository and name.
	Missing []Image
}

// Scanned counts the images that have a scan.
func (c Coverage) Scanned() int { return c.Images - len(c.Missing) }

// Share is the part of the images that have a scan.
func (c Coverage) Share() float64 { return share(c.Scanned(), c.Images) }

// Image is an image of a repository.
type Image struct{ Repo, Name string }

// TargetSize is the number of packages of a target in the first scan that
// tells and in the latest one.
type TargetSize struct {
	Repo, Kind, Name string
	First, Latest    int
}

// Fix is a finding that disappeared from a target.
type Fix struct {
	// Repo, Kind and Target name the target.
	Repo, Kind, Target string
	Finding            Finding
	// First is the first scan that had it, and Gone the first one without it.
	First, Gone time.Time
}

// Took is the time from the first scan with the finding to the first without.
func (f Fix) Took() time.Duration { return f.Gone.Sub(f.First) }

// SummarizeSecurity adds up the scans. The period is what is after since, or
// everything when since is zero. scans and runs are the whole history, of one
// repository or of several: what is open and what is new depend on the scans
// before the period.
func SummarizeSecurity(scans []Scan, runs []Run, since, now time.Time) SecuritySummary {
	ordered := slices.Clone(scans)
	slices.SortStableFunc(ordered, compareScans)
	s := SecuritySummary{HasFindings: HasFindings(ordered)}
	latest := s.addScans(ordered, since)
	s.addTargets(latest)
	s.Freshness = freshness(ordered, now)
	s.Coverage = Cover(ordered, runs, since, time.Time{})
	s.Sizes = Sizes(ordered)
	if s.HasFindings {
		s.addFindings(ordered, since)
	}
	return s
}

// addScans counts the scans of the period, notes what was open after each and
// returns the latest scan of each target.
func (s *SecuritySummary) addScans(ordered []Scan, since time.Time) map[targetKey]Target {
	latest := map[targetKey]Target{}
	var open Counts
	for _, scan := range ordered {
		for _, t := range scan.Targets {
			key := targetKey{scan.Repo, t.Kind, t.Name}
			open = open.plus(t.Counts).minus(latest[key].Counts)
			latest[key] = t
		}
		if scan.At.After(since) {
			s.Scans++
			s.History = append(s.History, OpenPoint{scan.At, open})
		}
	}
	s.Open = open
	return latest
}

// addTargets adds up what is known from the latest scan of each target.
func (s *SecuritySummary) addTargets(latest map[targetKey]Target) {
	s.Targets = len(latest)
	for _, key := range slices.SortedFunc(maps.Keys(latest), compareTargets) {
		t := latest[key]
		s.Fixable += t.Fixable
		if t.Symbols {
			s.WithSymbols++
		}
		if t.Counts.Total() > 0 {
			s.MostVulnerable = append(s.MostVulnerable, TargetRisk{key.repo, key.kind, key.name, t.Counts})
		}
	}
	slices.SortStableFunc(s.MostVulnerable, func(a, b TargetRisk) int { return compareCounts(a.Counts, b.Counts) })
}

// addFindings adds the stats that follow single findings.
func (s *SecuritySummary) addFindings(ordered []Scan, since time.Time) {
	lifecycles := Lifecycles(ordered)
	s.Oldest = oldestOpen(lifecycles)
	s.WorstPackages = worstPackages(lifecycles)
	s.New = countNew(ordered, lifecycles, since)
	var fixed []Fix
	for _, f := range Fixes(lifecycles) {
		if f.Gone.After(since) {
			fixed = append(fixed, f)
		}
	}
	s.Fixed = len(fixed)
	s.TimeToFix = timeToFix(fixed)
}

// plus and minus add and take away counts.
func (c Counts) plus(d Counts) Counts {
	return Counts{
		c.Critical + d.Critical, c.High + d.High, c.Medium + d.Medium,
		c.Low + d.Low, c.Negligible + d.Negligible, c.Unknown + d.Unknown,
	}
}

func (c Counts) minus(d Counts) Counts {
	return c.plus(Counts{-d.Critical, -d.High, -d.Medium, -d.Low, -d.Negligible, -d.Unknown})
}

// count adds one finding of a severity.
func (c *Counts) count(severity string) {
	switch severity {
	case SeverityCritical:
		c.Critical++
	case SeverityHigh:
		c.High++
	case SeverityMedium:
		c.Medium++
	case SeverityLow:
		c.Low++
	case SeverityNegligible:
		c.Negligible++
	default:
		c.Unknown++
	}
}

// compareCounts puts the worst first: by critical, then high, and so on.
func compareCounts(a, b Counts) int {
	return cmp.Or(
		cmp.Compare(b.Critical, a.Critical),
		cmp.Compare(b.High, a.High),
		cmp.Compare(b.Medium, a.Medium),
		cmp.Compare(b.Low, a.Low),
		cmp.Compare(b.Negligible, a.Negligible),
		cmp.Compare(b.Unknown, a.Unknown),
	)
}

func compareTargets(a, b targetKey) int {
	return cmp.Or(cmp.Compare(a.repo, b.repo), cmp.Compare(a.name, b.name), cmp.Compare(a.kind, b.kind))
}

// episode is the time a finding was in a target, seen with either Symbols
// value. Lifecycles of the two that overlap are one episode.
type episode []Lifecycle

type identity struct {
	targetKey
	findingKey
}

// episodes joins the lifecycles, which are ordered by First.
func episodes(lifecycles []Lifecycle) []episode {
	var all []episode
	// last is the index of the latest episode of a finding, and until when it
	// lasts.
	last := map[identity]int{}
	until := map[identity]time.Time{}
	for _, l := range lifecycles {
		id := identity{
			targetKey{l.Repo, l.Kind, l.Target},
			findingKey{l.Finding.ID, l.Finding.Package},
		}
		end := lastSeen(l)
		i, ok := last[id]
		if !ok || l.First.After(until[id]) {
			i = len(all)
			all = append(all, nil)
			last[id], until[id] = i, end
		}
		all[i] = append(all[i], l)
		if end.After(until[id]) {
			until[id] = end
		}
	}
	return all
}

// openEnd is later than any scan.
var openEnd = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

// lastSeen is until when a lifecycle can overlap with another one.
func lastSeen(l Lifecycle) time.Time {
	switch {
	case l.Open():
		return openEnd
	case l.Superseded:
		return l.Last
	default:
		return l.Gone
	}
}

// fix returns the episode as a fix, when the finding is gone. Its times are
// those of one lifecycle, so that they compare scans of one Symbols value.
func (e episode) fix() (Fix, bool) {
	if slices.ContainsFunc(e, Lifecycle.Open) {
		return Fix{}, false
	}
	i := slices.IndexFunc(e, func(l Lifecycle) bool { return !l.Gone.IsZero() })
	if i < 0 {
		return Fix{}, false
	}
	l := e[i]
	return Fix{l.Repo, l.Kind, l.Target, l.Finding, l.First, l.Gone}, true
}

// Fixes returns the findings that disappeared, the earliest fixed first. A
// finding that was fixed with both Symbols values is one fix, and one that came
// back and was fixed again is two. lifecycles are as Lifecycles returns them.
func Fixes(lifecycles []Lifecycle) []Fix {
	var fixes []Fix
	for _, e := range episodes(lifecycles) {
		if f, ok := e.fix(); ok {
			fixes = append(fixes, f)
		}
	}
	slices.SortStableFunc(fixes, func(a, b Fix) int { return a.Gone.Compare(b.Gone) })
	return fixes
}

// countNew counts the findings that appeared after since.
func countNew(ordered []Scan, lifecycles []Lifecycle, since time.Time) int {
	// baseline is the first scan that told the findings of a target.
	baseline := map[streamKey]time.Time{}
	for _, s := range ordered {
		for _, t := range s.Targets {
			key := streamKey{targetKey{s.Repo, t.Kind, t.Name}, t.Symbols}
			if _, ok := baseline[key]; !ok && t.FindingsKnown() {
				baseline[key] = s.At
			}
		}
	}
	n := 0
	for _, e := range episodes(lifecycles) {
		l := e[0]
		key := streamKey{targetKey{l.Repo, l.Kind, l.Target}, l.Symbols}
		if l.First.After(since) && !l.First.Equal(baseline[key]) {
			n++
		}
	}
	return n
}

func timeToFix(fixes []Fix) []FixTime {
	days := map[string][]float64{}
	for _, f := range fixes {
		severity := f.Finding.Severity
		if !slices.Contains(severities, severity) {
			severity = SeverityUnknown
		}
		days[severity] = append(days[severity], float64(f.Took())/float64(day))
	}
	var out []FixTime
	for _, severity := range severities {
		if times := days[severity]; len(times) > 0 {
			out = append(out, FixTime{severity, Median(times), len(times)})
		}
	}
	return out
}

// oldestOpen relies on lifecycles being ordered by First.
func oldestOpen(lifecycles []Lifecycle) *Lifecycle {
	i := slices.IndexFunc(lifecycles, Lifecycle.Open)
	if i < 0 {
		return nil
	}
	return &lifecycles[i]
}

func worstPackages(lifecycles []Lifecycle) []PackageRisk {
	counts := map[string]*Counts{}
	for _, l := range lifecycles {
		if !l.Open() {
			continue
		}
		if counts[l.Finding.Package] == nil {
			counts[l.Finding.Package] = &Counts{}
		}
		counts[l.Finding.Package].count(l.Finding.Severity)
	}
	out := make([]PackageRisk, 0, len(counts))
	for name, c := range counts {
		out = append(out, PackageRisk{name, *c})
	}
	slices.SortFunc(out, func(a, b PackageRisk) int {
		return cmp.Or(
			cmp.Compare(b.Counts.Total(), a.Counts.Total()),
			compareCounts(a.Counts, b.Counts),
			cmp.Compare(a.Package, b.Package),
		)
	})
	return out
}

// freshness is about the last of the scans, which are ordered oldest first.
func freshness(ordered []Scan, now time.Time) Freshness {
	if len(ordered) == 0 {
		return Freshness{}
	}
	last := ordered[len(ordered)-1]
	f := Freshness{Last: last.At, Age: now.Sub(last.At), DBKnown: !last.DB.IsZero()}
	if f.DBKnown {
		f.DBAge = last.At.Sub(last.DB)
	}
	return f
}

// Cover says which of the images built after from and not after to have a scan
// from that time. A zero to sets no end.
func Cover(scans []Scan, runs []Run, from, to time.Time) Coverage {
	in := func(t time.Time) bool { return t.After(from) && (to.IsZero() || !t.After(to)) }
	built := map[Image]bool{}
	for _, r := range runs {
		if in(r.At) {
			addBuilt(built, r)
		}
	}
	c := Coverage{Images: len(built)}
	for _, s := range scans {
		if in(s.At) {
			dropScanned(built, s)
		}
	}
	c.Missing = slices.SortedFunc(maps.Keys(built), func(a, b Image) int {
		return cmp.Or(cmp.Compare(a.Repo, b.Repo), cmp.Compare(a.Name, b.Name))
	})
	return c
}

// addBuilt adds the images that the run built.
func addBuilt(built map[Image]bool, r Run) {
	for _, s := range r.Steps {
		if strings.HasPrefix(s.Name, pushPrefix) {
			continue
		}
		for _, it := range s.Items {
			if it.Kind == KindImage && it.Result == Passed {
				built[Image{r.Repo, it.Name}] = true
			}
		}
	}
}

// dropScanned takes away the images that the scan looked at. The name of a
// target can begin with the registry of the image.
func dropScanned(built map[Image]bool, s Scan) {
	for _, t := range s.Targets {
		if t.Kind != KindImage {
			continue
		}
		maps.DeleteFunc(built, func(i Image, _ bool) bool {
			return i.Repo == s.Repo && (t.Name == i.Name || strings.HasSuffix(t.Name, "/"+i.Name))
		})
	}
}

// Sizes returns the number of packages of each target in its first scan and in
// its latest one, of those that tell. scans are ordered oldest first.
func Sizes(scans []Scan) []TargetSize {
	sizes := map[targetKey]TargetSize{}
	for _, s := range scans {
		for _, t := range s.Targets {
			if t.Packages == 0 {
				continue
			}
			key := targetKey{s.Repo, t.Kind, t.Name}
			size, ok := sizes[key]
			if !ok {
				size = TargetSize{Repo: s.Repo, Kind: t.Kind, Name: t.Name, First: t.Packages}
			}
			size.Latest = t.Packages
			sizes[key] = size
		}
	}
	out := make([]TargetSize, 0, len(sizes))
	for _, key := range slices.SortedFunc(maps.Keys(sizes), compareTargets) {
		out = append(out, sizes[key])
	}
	return out
}
