package stats

import (
	"slices"
	"sort"
	"sync"
	"time"
)

// When an achievement was earned is saved nowhere. It is worked out from the
// records that the achievement is rated from: it is the time of the earliest
// record from which it has been held, at its tier or a higher one, through the
// last record. An achievement that was lost and earned again is therefore dated
// by the latest time it was earned.
//
// Two ways find that record without rating every beginning of the history:
//   - Most achievements are never lost, so a binary search finds it.
//   - Those that can be lost are tracked one record at a time, from what the
//     records before it added up to.

// history is the records of a repository in the order they were made.
type history struct {
	runs  []Run
	scans []Scan
	// runsIn[k] is how many of the first k records are runs.
	runsIn []int
	// findings adds up the findings after each scan, once, when first asked.
	findings func() []findingTotals
}

// newHistory puts runs and scans, each oldest first, in one order. A run and a
// scan of the same time come in that order.
func newHistory(runs []Run, scans []Scan) history {
	h := history{runs: runs, scans: scans, runsIn: make([]int, 1, len(runs)+len(scans)+1)}
	for r, s := 0, 0; r < len(runs) || s < len(scans); {
		if s == len(scans) || r < len(runs) && !runs[r].At.After(scans[s].At) {
			r++
		} else {
			s++
		}
		h.runsIn = append(h.runsIn, r)
	}
	h.findings = sync.OnceValue(func() []findingTotals { return totalFindings(scans) })
	return h
}

// size is the number of records.
func (h history) size() int { return len(h.runsIn) - 1 }

// first returns the first k records.
func (h history) first(k int) ([]Run, []Scan) {
	r := h.runsIn[k]
	return h.runs[:r], h.scans[:k-r]
}

// record returns record k, counted from 1. It is a run or a scan, and the other
// one is nil.
func (h history) record(k int) (*Run, *Scan) {
	r := h.runsIn[k]
	if r > h.runsIn[k-1] {
		return &h.runs[r-1], nil
	}
	return nil, &h.scans[k-r-1]
}

// at is the time of record k.
func (h history) at(k int) time.Time {
	r, s := h.record(k)
	if r != nil {
		return r.At.UTC()
	}
	return s.At.UTC()
}

// dateAchievements sets when each earned achievement of all was earned. runs and
// scans are what all was rated from. With perRepo each repository is followed by
// itself, and an achievement is dated by the first of those that hold it.
func dateAchievements(all []Achievement, runs []Run, scans []Scan, loc *time.Location, perRepo bool) []Achievement {
	scans = slices.Clone(scans)
	slices.SortStableFunc(scans, compareScans)
	whole := []history{newHistory(runs, scans)}
	repos := whole
	if perRepo {
		repos = repoHistories(runs, scans)
	}
	rate := raters(loc)
	for i, a := range all {
		if !a.Earned() {
			continue
		}
		of := repos
		// Polyglot is about all repositories together.
		if a.ID == IDPolyglot {
			of = whole
		}
		for _, h := range of {
			all[i].EarnedAt = earlier(all[i].EarnedAt, h.heldSince(a, rate, loc))
		}
	}
	return all
}

// repoHistories is the history of each repository.
func repoHistories(runs []Run, scans []Scan) []history {
	ofRuns, ofScans := map[string][]Run{}, map[string][]Scan{}
	repos := map[string]bool{}
	for _, r := range runs {
		ofRuns[r.Repo] = append(ofRuns[r.Repo], r)
		repos[r.Repo] = true
	}
	for _, s := range scans {
		ofScans[s.Repo] = append(ofScans[s.Repo], s)
		repos[s.Repo] = true
	}
	out := make([]history, 0, len(repos))
	for repo := range repos {
		out = append(out, newHistory(ofRuns[repo], ofScans[repo]))
	}
	return out
}

// earlier is the earlier of two times, of those that are known.
func earlier(a, b time.Time) time.Time {
	if a.IsZero() || !b.IsZero() && b.Before(a) {
		return b
	}
	return a
}

// holdsAt reports whether a is earned at the tier of that rank or a higher one.
func holdsAt(a Achievement, rank int) bool { return a.Earned() && a.tierRank() >= rank }

// heldSince is since when the records have held a, or zero when they do not.
func (h history) heldSince(a Achievement, rate map[string]rater, loc *time.Location) time.Time {
	rank := a.tierRank()
	if track, ok := trackers(h, loc)[a.ID]; ok {
		return h.tracked(track(rank))
	}
	// It is never lost: once true, this stays true.
	first := 1 + sort.Search(h.size(), func(i int) bool { return holdsAt(rate[a.ID](h.first(i+1)), rank) })
	if first > h.size() {
		return time.Time{}
	}
	return h.at(first)
}

// rater rates one achievement from the records of a repository.
type rater func(runs []Run, scans []Scan) Achievement

func ofRuns(rate func([]Run) Achievement) rater {
	return func(runs []Run, _ []Scan) Achievement { return rate(runs) }
}

func ofScans(rate func([]Scan) Achievement) rater {
	return func(_ []Run, scans []Scan) Achievement { return rate(scans) }
}

// raters rate the achievements that are not tracked.
func raters(loc *time.Location) map[string]rater {
	return map[string]rater{
		IDTenInARow:   ofRuns(tenInARowAchievement),
		IDQuickFix:    ofRuns(quickFixAchievement),
		IDGolemKeeper: ofRuns(golemKeeperAchievement),
		IDFirstTry:    ofRuns(firstTryAchievement),
		IDFlakeHunter: ofRuns(flakeHunterAchievement),
		IDNightOwl:    ofRuns(func(r []Run) Achievement { return nightOwlAchievement(r, loc) }),
		IDEarlyBird:   ofRuns(func(r []Run) Achievement { return earlyBirdAchievement(r, loc) }),
		IDDailyDriver: ofRuns(func(r []Run) Achievement { return dailyDriverAchievement(r, loc) }),
		IDFullHouse:   ofRuns(fullHouseAchievement),
		IDComeback:    ofRuns(comebackAchievement),
		IDUpToDate:    ofRuns(upToDateAchievement),
		IDPolyglot:    ofRuns(func(r []Run) Achievement { return polyglotAchievement(len(ByRepo(r))) }),

		IDCleanSweep:  ofScans(cleanSweepAchievement),
		IDCleanStreak: ofScans(func(s []Scan) Achievement { return cleanStreakAchievement(s, loc) }),
		IDWatchful:    func(r []Run, s []Scan) Achievement { return watchfulAchievement(s, r, loc) },
		IDFreshEyes:   ofScans(freshEyesAchievement),
	}
}
