package stats

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Groups of achievements.
const (
	GroupRuns     = "runs"
	GroupSecurity = "security"
)

// Tiers of an achievement whose goal scales, lowest first.
const (
	TierBronze = "bronze"
	TierSilver = "silver"
	TierGold   = "gold"
)

// Ids of the run achievements. A released id never changes.
const (
	IDTenInARow      = "ten-in-a-row"
	IDQuickFix       = "quick-fix"
	IDSpringCleaning = "spring-cleaning"
	IDGolemKeeper    = "golem-keeper"
	IDFirstTry       = "first-try"
	IDUnderAMinute   = "under-a-minute"
	IDFlakeHunter    = "flake-hunter"
	IDNightOwl       = "night-owl"
	IDEarlyBird      = "early-bird"
	IDDailyDriver    = "daily-driver"
	IDFullHouse      = "full-house"
	IDComeback       = "comeback"
	IDUpToDate       = "up-to-date"
	IDPolyglot       = "polyglot"
)

const (
	quickFix = 2 * time.Minute
	// cleaningRuns is how many runs at each end of the history are compared.
	cleaningRuns  = 10
	firstTryGoal  = 10
	minuteBuild   = 60.0
	minuteRuns    = 10
	flakeGoal     = 50
	owlEnd        = 4
	birdEnd       = 6
	dailyGoal     = 30
	comebackFails = 5
	polyglotGoal  = 5
	// almost is the most progress of something that is not earned.
	almost = 0.99

	bestFormat = "best %d"

	buildVerb  = "build"
	testVerb   = "test"
	deployVerb = "deploy"
)

var (
	streakGoals   = []float64{10, 50, 100}
	keeperGoals   = []float64{500, 2000, 5000}
	cleaningGoals = []float64{0.25, 0.5}
	houseVerbs    = []string{buildVerb, testVerb, deployVerb}
)

// Achievement is something to be a little proud of.
type Achievement struct {
	// ID never changes once released.
	ID, Name, About string
	// Group is GroupRuns or GroupSecurity.
	Group string
	// Tiers are the tiers there are to reach, lowest first. It is empty for an
	// achievement without tiers.
	Tiers []string
	// Tier is the highest tier reached, or empty before the first.
	Tier string
	// Progress runs from 0 to 1, towards the next tier. It is 1 when there is
	// nothing left to reach.
	Progress float64
	// Now tells how far the achievement has come.
	Now string
}

// Earned reports whether the goal, or the first tier, was reached.
func (a Achievement) Earned() bool { return a.Tier != "" || a.Progress >= 1 }

// tierRank is 0 before the first tier, 1 for the first and so on.
func (a Achievement) tierRank() int { return slices.Index(a.Tiers, a.Tier) + 1 }

// tiered rates value against the goals of the tiers, lowest first, of which
// there are at most three.
func (a Achievement) tiered(value float64, goals ...float64) Achievement {
	a.Tiers = []string{TierBronze, TierSilver, TierGold}[:len(goals)]
	for i, goal := range goals {
		if value < goal {
			a.Progress = value / goal
			return a
		}
		a.Tier = a.Tiers[i]
	}
	a.Progress = 1
	return a
}

// counted rates a count that has one goal.
func (a Achievement) counted(n, goal int) Achievement {
	a.Progress = ratio(n, goal)
	return a
}

func runAchievement(id, name, about string) Achievement {
	return Achievement{ID: id, Name: name, About: about, Group: GroupRuns}
}

// Achievements rates the whole history of one repository, oldest run first.
// Times of day and days are those of loc. The order of the list never changes.
func Achievements(runs []Run, loc *time.Location) []Achievement {
	return []Achievement{
		tenInARowAchievement(runs),
		quickFixAchievement(runs),
		springCleaningAchievement(runs),
		golemKeeperAchievement(runs),
		firstTryAchievement(runs),
		underAMinuteAchievement(runs),
		flakeHunterAchievement(runs),
		hourAchievement(runAchievement(IDNightOwl, "Night owl", "a run between midnight and 4am"), runs, loc, 0, owlEnd),
		hourAchievement(runAchievement(IDEarlyBird, "Early bird", "a run between 4am and 6am"), runs, loc, owlEnd, birdEnd),
		dailyDriverAchievement(runs, loc),
		fullHouseAchievement(runs),
		comebackAchievement(runs),
		upToDateAchievement(runs),
	}
}

// AllAchievements rates the runs of every repository, oldest run first. Each
// achievement is the best that one repository has, and those that need more
// than one repository come last.
func AllAchievements(runs []Run, loc *time.Location) []Achievement {
	groups := ByRepo(runs)
	if len(groups) == 0 {
		return append(Achievements(nil, loc), polyglotAchievement(0))
	}
	best := Achievements(groups[0], loc)
	for _, g := range groups[1:] {
		keepFurthest(best, Achievements(g, loc))
	}
	return append(best, polyglotAchievement(len(groups)))
}

// keepFurthest replaces each achievement of best with the one of next, which is
// in the same order, when that one has come further.
func keepFurthest(best, next []Achievement) {
	for i, a := range next {
		if further(a, best[i]) {
			best[i] = a
		}
	}
}

// further reports whether a has come further than b.
func further(a, b Achievement) bool {
	if a.tierRank() != b.tierRank() {
		return a.tierRank() > b.tierRank()
	}
	return a.Progress > b.Progress
}

func ratio(n, goal int) float64 { return min(1, float64(n)/float64(goal)) }

func tenInARowAchievement(runs []Run) Achievement {
	streak := longestStreak(runs)
	a := runAchievement(IDTenInARow, "Ten in a row", "ten passing runs without a failure")
	a.Now = fmt.Sprintf(bestFormat, streak)
	return a.tiered(float64(streak), streakGoals...)
}

func quickFixAchievement(runs []Run) Achievement {
	a := runAchievement(IDQuickFix, "Quick fix", "back to passing within 2 minutes")
	if fixed := fastestFix(runs); fixed > 0 {
		a.Progress = min(1, quickFix.Seconds()/fixed.Seconds())
		a.Now = "fastest " + FormatSeconds(fixed.Seconds())
	}
	return a
}

func springCleaningAchievement(runs []Run) Achievement {
	saved := timeSaved(OfCommand(runs, mainCommand(runs)))
	a := runAchievement(IDSpringCleaning, "Spring cleaning", "cut your typical run by a quarter")
	a.Now = fmt.Sprintf("%d%%", int(math.Round(saved*100)))
	return a.tiered(saved, cleaningGoals...)
}

func golemKeeperAchievement(runs []Run) Achievement {
	a := runAchievement(IDGolemKeeper, "Golem keeper", "500 runs in one repository")
	a.Now = fmt.Sprint(len(runs))
	return a.tiered(float64(len(runs)), keeperGoals...)
}

// countsAsBuild reports whether a run is a build. A CI run, which is saved as a
// whole, counts as one.
func countsAsBuild(r Run) bool {
	return r.Command == buildVerb || r.Command == ciCommand || strings.HasPrefix(r.Command, buildVerb+" ")
}

func firstTryAchievement(runs []Run) Achievement {
	row := bestCommitRow(runs)
	a := runAchievement(IDFirstTry, "First try", "first build passes, 10 commits")
	a.Now = fmt.Sprintf(bestFormat, row)
	return a.counted(row, firstTryGoal)
}

// bestCommitRow is the most commits in a row of which the first build passed.
// A stopped build tells nothing.
func bestCommitRow(runs []Run) int {
	seen := map[string]bool{}
	best, now := 0, 0
	for _, r := range runs {
		if r.Commit == "" || r.Result == Stopped || !countsAsBuild(r) || seen[r.Commit] {
			continue
		}
		seen[r.Commit] = true
		if r.Result != Passed {
			now = 0
			continue
		}
		now++
		best = max(best, now)
	}
	return best
}

// underAMinuteAchievement looks at the latest passing runs of the build command
// that ran most often.
func underAMinuteAchievement(runs []Run) Achievement {
	a := runAchievement(IDUnderAMinute, "Under a minute", "typical build below a minute")
	builds := slices.DeleteFunc(slices.Clone(runs), func(r Run) bool { return !countsAsBuild(r) || r.Result != Passed })
	builds = OfCommand(builds, mainCommand(builds))
	builds = builds[max(0, len(builds)-minuteRuns):]
	if len(builds) == 0 {
		return a
	}
	took := typical(builds)
	a.Now = "typical " + FormatSeconds(took)
	if took < minuteBuild {
		return a.counted(len(builds), minuteRuns)
	}
	a.Progress = min(almost, minuteBuild/took) * ratio(len(builds), minuteRuns)
	return a
}

// huntKey is one piece of work: an item, or a step without items.
type huntKey struct{ step, kind, name string }

type hunted struct {
	// failedOn are the commits the work failed on.
	failedOn map[string]bool
	flaky    bool
	// row counts the passes without a failure since the work proved flaky.
	row int
}

func (h *hunted) add(commit, result string) {
	switch result {
	case Failed:
		h.row = 0
		if commit != "" {
			h.failedOn[commit] = true
		}
	case Passed:
		if h.flaky {
			h.row++
		} else {
			h.flaky = h.failedOn[commit]
		}
	}
}

func flakeHunterAchievement(runs []Run) Achievement {
	row := huntedRow(runs)
	a := runAchievement(IDFlakeHunter, "Flake hunter", "a flaky item passes 50 times")
	a.Now = fmt.Sprintf(bestFormat, row)
	return a.counted(row, flakeGoal)
}

// huntedRow is the most passes in a row of work that was flaky: it failed and
// then passed on the same commit.
func huntedRow(runs []Run) int {
	all := map[huntKey]*hunted{}
	best := 0
	add := func(key huntKey, commit, result string) {
		h := all[key]
		if h == nil {
			h = &hunted{failedOn: map[string]bool{}}
			all[key] = h
		}
		h.add(commit, result)
		best = max(best, h.row)
	}
	for _, r := range runs {
		for _, s := range r.Steps {
			if len(s.Items) == 0 {
				add(huntKey{step: s.Name}, r.Commit, s.Result)
			}
			for _, it := range s.Items {
				add(huntKey{step: s.Name, kind: it.Kind, name: it.Name}, r.Commit, it.Result)
			}
		}
	}
	return best
}

// hourAchievement is earned by a run that started from the hour from up to, but
// not including, the hour to.
func hourAchievement(a Achievement, runs []Run, loc *time.Location, from, to int) Achievement {
	if slices.ContainsFunc(runs, func(r Run) bool {
		hour := r.At.In(loc).Hour()
		return hour >= from && hour < to
	}) {
		a.Progress = 1
	}
	return a
}

func dailyDriverAchievement(runs []Run, loc *time.Location) Achievement {
	row := runDayRow(runs, loc)
	a := runAchievement(IDDailyDriver, "Daily driver", "runs on 30 days in a row")
	a.Now = fmt.Sprintf(bestFormat, row)
	return a.counted(row, dailyGoal)
}

// dayOf is midnight UTC of the date of t in loc, so that every day has 24
// hours.
func dayOf(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// runDayRow is the most days in a row with a run.
func runDayRow(runs []Run, loc *time.Location) int {
	days := make([]time.Time, 0, len(runs))
	for _, r := range runs {
		days = append(days, dayOf(r.At, loc))
	}
	slices.SortFunc(days, time.Time.Compare)
	days = slices.CompactFunc(days, time.Time.Equal)
	best, now := 0, 0
	for i, day := range days {
		if i == 0 || day.Sub(days[i-1]) != 24*time.Hour {
			now = 0
		}
		now++
		best = max(best, now)
	}
	return best
}

func fullHouseAchievement(runs []Run) Achievement {
	passed := map[string]map[string]bool{}
	most := 0
	for _, r := range runs {
		verb, _, _ := strings.Cut(r.Command, " ")
		if r.Commit == "" || r.Result != Passed || !slices.Contains(houseVerbs, verb) {
			continue
		}
		if passed[r.Commit] == nil {
			passed[r.Commit] = map[string]bool{}
		}
		passed[r.Commit][verb] = true
		most = max(most, len(passed[r.Commit]))
	}
	a := runAchievement(IDFullHouse, "Full house", "build, test, deploy on one commit")
	a.Now = fmt.Sprintf("best %d of %d", most, len(houseVerbs))
	return a.counted(most, len(houseVerbs))
}

// comebackAchievement is earned by a pass after failures of the same command.
// The pass is the last of the steps towards it.
func comebackAchievement(runs []Run) Achievement {
	fails := map[string]int{}
	most, back := 0, false
	for _, r := range runs {
		switch r.Result {
		case Failed:
			fails[r.Command]++
			most = max(most, fails[r.Command])
		case Passed:
			back = back || fails[r.Command] >= comebackFails
			fails[r.Command] = 0
		}
	}
	a := runAchievement(IDComeback, "Comeback", "a pass after five failures in a row")
	a.Now = plural(most, "failure", "failures") + " in a row"
	if back {
		a.Progress = 1
		return a
	}
	return a.counted(min(most, comebackFails), comebackFails+1)
}

// upToDateAchievement is earned by a run on a gol version other than the first
// one in the history, which shows that gol was upgraded.
func upToDateAchievement(runs []Run) Achievement {
	a := runAchievement(IDUpToDate, "Up to date", "upgrade gol and run with it")
	first := ""
	for _, r := range runs {
		if r.Gol == "" {
			continue
		}
		if first == "" {
			first = r.Gol
		}
		a.Now = "on " + printable(r.Gol)
		if r.Gol != first {
			a.Progress = 1
		}
	}
	return a
}

func polyglotAchievement(repos int) Achievement {
	a := runAchievement(IDPolyglot, "Polyglot", "runs in five repositories")
	a.Now = plural(repos, "repository", "repositories")
	return a.counted(repos, polyglotGoal)
}

// printable drops what a terminal would not show as text from a saved string:
// control and other unprintable characters.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r == utf8.RuneError || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
}

// plural is n with the noun that goes with it.
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// longestStreak counts passing runs in a row. A stopped run changes nothing.
func longestStreak(runs []Run) int {
	best, now := 0, 0
	for _, r := range runs {
		switch r.Result {
		case Passed:
			now++
			best = max(best, now)
		case Failed:
			now = 0
		}
	}
	return best
}

// fastestFix is the shortest time from the end of a failed run to the end of a
// passing run of the same command, or 0 when nothing was fixed.
func fastestFix(runs []Run) time.Duration {
	failedAt := map[string]time.Time{}
	var best time.Duration
	for _, r := range runs {
		end := r.At.Add(time.Duration(r.Seconds * float64(time.Second)))
		switch r.Result {
		case Failed:
			failedAt[r.Command] = end
		case Passed:
			since, ok := failedAt[r.Command]
			delete(failedAt, r.Command)
			if took := end.Sub(since); ok && took > 0 && (best == 0 || took < best) {
				best = took
			}
		}
	}
	return best
}

// timeSaved is by which part the last runs are faster than the first ones.
func timeSaved(runs []Run) float64 {
	if len(runs) < 2*cleaningRuns {
		return 0
	}
	before, after := typical(runs[:cleaningRuns]), typical(runs[len(runs)-cleaningRuns:])
	if before <= 0 || after <= 0 {
		return 0
	}
	return max(0, 1-after/before)
}
