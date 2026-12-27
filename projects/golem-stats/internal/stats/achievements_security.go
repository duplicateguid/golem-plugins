package stats

import (
	"fmt"
	"math"
	"slices"
	"time"
)

// Ids of the security achievements. A released id never changes.
const (
	IDCleanSweep   = "clean-sweep"
	IDCleanStreak  = "clean-streak"
	IDPatchTuesday = "patch-tuesday"
	IDZeroDayZero  = "zero-day-zero"
	IDExterminator = "exterminator"
	IDDiet         = "diet"
	IDWatchful     = "watchful"
	IDFullyCovered = "fully-covered"
	IDFreshEyes    = "fresh-eyes"
)

const (
	cleanStreakGoal = 30
	patchWithin     = day
	zeroDayOpen     = 7 * day
	zeroDayGoal     = 5
	dietCut         = 0.25
	watchfulGoal    = 30
	freshGoal       = 20
	freshDB         = 3 * day
	daysPerWeek     = 7
)

var exterminatorGoals = []float64{100, 500, 1000}

// CollectAchievements rates the run and the security achievements, in that
// order, which never changes. runs and scans are the whole history, oldest
// first, of one repository, or of every repository when all is set. The earned
// ones are dated, as EarnedAt describes.
func CollectAchievements(runs []Run, scans []Scan, loc *time.Location, all bool) []Achievement {
	return dateAchievements(rateAchievements(runs, scans, loc, all), runs, scans, loc, all)
}

// rateAchievements is CollectAchievements without the dates.
func rateAchievements(runs []Run, scans []Scan, loc *time.Location, all bool) []Achievement {
	if all {
		return append(AllAchievements(runs, loc), AllSecurityAchievements(scans, runs, loc)...)
	}
	return append(Achievements(runs, loc), SecurityAchievements(scans, runs, loc)...)
}

// Catalogue returns every achievement there is, with nothing reached, in the
// order in which CollectAchievements lists them.
func Catalogue() []Achievement {
	return append(AllAchievements(nil, time.UTC), securityAchievements(nil, nil, time.UTC, true)...)
}

// SecurityAchievements rates the scans and runs of one repository. Days are
// those of loc. Those about single findings are left out when no record has
// findings.
func SecurityAchievements(scans []Scan, runs []Run, loc *time.Location) []Achievement {
	return securityAchievements(scans, runs, loc, HasFindings(scans))
}

// AllSecurityAchievements rates every repository by itself, and each
// achievement is the best that one of them has. Those about single findings are
// there when a record of any repository has findings.
func AllSecurityAchievements(scans []Scan, runs []Run, loc *time.Location) []Achievement {
	withFindings := HasFindings(scans)
	repos := make([]string, 0, len(scans))
	for _, s := range scans {
		repos = append(repos, s.Repo)
	}
	slices.Sort(repos)
	// A repository without scans has come nowhere.
	best := securityAchievements(nil, nil, loc, withFindings)
	for _, repo := range slices.Compact(repos) {
		ofRepo := securityAchievements(
			slices.DeleteFunc(slices.Clone(scans), func(s Scan) bool { return s.Repo != repo }),
			slices.DeleteFunc(slices.Clone(runs), func(r Run) bool { return r.Repo != repo }),
			loc, withFindings)
		keepFurthest(best, ofRepo)
	}
	return best
}

func securityAchievements(scans []Scan, runs []Run, loc *time.Location, withFindings bool) []Achievement {
	ordered := slices.Clone(scans)
	slices.SortStableFunc(ordered, compareScans)
	out := []Achievement{cleanSweepAchievement(ordered), cleanStreakAchievement(ordered, loc)}
	if withFindings {
		lifecycles := Lifecycles(ordered)
		fixes := Fixes(lifecycles)
		out = append(out,
			patchTuesdayAchievement(fixes),
			zeroDayZeroAchievement(ordered, lifecycles),
			exterminatorAchievement(len(fixes)),
		)
	}
	return append(out,
		dietAchievement(ordered),
		watchfulAchievement(ordered, runs, loc),
		fullyCoveredAchievement(ordered, runs, loc),
		freshEyesAchievement(ordered),
	)
}

func securityAchievement(id, name, about string) Achievement {
	return Achievement{ID: id, Name: name, About: about, Group: GroupSecurity}
}

// openCounts adds up what a scan found over its targets.
func openCounts(s Scan) Counts {
	var c Counts
	for _, t := range s.Targets {
		c = c.plus(t.Counts)
	}
	return c
}

// cleanSweepAchievement is earned once nothing critical or high is open, which
// the latest scan of every target tells, as the security section counts it. One
// clean scan does not earn it while another target still has one open.
func cleanSweepAchievement(scans []Scan) Achievement {
	a := securityAchievement(IDCleanSweep, "Clean sweep", "no critical or high open")
	latest := map[targetKey]Counts{}
	for _, s := range scans {
		for _, t := range s.Targets {
			latest[targetKey{s.Repo, t.Kind, t.Name}] = t.Counts
		}
		bad := 0
		for _, c := range latest {
			bad += c.Critical + c.High
		}
		a.Now = fmt.Sprintf("%d critical or high open", bad)
		if bad == 0 {
			a.Progress = 1
		}
	}
	return a
}

// cleanStreakAchievement counts the days with a scan, without a scan that found
// a critical in between.
func cleanStreakAchievement(scans []Scan, loc *time.Location) Achievement {
	days := map[time.Time]bool{}
	best := 0
	for _, s := range scans {
		if openCounts(s).Critical > 0 {
			clear(days)
			continue
		}
		days[dayOf(s.At, loc)] = true
		best = max(best, len(days))
	}
	a := securityAchievement(IDCleanStreak, "Clean streak", "30 days of scans with no critical")
	a.Now = fmt.Sprintf(bestFormat, best)
	return a.counted(best, cleanStreakGoal)
}

func patchTuesdayAchievement(fixes []Fix) Achievement {
	a := securityAchievement(IDPatchTuesday, "Patch Tuesday", "a critical gone within 24 hours")
	var fastest time.Duration
	for _, f := range fixes {
		// A fix that took no time tells nothing, and must not look like none yet.
		if f.Finding.Severity == SeverityCritical && f.Took() > 0 && (fastest == 0 || f.Took() < fastest) {
			fastest = f.Took()
		}
	}
	if fastest > 0 {
		a.Progress = min(1, patchWithin.Seconds()/fastest.Seconds())
		a.Now = "fastest " + FormatSeconds(fastest.Seconds())
	}
	return a
}

// zeroDayZeroAchievement counts the scans in a row at which no finding with a
// fix had been there for more than a week. A scan that does not tell the
// findings of all its targets changes nothing.
func zeroDayZeroAchievement(scans []Scan, lifecycles []Lifecycle) Achievement {
	overdue := overdueScans(lifecycles)
	best, row := 0, 0
	for _, s := range scans {
		if !findingsKnown(s) {
			continue
		}
		row++
		if slices.ContainsFunc(s.Targets, func(t Target) bool { return overdue.has(s, t) }) {
			row = 0
		}
		best = max(best, row)
	}
	return zeroDayZeroRow(best)
}

// zeroDayZeroRow rates the most scans in a row without an overdue fix.
func zeroDayZeroRow(best int) Achievement {
	a := securityAchievement(IDZeroDayZero, "Zero-day zero", "no fix waits over 7 days, 5 scans")
	a.Now = fmt.Sprintf(bestFormat, best)
	return a.counted(best, zeroDayGoal)
}

// findingsKnown reports whether the scan tells the findings of all its targets.
func findingsKnown(s Scan) bool {
	return !slices.ContainsFunc(s.Targets, func(t Target) bool { return !t.FindingsKnown() })
}

type span struct{ from, to time.Time }

// has reports whether at is after the start of the span and not after its end.
func (p span) has(at time.Time) bool { return at.After(p.from) && !at.After(p.to) }

// overdue has, for each target, when it had a finding with a fix that was by
// then older than zeroDayOpen.
type overdue map[targetKey][]span

func (o overdue) has(s Scan, t Target) bool {
	return slices.ContainsFunc(o[targetKey{s.Repo, t.Kind, t.Name}], func(p span) bool { return p.has(s.At) })
}

// overdueScans counts the age of a finding from the first scan that had it with
// either Symbols value.
func overdueScans(lifecycles []Lifecycle) overdue {
	out := overdue{}
	for _, e := range episodes(lifecycles) {
		from := e[0].First.Add(zeroDayOpen)
		for _, l := range e {
			if l.Finding.Fixed != "" && l.Last.After(from) {
				key := targetKey{l.Repo, l.Kind, l.Target}
				out[key] = append(out[key], span{from, l.Last})
			}
		}
	}
	return out
}

// exterminatorAchievement is about how many findings were fixed.
func exterminatorAchievement(fixed int) Achievement {
	a := securityAchievement(IDExterminator, "Exterminator", "100 findings fixed")
	a.Now = fmt.Sprint(fixed)
	return a.tiered(float64(fixed), exterminatorGoals...)
}

// dietAchievement is about the target that lost the largest part of its
// packages.
func dietAchievement(scans []Scan) Achievement {
	cut := 0.0
	for _, s := range Sizes(scans) {
		cut = max(cut, 1-float64(s.Latest)/float64(s.First))
	}
	a := securityAchievement(IDDiet, "Diet", "cut a target's packages by a quarter")
	a.Now = fmt.Sprintf("%d%%", int(math.Round(cut*100)))
	a.Progress = min(1, cut/dietCut)
	return a
}

// watchfulAchievement counts the days with a build that also had a scan, in a
// row of days with a build.
func watchfulAchievement(scans []Scan, runs []Run, loc *time.Location) Achievement {
	scanned := map[time.Time]bool{}
	for _, s := range scans {
		scanned[dayOf(s.At, loc)] = true
	}
	var built []time.Time
	for _, r := range runs {
		if countsAsBuild(r) {
			built = append(built, dayOf(r.At, loc))
		}
	}
	slices.SortFunc(built, time.Time.Compare)
	best, row := 0, 0
	for _, d := range slices.CompactFunc(built, time.Time.Equal) {
		row++
		if !scanned[d] {
			row = 0
		}
		best = max(best, row)
	}
	a := securityAchievement(IDWatchful, "Watchful", "a scan on 30 build days in a row")
	a.Now = fmt.Sprintf(bestFormat, best)
	return a.counted(best, watchfulGoal)
}

// fullyCoveredAchievement looks at every week, from Monday, for one in which
// each image that was built also has a scan. Runs that name no image, as CI
// runs do not, earn nothing.
func fullyCoveredAchievement(scans []Scan, runs []Run, loc *time.Location) Achievement {
	weeks := map[time.Time]bool{}
	for _, r := range runs {
		weeks[weekOf(r.At, loc)] = true
	}
	var best Coverage
	for start := range weeks {
		// Cover takes what is after from and not after to.
		from := start.Add(-time.Nanosecond)
		c := Cover(scans, runs, from, start.AddDate(0, 0, daysPerWeek).Add(-time.Nanosecond))
		if better(c, best) {
			best = c
		}
	}
	a := securityAchievement(IDFullyCovered, "Fully covered", "a week's images all scanned")
	a.Now = fmt.Sprintf("best %d of %s", best.Scanned(), NounImage.Count(best.Images))
	a.Progress = best.Share()
	return a
}

// better orders weeks by the share of images scanned, then by their number, so
// that the choice does not depend on the order of the weeks.
func better(a, b Coverage) bool {
	if a.Share() != b.Share() {
		return a.Share() > b.Share()
	}
	return a.Images > b.Images
}

// weekOf is the start of the Monday of the week of t in loc.
func weekOf(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	since := (int(t.In(loc).Weekday()) + daysPerWeek - int(time.Monday)) % daysPerWeek
	return time.Date(y, m, d-since, 0, 0, 0, 0, loc)
}

// freshEyesAchievement counts the scans in a row with a database that was at
// most three days old.
func freshEyesAchievement(scans []Scan) Achievement {
	best, row := 0, 0
	for _, s := range scans {
		row++
		if s.DB.IsZero() || s.At.Sub(s.DB) > freshDB {
			row = 0
		}
		best = max(best, row)
	}
	a := securityAchievement(IDFreshEyes, "Fresh eyes", "20 scans, database 3 days old at most")
	a.Now = fmt.Sprintf(bestFormat, best)
	return a.counted(best, freshGoal)
}
