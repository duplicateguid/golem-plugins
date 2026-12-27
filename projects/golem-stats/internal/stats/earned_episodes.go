package stats

import (
	"slices"
	"sort"
	"time"
)

// What a finding adds is kept one episode at a time, as episodes joins its
// lifecycles. A lifecycle that is gone never changes again, and one that is not
// gone covers at least up to the last scan that had it. So episodes only grow and
// join, and a scan works out again only those of the lifecycles that are not
// gone, however many episodes there were before.

// trackedEpisode is one episode of a finding.
type trackedEpisode struct {
	// first and until are what its lifecycles cover for good.
	first, until time.Time
	// gone is the index of the first of its lifecycles that is gone, or -1, and
	// fast says that the fix of that one earns Patch Tuesday.
	gone int
	fast bool
	// fixedTo is the last scan that had one of those that are gone with a fix.
	fixedTo time.Time
	// adds is what the totals have of the episode.
	adds addition
}

// addition is what one episode adds to the totals.
type addition struct {
	fixed, fast bool
	overdue     span
}

// with is the episode that e and o make, which the totals have as they had e.
// o does not start before e: scans are taken in the order of their times.
func (e trackedEpisode) with(o trackedEpisode) trackedEpisode {
	e.until, e.fixedTo = later(e.until, o.until), later(e.fixedTo, o.fixedTo)
	if o.gone >= 0 && (e.gone < 0 || o.gone < e.gone) {
		e.gone, e.fast = o.gone, o.fast
	}
	return e
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// episodeAt is the index of the first episode that reaches at, which is the one
// of a lifecycle that was first seen then.
func (t *trackedFinding) episodeAt(at time.Time) int {
	return sort.Search(len(t.episodes), func(i int) bool { return !t.episodes[i].until.Before(at) })
}

// grow takes into the episodes of a finding what its lifecycle i now covers for
// good.
func (f *findingState) grow(target targetKey, finding *trackedFinding, i int) {
	l := f.lifecycles.all[i]
	e := trackedEpisode{first: l.First, until: l.Last, gone: -1}
	if !l.Gone.IsZero() {
		e.until, e.gone = l.Gone, i
		e.fast = patchTuesdayAchievement([]Fix{{Finding: l.Finding, First: l.First, Gone: l.Gone}}).Earned()
		if l.Finding.Fixed != "" {
			e.fixedTo, finding.goneFix = l.Last, true
		}
	}
	f.join(target, finding, e)
}

// join puts e among the episodes of a finding, as one with those that it
// overlaps.
func (f *findingState) join(target targetKey, finding *trackedFinding, e trackedEpisode) {
	i := finding.episodeAt(e.first)
	j := i
	for j < len(finding.episodes) && !finding.episodes[j].first.After(e.until) {
		j++
	}
	if i < j {
		e = finding.episodes[i].with(e)
		for k := i + 1; k < j; k++ {
			e = e.with(finding.episodes[k])
			f.set(target, finding, k, addition{})
		}
	}
	finding.episodes = slices.Replace(finding.episodes, i, j, e)
}

// addition is what the episode adds, with those of the live lifecycles that are
// part of it. It is not fixed while one of them is open.
func (f *findingState) addition(target targetKey, e trackedEpisode, live []int) addition {
	open, to := false, e.fixedTo
	for _, i := range live {
		l := f.lifecycles.all[i]
		if l.First.Before(e.first) || l.First.After(e.until) {
			continue
		}
		open = open || f.isOpen(target, l)
		if l.Finding.Fixed != "" {
			to = later(to, l.Last)
		}
	}
	a := addition{fixed: !open && e.gone >= 0}
	a.fast = a.fixed && e.fast
	if from := e.first.Add(zeroDayOpen); to.After(from) {
		a.overdue = span{from, to}
	}
	return a
}

// isOpen reports whether a lifecycle that is not gone is of the way in which the
// target was scanned last.
func (f *findingState) isOpen(target targetKey, l Lifecycle) bool {
	return f.lifecycles.latest[target] == l.Symbols
}

// rate works out again what the episode k of a finding adds.
func (f *findingState) rate(target targetKey, finding *trackedFinding, k int) {
	f.set(target, finding, k, f.addition(target, finding.episodes[k], finding.live))
}

// set makes the totals count a for the episode k in place of what they did.
func (f *findingState) set(target targetKey, finding *trackedFinding, k int, a addition) {
	e := &finding.episodes[k]
	f.fixed += oneIf(a.fixed) - oneIf(e.adds.fixed)
	had := finding.fast > 0
	finding.fast += oneIf(a.fast) - oneIf(e.adds.fast)
	f.fast += oneIf(finding.fast > 0) - oneIf(had)
	f.recount(target, e.adds.overdue, a.overdue)
	e.adds = a
}

// oneIf is 1 for what is so.
func oneIf(so bool) int {
	if so {
		return 1
	}
	return 0
}

// holdOpen makes the episodes after one with an open lifecycle add nothing: that
// one reaches to the end, so they are all one for as long as it is open. It only
// comes to that when a scan that tells no findings goes back to a way of
// scanning.
func (f *findingState) holdOpen(target targetKey, finding *trackedFinding) {
	k := len(finding.episodes) - 1
	for _, i := range finding.live {
		if l := f.lifecycles.all[i]; f.isOpen(target, l) {
			k = min(k, finding.episodeAt(l.First))
		}
	}
	finding.held = k < len(finding.episodes)-1
	if !finding.held {
		return
	}
	all := finding.episodes[k]
	for j := k + 1; j < len(finding.episodes); j++ {
		all = all.with(finding.episodes[j])
		f.set(target, finding, j, addition{})
	}
	f.set(target, finding, k, f.addition(target, all, finding.live))
}
