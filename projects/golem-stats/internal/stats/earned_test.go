package stats

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

const (
	repoA = "h/a"
	repoB = "h/b"
)

// hourly is a time counted in hours from the start of 2026.
func hourly(hour int) time.Time { return onDay(1).Add(time.Duration(hour) * time.Hour) }

func runIn(repo string, hour int, command, result string, seconds float64) Run {
	return Run{Repo: repo, At: hourly(hour), Command: command, Result: result, Seconds: seconds}
}

// passing is n passing tests of a repository, one an hour from the hour from.
func passing(repo string, from, n int) []Run {
	out := make([]Run, n)
	for i := range out {
		out[i] = runIn(repo, from+i, testVerb, Passed, 1)
	}
	return out
}

// tenBuilds is ten passing builds that take seconds, one an hour.
func tenBuilds(from int, seconds float64) []Run {
	out := make([]Run, 10)
	for i := range out {
		out[i] = runIn(repoA, from+i, buildVerb, Passed, seconds)
	}
	return out
}

func scanIn(repo string, hour int, targets ...Target) Scan {
	return Scan{Schema: ScanSchema, Repo: repo, At: hourly(hour), Targets: targets}
}

func sized(packages int) Target { return Target{Name: "web", Kind: KindImage, Packages: packages} }

// imageBuild is a build of one image.
func imageBuild(hour int, name string) Run {
	r := runIn(repoA, hour, buildVerb, Passed, 1)
	r.Steps = []Step{image("Build", name, Passed, 1)}
	return r
}

func imageScan(hour int, name string) Scan {
	return scanIn(repoA, hour, Target{Name: name, Kind: KindImage})
}

// earnedCase is a history and when one achievement was earned in it.
type earnedCase struct {
	name  string
	runs  []Run
	scans []Scan
	all   bool
	id    string
	// hour is when it was earned, or -1 for no date.
	hour int
	tier string
}

// scansAt is a scan of the web image at each of the hours, with the Symbols value
// and the findings of the same position.
func scansAt(hours []int, symbols []bool, findings ...[]Finding) []Scan {
	out := make([]Scan, len(hours))
	for i, h := range hours {
		out[i] = scanIn(repoA, h, imageTarget("web", symbols[i], findings[i]...))
	}
	return out
}

func earnedCases() []earnedCase {
	week := 7 * 24
	fix := Finding{ID: "F", Package: "p", Severity: SeverityCritical, Fixed: "2"}
	unfixed := Finding{ID: "F", Package: "p", Severity: SeverityCritical}
	return []earnedCase{
		{name: "no records", id: IDTenInARow, hour: -1},
		{name: "a record that tells no time", runs: []Run{{Repo: repoA, Command: testVerb, Result: Passed}},
			id: IDNightOwl, hour: -1},
		{name: "not earned", runs: passing(repoA, 0, 9), id: IDTenInARow, hour: -1},
		{name: "on the first record", runs: passing(repoA, 1, 1), id: IDNightOwl, hour: 1},
		{name: "on the record that reaches it", runs: passing(repoA, 0, 12), id: IDTenInARow, hour: 9, tier: TierBronze},
		{name: "a tier raised later", runs: passing(repoA, 0, 60), id: IDTenInARow, hour: 49, tier: TierSilver},
		{name: "kept after a failure",
			runs: append(passing(repoA, 0, 10), runIn(repoA, 20, testVerb, Failed, 1)),
			id:   IDTenInARow, hour: 9, tier: TierBronze},
		{name: "lost and earned again",
			runs: slices.Concat(tenBuilds(0, 10), tenBuilds(10, 100), tenBuilds(20, 10)),
			// Half of the latest ten being fast puts the median below a minute.
			id: IDUnderAMinute, hour: 24},
		{name: "lost for good", runs: slices.Concat(tenBuilds(0, 10), tenBuilds(10, 100)), id: IDUnderAMinute, hour: -1},
		{name: "faster, lost and faster again",
			runs: slices.Concat(tenBuilds(0, 100), tenBuilds(10, 10), tenBuilds(20, 100), tenBuilds(30, 10)),
			id:   IDSpringCleaning, hour: 35, tier: TierSilver},
		{name: "packages cut, grown and cut again",
			scans: []Scan{scanIn(repoA, 1, sized(100)), scanIn(repoA, 2, sized(50)),
				scanIn(repoA, 3, sized(100)), scanIn(repoA, 4, sized(60)), scanIn(repoA, 5, sized(40))},
			id: IDDiet, hour: 4},
		{name: "a week uncovered and covered again",
			runs:  []Run{imageBuild(1, "web"), imageBuild(3, "api")},
			scans: []Scan{imageScan(2, "web"), imageScan(4, "api")},
			id:    IDFullyCovered, hour: 4},
		{name: "the 500th run", runs: passing(repoA, 0, 510), id: IDGolemKeeper, hour: 499, tier: TierBronze},
		{name: "the 30th day in a row", runs: everyDay(31), id: IDDailyDriver, hour: 29 * 24},
		{name: "the 50th pass of flaky work", runs: flakyPasses(60), id: IDFlakeHunter, hour: 51},
		{name: "the 30th day of scans since a critical",
			scans: append([]Scan{scanIn(repoA, 0, imageTarget("web", true, critical))}, dailyScans(31)...),
			id:    IDCleanStreak, hour: 30 * 24},
		{name: "a finding fixed within a day",
			scans: []Scan{scanIn(repoA, 1, imageTarget("web", true, critical)), scanIn(repoA, 2, imageTarget("web", true))},
			id:    IDPatchTuesday, hour: 2},
		{name: "a finding fixed in one repository", all: true,
			scans: []Scan{
				scanIn(repoB, 1, imageTarget("web", true, critical)), scanIn(repoA, 2, imageTarget("web", true, critical)),
				scanIn(repoA, 3, imageTarget("web", true)), scanIn(repoB, 100, imageTarget("web", true)),
			},
			id: IDPatchTuesday, hour: 3},
		{name: "scans without runs",
			scans: []Scan{scanIn(repoA, 5, imageTarget("web", true, critical)), scanIn(repoA, 6, imageTarget("web", true))},
			id:    IDCleanSweep, hour: 6},
		{name: "a fix that is found again when the scan goes back",
			// Fixed with symbols, seen without them, then with them again, and
			// gone once more.
			scans: scansAt([]int{1, 2, 3, 4, 5, 6},
				[]bool{false, true, true, false, true, false},
				[]Finding{fix}, []Finding{fix}, nil, []Finding{fix}, []Finding{fix}, nil),
			id: IDPatchTuesday, hour: 5},
		{name: "a fix that makes earlier scans overdue",
			// Scans a week apart are never overdue until the fix appears.
			scans: scansAt([]int{0, 2 * week, 3 * week, 4 * week, 5 * week, 6 * week, 7 * week, 8 * week, 9 * week, 10 * week, 11 * week},
				[]bool{true, true, true, true, true, true, true, true, true, true, true},
				[]Finding{unfixed}, []Finding{unfixed}, []Finding{unfixed}, []Finding{unfixed}, []Finding{unfixed},
				[]Finding{fix}, nil, nil, nil, nil, nil),
			id: IDZeroDayZero, hour: 11 * week},
		{name: "a row in the first week is kept",
			scans: scansAt([]int{0, 1, 2, 3, 4, 3 * week},
				[]bool{true, true, true, true, true, true},
				[]Finding{unfixed}, []Finding{unfixed}, []Finding{unfixed}, []Finding{unfixed}, []Finding{unfixed},
				[]Finding{fix}),
			id: IDZeroDayZero, hour: 4},
		{name: "the first repository to hold it", all: true,
			runs: append(passing(repoB, 0, 12), passing(repoA, 100, 12)...),
			id:   IDTenInARow, hour: 9, tier: TierBronze},
		{name: "only repositories at the best tier", all: true,
			runs: append(passing(repoB, 0, 12), passing(repoA, 100, 50)...),
			id:   IDTenInARow, hour: 149, tier: TierSilver},
		{name: "a repository that lost it does not count", all: true,
			scans: []Scan{
				scanIn(repoA, 1, sized(100)), scanIn(repoA, 2, sized(50)), scanIn(repoA, 3, sized(100)),
				scanIn(repoB, 4, sized(100)), scanIn(repoB, 5, sized(50)),
			},
			id: IDDiet, hour: 5},
		{name: "the fifth repository", all: true,
			runs: slices.Concat(passing("h/1", 0, 2), passing("h/2", 2, 1), passing("h/3", 3, 1),
				passing("h/4", 4, 1), passing("h/5", 7, 1), passing("h/6", 8, 1)),
			id: IDPolyglot, hour: 7},
	}
}

// check compares the date and tier of the achievement with those of the case.
func (c earnedCase) check(t *testing.T) {
	t.Helper()
	slices.SortStableFunc(c.runs, compareRuns)
	all := CollectAchievements(c.runs, c.scans, time.UTC, c.all)
	i := slices.IndexFunc(all, func(a Achievement) bool { return a.ID == c.id })
	if i < 0 {
		if c.hour >= 0 {
			t.Fatalf("no %s", c.id)
		}
		return
	}
	var want time.Time
	if c.hour >= 0 {
		want = hourly(c.hour)
	}
	if got := all[i]; !got.EarnedAt.Equal(want) || got.Tier != c.tier {
		t.Errorf("earned at %v, tier %q, want %v, %q", got.EarnedAt, got.Tier, want, c.tier)
	}
}

func compareRuns(a, b Run) int { return a.At.Compare(b.At) }

func TestEarnedAt(t *testing.T) {
	for _, c := range earnedCases() {
		t.Run(c.name, c.check)
	}
}

// A finding that comes and goes at one instant took no time to fix, which
// neither earns Patch Tuesday nor undoes it: the rating after every scan and the
// date agree that it has been held since the first quick fix.
func TestPatchTuesdayOfAFindingGoneAfterNoTime(t *testing.T) {
	with := func(id string) Target {
		return imageTarget("web", true, Finding{ID: id, Package: "p", Severity: SeverityCritical})
	}
	clean := imageTarget("web", true)
	scans := []Scan{
		scanIn(repoA, 0, with("A")), scanIn(repoA, 2, clean),
		scanIn(repoA, 4, with("B")), scanIn(repoA, 4, clean),
		scanIn(repoA, 6, with("C")), scanIn(repoA, 8, clean),
	}
	for n := 2; n <= len(scans); n++ {
		all := CollectAchievements(nil, scans[:n], time.UTC, false)
		a := all[slices.IndexFunc(all, func(a Achievement) bool { return a.ID == IDPatchTuesday })]
		if !a.Earned() || !a.EarnedAt.Equal(hourly(2)) || a.Now != "fastest 2h 00m" {
			t.Errorf("after %d scans: earned %v at %v, %q", n, a.Earned(), a.EarnedAt, a.Now)
		}
	}
}

func TestEarnedAtIsUTC(t *testing.T) {
	runs := passing(repoA, 1, 1)
	runs[0].At = runs[0].At.In(time.FixedZone("", 3600))
	for _, a := range CollectAchievements(runs, nil, time.UTC, false) {
		if a.ID == IDNightOwl && a.EarnedAt.Location() != time.UTC {
			t.Errorf("earned at %v", a.EarnedAt)
		}
	}
}

// Scans are given in any order to the achievements, so the dates must not
// depend on it.
func TestEarnedAtOfUnorderedScans(t *testing.T) {
	scans := []Scan{scanIn(repoA, 6, imageTarget("web", true)), scanIn(repoA, 5, imageTarget("web", true, critical))}
	for _, a := range CollectAchievements(nil, scans, time.UTC, false) {
		if a.ID == IDCleanSweep && !a.EarnedAt.Equal(hourly(6)) {
			t.Errorf("earned at %v", a.EarnedAt)
		}
	}
}

func TestEveryAchievementCanBeDated(t *testing.T) {
	rate, track := raters(time.UTC), trackers(history{}, time.UTC)
	for _, a := range Catalogue() {
		_, rated := rate[a.ID]
		_, tracked := track[a.ID]
		if rated == tracked {
			t.Errorf("%s: rated %v, tracked %v", a.ID, rated, tracked)
		}
	}
}

// everyDay is one passing test on each of n days.
func everyDay(n int) []Run {
	out := make([]Run, n)
	for i := range out {
		out[i] = runIn(repoA, i*24, testVerb, Passed, 1)
	}
	return out
}

// dailyScans is a clean scan on each of the n days after the first.
func dailyScans(n int) []Scan {
	out := make([]Scan, n)
	for i := range out {
		out[i] = scanIn(repoA, (i+1)*24, imageTarget("web", true))
	}
	return out
}

// flakyPasses is a test of one commit that fails and then passes, and n more
// passes, one an hour.
func flakyPasses(n int) []Run {
	out := append([]Run{runIn(repoA, 0, testVerb, Failed, 1)}, passing(repoA, 1, n)...)
	for i := range out {
		out[i].Commit, out[i].Steps = commit, []Step{{Name: "Test", Result: out[i].Result}}
	}
	return out
}

// generator makes histories in which achievements are earned and lost often.
type generator struct{ *rand.Rand }

func (g generator) pick(of ...string) string { return of[g.IntN(len(of))] }

func (g generator) run(repo string, at time.Time, seconds float64) Run {
	result := g.pick(Passed, Passed, Passed, Passed, Passed, Failed, Stopped)
	r := Run{
		Repo: repo, At: at, Command: g.pick("build", "build", "build", "test", "deploy", "build go"), Result: result,
		Seconds: seconds * (0.5 + g.Float64()), Commit: fmt.Sprint(g.IntN(30)), Gol: g.pick("1.0.0", "1.0.0", "1.1.0"),
	}
	if g.IntN(2) == 0 {
		r.Steps = []Step{image("Build", g.pick("web", "api", "job"), result, 1)}
	}
	return r
}

func (g generator) scan(repo string, at time.Time, symbols bool) Scan {
	s := Scan{Schema: ScanSchema, Repo: repo, At: at}
	if g.IntN(5) > 0 {
		s.DB = at.Add(-time.Duration(g.IntN(80)) * time.Hour)
	}
	for _, name := range []string{"web", "api", "job"}[:1+g.IntN(3)] {
		count := g.IntN(5)
		findings := make([]Finding, 0, count)
		for range count {
			f := Finding{ID: fmt.Sprint(g.IntN(8)), Package: "p",
				Severity: g.pick(SeverityCritical, SeverityHigh, SeverityLow, SeverityLow)}
			if g.IntN(6) == 0 {
				f.Fixed = "2"
			}
			findings = append(findings, f)
		}
		target := imageTarget(name, symbols != (g.IntN(10) == 0), findings...)
		if g.IntN(12) == 0 {
			target.Findings = nil
		}
		target.Packages = 50 + g.IntN(60)
		s.Targets = append(s.Targets, target)
	}
	return s
}

// history has records hours apart, of which the run times drift so that the
// typical build goes above and below a minute. Some are of the same time as the
// one before, and the first few may tell no time.
func (g generator) history(records, gap int, repos ...string) (runs []Run, scans []Scan) {
	at, seconds, symbols := onDay(1), 40.0, true
	untimed := g.IntN(4)
	for i := range records {
		if g.IntN(8) > 0 {
			at = at.Add(time.Duration(1+g.IntN(gap)) * time.Hour)
		}
		if g.IntN(20) == 0 {
			seconds = []float64{10, 40, 100, 200}[g.IntN(4)]
		}
		if g.IntN(15) == 0 {
			symbols = !symbols
		}
		told := at
		if i < untimed {
			told = time.Time{}
		}
		repo := repos[g.IntN(len(repos))]
		if g.IntN(3) == 0 {
			scans = append(scans, g.scan(repo, told, symbols))
			continue
		}
		runs = append(runs, g.run(repo, told, seconds))
	}
	return runs, scans
}

// slowDate is the date as it is defined, from every beginning of the history.
func slowDate(h history, a Achievement, rate rater) (since time.Time, again bool) {
	held, before := false, false
	for k := 1; k <= h.size(); k++ {
		now := holdsAt(rate(h.first(k)), a.tierRank())
		if now && !held {
			since, again = h.at(k), before
			before = true
		}
		held = now
	}
	if !held {
		return time.Time{}, false
	}
	return since, again
}

// earliestDate is the earliest slowDate among the histories that hold the
// achievement, and whether one of those had lost it before.
func earliestDate(of []history, a Achievement, rate rater) (since time.Time, again bool) {
	for _, h := range of {
		date, lost := slowDate(h, a, rate)
		since, again = earlier(since, date), again || lost
	}
	return since, again
}

func allRaters(loc *time.Location) map[string]rater {
	rate := raters(loc)
	rate[IDSpringCleaning] = ofRuns(springCleaningAchievement)
	rate[IDUnderAMinute] = ofRuns(underAMinuteAchievement)
	rate[IDDiet] = ofScans(dietAchievement)
	rate[IDFullyCovered] = func(r []Run, s []Scan) Achievement { return fullyCoveredAchievement(s, r, loc) }
	rate[IDPatchTuesday] = ofScans(func(s []Scan) Achievement { return patchTuesdayAchievement(Fixes(Lifecycles(s))) })
	rate[IDZeroDayZero] = ofScans(func(s []Scan) Achievement { return zeroDayZeroAchievement(s, Lifecycles(s)) })
	rate[IDExterminator] = ofScans(func(s []Scan) Achievement { return exterminatorAchievement(len(Fixes(Lifecycles(s)))) })
	return rate
}

// comparison is a generated history of which every date is checked.
type comparison struct {
	runs  []Run
	scans []Scan
	loc   *time.Location
	// repos are those the records are of.
	repos []string
}

// generated makes the history of a seed: of one repository or of several, and by
// the clock of one of a few time zones.
func generated(seed uint64) comparison {
	g := generator{rand.New(rand.NewPCG(seed, 1))}
	zones := []*time.Location{time.UTC, time.FixedZone("east", 5*3600+45*60), time.FixedZone("west", -8*3600)}
	repos := [][]string{{repoA}, {repoA, repoB}, {repoA, repoB, "h/c", "h/d", "h/e"}}[seed/3%3]
	// Far apart records make findings overdue, close ones fill a week. Rating
	// every beginning grows with the square of the records, so several
	// repositories have only somewhat more of them than one.
	runs, scans := g.history(min(len(repos), 2)*(120+g.IntN(200)), []int{4, 30, 90}[seed%3], repos...)
	slices.SortStableFunc(runs, compareRuns)
	slices.SortStableFunc(scans, compareScans)
	return comparison{runs, scans, zones[seed/9%3], repos}
}

// all says that each repository is followed by itself.
func (c comparison) all() bool { return len(c.repos) > 1 }

// histories are those that the achievement is dated from: one of each
// repository, but for Polyglot, which is about all of them together.
func (c comparison) histories(id string) []history {
	if id == IDPolyglot {
		return []history{newHistory(c.runs, c.scans)}
	}
	out := make([]history, len(c.repos))
	for i, repo := range c.repos {
		out[i] = newHistory(
			slices.DeleteFunc(slices.Clone(c.runs), func(r Run) bool { return r.Repo != repo }),
			slices.DeleteFunc(slices.Clone(c.scans), func(s Scan) bool { return s.Repo != repo }))
	}
	return out
}

// check compares every date with the one from every beginning, and counts what
// was earned and earned again.
func (c comparison) check(t *testing.T, seed uint64, earned, again map[string]int) {
	t.Helper()
	rate := allRaters(c.loc)
	for _, a := range CollectAchievements(c.runs, c.scans, c.loc, c.all()) {
		if !a.Earned() {
			continue
		}
		want, lost := earliestDate(c.histories(a.ID), a, rate[a.ID])
		if !a.EarnedAt.Equal(want) {
			t.Errorf("seed %d: %s %s earned at %v, want %v", seed, a.ID, a.Tier, a.EarnedAt, want)
		}
		earned[a.ID]++
		if lost {
			again[a.ID]++
		}
	}
}

// The dates that are found quickly are those that rating every beginning of the
// history gives.
func TestEarnedAtAgainstEveryBeginning(t *testing.T) {
	const seeds = 81
	earned, again := map[string]int{}, map[string]int{}
	for seed := range uint64(seeds) {
		generated(seed).check(t, seed, earned, again)
	}
	for _, a := range Catalogue() {
		t.Logf("%s: earned in %d, earned again in %d", a.ID, earned[a.ID], again[a.ID])
	}
	// Those that can be lost were, and were earned again.
	for id := range trackers(history{}, time.UTC) {
		if again[id] == 0 {
			t.Errorf("%s was never lost and earned again", id)
		}
	}
}

// bigImage keeps most of its findings from scan to scan.
type bigImage struct {
	name     string
	findings []Finding
	next     int
}

// change replaces a few findings and publishes a fix now and then.
func (i *bigImage) change(g generator) {
	for range g.IntN(4) {
		i.next++
		i.findings[g.IntN(len(i.findings))] = Finding{ID: fmt.Sprint(i.next), Package: "p",
			Severity: g.pick(SeverityCritical, SeverityHigh, SeverityLow, SeverityLow)}
	}
	if g.IntN(10) == 0 {
		i.findings = slices.Clone(i.findings)
		i.findings[g.IntN(len(i.findings))].Fixed = "2"
	}
}

// bigHistory is of one repository, with builds and daily scans of three images
// with 100 findings each. Now and then an image is scanned the other way.
func bigHistory() ([]Run, []Scan) {
	const runs, scans, findings = 5000, 1000, 100
	g := generator{rand.New(rand.NewPCG(1, 2))}
	ran, scanned := make([]Run, runs), make([]Scan, scans)
	for i := range ran {
		ran[i] = g.run(repoA, hourly(i*5), 60)
		ran[i].Result = g.pick(Passed, Passed, Passed, Passed, Failed)
	}
	images := []*bigImage{{name: "web"}, {name: "api"}, {name: "job"}}
	for _, image := range images {
		image.findings = make([]Finding, findings)
		for range findings * 4 {
			image.change(g)
		}
	}
	for i := range scanned {
		scanned[i] = Scan{Schema: ScanSchema, Repo: repoA, At: hourly(i * 24), DB: hourly(i * 24)}
		for _, image := range images {
			image.change(g)
			target := imageTarget(image.name, g.IntN(100) > 0, image.findings...)
			target.Packages = 50 + g.IntN(60)
			scanned[i].Targets = append(scanned[i].Targets, target)
		}
	}
	return ran, scanned
}

// Dating stays far from rating every beginning, which takes hours here. The
// bound leaves room for a slow machine and the race detector.
func TestEarnedAtIsQuick(t *testing.T) {
	const bound = 30 * time.Second
	runs, scans := bigHistory()
	for _, all := range []bool{false, true} {
		start := time.Now()
		CollectAchievements(runs, scans, time.UTC, all)
		if took := time.Since(start); took > bound {
			t.Errorf("all %v took %v", all, took)
		}
	}
}

// flapping is a daily scan of one target whose findings are all there at every
// second scan. They have no symbols, except at the first scan when that is
// switched says, so that what was found then stays unresolved for good.
func flapping(scans, findings int, switched bool) []Scan {
	found := make([]Finding, findings)
	for i := range found {
		found[i] = Finding{ID: fmt.Sprint(i), Package: "p", Severity: SeverityCritical, Fixed: "2"}
	}
	out := make([]Scan, scans)
	for i := range out {
		var there []Finding
		if i%2 == 0 {
			there = found
		}
		out[i] = scanIn(repoA, i*24, imageTarget("web", switched && i == 0, there...))
	}
	return out
}

// Findings that vanish and return do not make dating slow. It takes a few times
// as long as rating alone, however fast the machine is.
func TestEarnedAtIsQuickWhenFindingsFlap(t *testing.T) {
	const factor = 20
	tests := []struct {
		name     string
		switched bool
	}{
		{name: "findings that vanish and return"},
		{name: "after the way of scanning changed", switched: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scans := flapping(1000, 100, tt.switched)
			start := time.Now()
			SecurityAchievements(scans, nil, time.UTC)
			rating := time.Since(start)
			start = time.Now()
			CollectAchievements(nil, scans, time.UTC, false)
			dated := time.Since(start)
			t.Logf("rating %v, with dates %v", rating, dated)
			if dated > factor*rating {
				t.Errorf("with dates took %v, over %d times the %v of rating", dated, factor, rating)
			}
		})
	}
}

func BenchmarkCollectAchievementsFlapping(b *testing.B) {
	scans := flapping(1000, 100, false)
	for b.Loop() {
		CollectAchievements(nil, scans, time.UTC, false)
	}
}

func BenchmarkCollectAchievements(b *testing.B) {
	runs, scans := bigHistory()
	for b.Loop() {
		CollectAchievements(runs, scans, time.UTC, false)
	}
}

func BenchmarkRatingWithoutDates(b *testing.B) {
	runs, scans := bigHistory()
	for b.Loop() {
		_ = append(Achievements(runs, time.UTC), SecurityAchievements(scans, runs, time.UTC)...)
	}
}
