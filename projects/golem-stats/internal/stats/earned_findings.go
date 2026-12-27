package stats

import (
	"slices"
	"sort"
)

// The achievements about single findings can be lost: a scan that goes back to a
// way of scanning a target that it had left opens findings again, and a fix that
// appears for a finding can make earlier scans overdue. What they are rated from
// is therefore kept up to date scan by scan, working out again only the findings
// of which a scan changes what they add.

// findingState is what the scans so far add up to.
type findingState struct {
	lifecycles follower
	findings   map[identity]*trackedFinding
	ofTarget   map[targetKey]map[identity]*trackedFinding
	// fixed counts the fixes, and fast the findings with a fix that earns Patch
	// Tuesday.
	fixed, fast int
	// known are the scans that tell all their findings, and overdue counts for
	// each what was overdue at it.
	known   []Scan
	overdue []int
	// knownOf are the indexes in known of the scans of a target.
	knownOf map[targetKey][]int
}

// trackedFinding is one finding of a target.
type trackedFinding struct {
	// all are the indexes of its lifecycles, oldest first.
	all []int
	// hasFix says that one of them has a version with a fix.
	hasFix  bool
	fixed   int
	fast    bool
	overdue []span
}

func newFindingState() *findingState {
	return &findingState{
		lifecycles: follower{open: map[streamKey]map[findingKey]int{}, latest: map[targetKey]bool{}},
		findings:   map[identity]*trackedFinding{},
		ofTarget:   map[targetKey]map[identity]*trackedFinding{},
		knownOf:    map[targetKey][]int{},
	}
}

// findingTotals is what the achievements about single findings are rated from.
type findingTotals struct {
	// fixed counts the fixes, fast the findings with a fix that earns Patch
	// Tuesday, and row is the most scans in a row without an overdue fix.
	fixed, fast, row int
}

// totalFindings returns the totals after each of the scans, which are ordered
// oldest first.
func totalFindings(scans []Scan) []findingTotals {
	state := newFindingState()
	out := make([]findingTotals, len(scans))
	for i, s := range scans {
		state.add(s)
		out[i] = findingTotals{state.fixed, state.fast, state.longestRow()}
	}
	return out
}

// trackFindings makes a tracker that rates the totals after each scan of h.
func trackFindings(h history, rate func(findingTotals) Achievement) func(rank int) tracker {
	return func(rank int) tracker {
		totals, scans, held := h.findings(), 0, false
		return func(_ *Run, s *Scan) bool {
			if s != nil {
				held = holdsAt(rate(totals[scans]), rank)
				scans++
			}
			return held
		}
	}
}

// patchTuesday has only what tells whether it is held.
func (t findingTotals) patchTuesday() Achievement { return Achievement{Progress: ratio(t.fast, 1)} }

func (t findingTotals) exterminator() Achievement { return exterminatorAchievement(t.fixed) }

func (t findingTotals) zeroDayZero() Achievement { return zeroDayZeroRow(t.row) }

func (f *findingState) longestRow() int {
	best, row := 0, 0
	for _, n := range f.overdue {
		row++
		if n > 0 {
			row = 0
		}
		best = max(best, row)
	}
	return best
}

// add takes what one scan says.
func (f *findingState) add(s Scan) {
	if findingsKnown(s) {
		f.addKnown(s)
	}
	changed := map[identity]bool{}
	for _, t := range s.Targets {
		f.addTarget(s, t, changed)
	}
	for id := range changed {
		f.update(id)
	}
}

// addKnown adds a scan to those of which the row is counted, with what is
// already overdue at it.
func (f *findingState) addKnown(s Scan) {
	i, n := len(f.known), 0
	f.known = append(f.known, s)
	for _, t := range s.Targets {
		target := targetKey{s.Repo, t.Kind, t.Name}
		f.knownOf[target] = append(f.knownOf[target], i)
		for _, finding := range f.ofTarget[target] {
			n += covering(finding.overdue, s)
		}
	}
	f.overdue = append(f.overdue, n)
}

// covering counts the spans that the scan is in.
func covering(spans []span, s Scan) int {
	n := 0
	for _, p := range spans {
		if s.At.After(p.from) && !s.At.After(p.to) {
			n++
		}
	}
	return n
}

// addTarget follows the findings of one target and notes which of them changed.
func (f *findingState) addTarget(s Scan, t Target, changed map[identity]bool) {
	target := targetKey{s.Repo, t.Kind, t.Name}
	stream := streamKey{target, t.Symbols}
	symbols, seen := f.lifecycles.latest[target]
	before := f.lifecycles.open[stream]
	f.lifecycles.add(s, t)
	// Another way of scanning supersedes findings, or brings them back.
	if seen && symbols != t.Symbols {
		for id := range f.ofTarget[target] {
			changed[id] = true
		}
	}
	now := f.lifecycles.open[stream]
	for key := range before {
		if _, ok := now[key]; !ok {
			changed[identity{target, key}] = true
		}
	}
	for key, i := range now {
		id := identity{target, key}
		if j, ok := before[key]; ok && j == i && f.staysQuiet(id, i) {
			continue
		}
		changed[id] = true
		f.note(id, i)
	}
}

// staysQuiet reports whether a finding that is still there adds what it did: one
// for which there never was a fix adds nothing for as long as it stays.
func (f *findingState) staysQuiet(id identity, i int) bool {
	return !f.findings[id].hasFix && f.lifecycles.all[i].Finding.Fixed == ""
}

// note keeps that the lifecycle i is one of the finding.
func (f *findingState) note(id identity, i int) {
	finding := f.findings[id]
	if finding == nil {
		finding = &trackedFinding{}
		f.findings[id] = finding
		if f.ofTarget[id.targetKey] == nil {
			f.ofTarget[id.targetKey] = map[identity]*trackedFinding{}
		}
		f.ofTarget[id.targetKey][id] = finding
	}
	if at, found := sort.Find(len(finding.all), func(n int) int { return i - finding.all[n] }); !found {
		finding.all = slices.Insert(finding.all, at, i)
	}
}

// update works out again what one finding adds.
func (f *findingState) update(id identity) {
	finding := f.findings[id]
	lifecycles := make([]Lifecycle, len(finding.all))
	for n, i := range finding.all {
		l := f.lifecycles.all[i]
		l.Superseded = l.Gone.IsZero() && f.lifecycles.latest[id.targetKey] != l.Symbols
		lifecycles[n] = l
	}
	finding.hasFix = slices.ContainsFunc(lifecycles, func(l Lifecycle) bool { return l.Finding.Fixed != "" })
	fixes := Fixes(lifecycles)
	f.fixed += len(fixes) - finding.fixed
	finding.fixed = len(fixes)
	fast := patchTuesdayAchievement(fixes).Earned()
	switch {
	case fast && !finding.fast:
		f.fast++
	case !fast && finding.fast:
		f.fast--
	}
	finding.fast = fast
	f.moveOverdue(id.targetKey, finding, overdueScans(lifecycles)[id.targetKey])
}

// moveOverdue counts the spans of a finding at the scans of its target in place
// of those it had. A span that only grew is counted only where it grew.
func (f *findingState) moveOverdue(target targetKey, finding *trackedFinding, spans []span) {
	for i := range max(len(spans), len(finding.overdue)) {
		var old, now span
		if i < len(finding.overdue) {
			old = finding.overdue[i]
		}
		if i < len(spans) {
			now = spans[i]
		}
		if old.from.Equal(now.from) && !now.to.Before(old.to) {
			f.count(target, span{old.to, now.to}, 1)
			continue
		}
		f.count(target, old, -1)
		f.count(target, now, 1)
	}
	finding.overdue = spans
}

// count adds n to the scans of the target that are in the span.
func (f *findingState) count(target targetKey, p span, n int) {
	of := f.knownOf[target]
	first := sort.Search(len(of), func(i int) bool { return f.known[of[i]].At.After(p.from) })
	for _, i := range of[first:] {
		if f.known[i].At.After(p.to) {
			break
		}
		f.overdue[i] += n
	}
}
