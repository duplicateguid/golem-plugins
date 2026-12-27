package stats

import (
	"slices"
	"time"
)

// The achievements that can be lost are tracked through the history. Each is
// rated as for the report, from only what decides it.

// tracker takes the records of a repository one at a time, in order, and
// reports whether the achievement is held after each one. A record is a run or a
// scan, and the other one is nil.
type tracker func(r *Run, s *Scan) bool

// trackers make the tracker of the achievement at the tier of a rank, for the
// records of h.
func trackers(h history, loc *time.Location) map[string]func(rank int) tracker {
	return map[string]func(rank int) tracker{
		IDSpringCleaning: trackSpringCleaning,
		IDUnderAMinute:   trackUnderAMinute,
		IDDiet:           trackDiet,
		IDPatchTuesday:   trackFindings(h, findingTotals.patchTuesday),
		IDZeroDayZero:    trackFindings(h, findingTotals.zeroDayZero),
		IDExterminator:   trackFindings(h, findingTotals.exterminator),
		IDFullyCovered:   func(rank int) tracker { return trackFullyCovered(rank, loc) },
	}
}

// tracked is the time of the record from which the tracker reports the
// achievement as held through the last one, or zero when it does not at the end.
func (h history) tracked(holds tracker) time.Time {
	var since time.Time
	held := false
	for k := 1; k <= h.size(); k++ {
		now := holds(h.record(k))
		if now && !held {
			since = h.at(k)
		}
		held = now
	}
	if !held {
		return time.Time{}
	}
	return since
}

// trackSpringCleaning keeps the runs of each command that ended by themselves.
func trackSpringCleaning(rank int) tracker {
	count := map[string]int{}
	ended := map[string][]Run{}
	held := false
	return func(r *Run, _ *Scan) bool {
		if r == nil {
			return held
		}
		count[r.Command]++
		if r.Result != Stopped {
			ended[r.Command] = append(ended[r.Command], *r)
		}
		held = holdsAt(springCleaningAchievement(bothEnds(ended[mostOften(count)], cleaningRuns)), rank)
		return held
	}
}

// bothEnds keeps the first and the last n runs, which are all that the time
// saved is worked out from.
func bothEnds(runs []Run, n int) []Run {
	if len(runs) <= 2*n {
		return runs
	}
	return append(slices.Clone(runs[:n]), runs[len(runs)-n:]...)
}

// trackUnderAMinute keeps the latest passing builds of each command.
func trackUnderAMinute(rank int) tracker {
	count := map[string]int{}
	latest := map[string][]Run{}
	held := false
	return func(r *Run, _ *Scan) bool {
		if r == nil || !countsAsBuild(*r) || r.Result != Passed {
			return held
		}
		count[r.Command]++
		builds := append(latest[r.Command], *r)
		latest[r.Command] = builds[max(0, len(builds)-minuteRuns):]
		held = holdsAt(underAMinuteAchievement(latest[mostOften(count)]), rank)
		return held
	}
}

// trackDiet compares each scan of a target with its first one.
func trackDiet(rank int) tracker {
	first := map[targetKey]Target{}
	cut := map[targetKey]bool{}
	return func(_ *Run, s *Scan) bool {
		if s == nil {
			return len(cut) > 0
		}
		for _, t := range s.Targets {
			if t.Packages == 0 {
				continue
			}
			key := targetKey{s.Repo, t.Kind, t.Name}
			if _, ok := first[key]; !ok {
				first[key] = t
			}
			pair := []Scan{{Repo: s.Repo, Targets: []Target{first[key]}}, {Repo: s.Repo, Targets: []Target{t}}}
			setIf(cut, key, holdsAt(dietAchievement(pair), rank))
		}
		return len(cut) > 0
	}
}

// coveredWeek is what decides how much of one week is covered: the runs that built an
// image that none before had built, and the scans.
type coveredWeek struct {
	built map[Image]bool
	runs  []Run
	scans []Scan
}

// trackFullyCovered rates a week again when a record changes it.
func trackFullyCovered(rank int, loc *time.Location) tracker {
	weeks := map[time.Time]*coveredWeek{}
	full := map[time.Time]bool{}
	weekAt := func(t time.Time) (time.Time, *coveredWeek) {
		start := weekOf(t, loc)
		if weeks[start] == nil {
			weeks[start] = &coveredWeek{built: map[Image]bool{}}
		}
		return start, weeks[start]
	}
	rate := func(start time.Time, w *coveredWeek) {
		setIf(full, start, holdsAt(fullyCoveredAchievement(w.scans, w.runs, loc), rank))
	}
	return func(r *Run, s *Scan) bool {
		if s != nil {
			start, w := weekAt(s.At)
			w.scans = append(w.scans, *s)
			rate(start, w)
			return len(full) > 0
		}
		start, w := weekAt(r.At)
		before := len(w.built)
		addBuilt(w.built, *r)
		if len(w.built) > before {
			w.runs = append(w.runs, *r)
			rate(start, w)
		}
		return len(full) > 0
	}
}

// setIf keeps key in the set only while in is true.
func setIf[K comparable](set map[K]bool, key K, in bool) {
	if in {
		set[key] = true
		return
	}
	delete(set, key)
}
