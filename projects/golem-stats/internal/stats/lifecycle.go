package stats

import (
	"cmp"
	"slices"
	"time"
)

// Lifecycle is the time a finding was in a target: from the first scan that had
// it to the first later scan of that target without it. A finding that comes
// back after that has a second Lifecycle.
//
// A target is known by its Kind and name. A finding is the same one when its id
// and package match, whatever the version, so it is gone only when no version of
// the package has it any more.
//
// Only scans of a target with the same Symbols value are compared, so a target
// that was scanned both ways is followed once for each.
type Lifecycle struct {
	Repo string
	// Kind and Target together name the target.
	Kind    string
	Target  string
	Symbols bool
	// Finding is as the last scan that had it saw it.
	Finding Finding
	// First and Last are the first and last scans that had it.
	First time.Time
	Last  time.Time
	// Gone is the first scan without it, or zero when there is none.
	Gone time.Time
	// Superseded says that the latest scan of the target was made with another
	// Symbols value, so it does not tell whether the finding is still there.
	Superseded bool
}

// Open reports whether the finding was there in the latest scan of the target.
func (l Lifecycle) Open() bool { return l.Gone.IsZero() && !l.Superseded }

type targetKey struct{ repo, kind, name string }

type streamKey struct {
	targetKey
	symbols bool
}

type findingKey struct{ id, pkg string }

// Lifecycles follows every finding through the scans, which may be of several
// repositories. A target of which the findings are not known, as at detail
// summary, says nothing. The result is ordered by First.
func Lifecycles(scans []Scan) []Lifecycle {
	f := follower{open: map[streamKey]map[findingKey]int{}, latest: map[targetKey]bool{}}
	ordered := slices.Clone(scans)
	slices.SortStableFunc(ordered, compareScans)
	for _, s := range ordered {
		for _, t := range s.Targets {
			f.add(s, t)
		}
	}
	for i := range f.all {
		l := &f.all[i]
		l.Superseded = l.Gone.IsZero() && f.latest[targetKey{l.Repo, l.Kind, l.Target}] != l.Symbols
	}
	slices.SortStableFunc(f.all, compareLifecycles)
	return f.all
}

type follower struct {
	all []Lifecycle
	// open holds the index in all of the findings that are not gone.
	open map[streamKey]map[findingKey]int
	// latest is the Symbols value of the latest scan of each target.
	latest map[targetKey]bool
}

// add takes what one scan says about one target.
func (f *follower) add(s Scan, t Target) {
	target := targetKey{s.Repo, t.Kind, t.Name}
	f.latest[target] = t.Symbols
	if !t.FindingsKnown() {
		return
	}
	stream := streamKey{target, t.Symbols}
	before := f.open[stream]
	now := map[findingKey]int{}
	for _, finding := range t.Findings {
		key := findingKey{finding.ID, finding.Package}
		if i, ok := now[key]; ok {
			f.all[i].Finding = preferFixed(f.all[i].Finding, finding)
			continue
		}
		i, ok := before[key]
		if !ok {
			i = len(f.all)
			f.all = append(f.all, Lifecycle{
				Repo: s.Repo, Kind: t.Kind, Target: t.Name, Symbols: t.Symbols, First: s.At,
			})
		}
		f.all[i].Finding, f.all[i].Last = finding, s.At
		now[key] = i
	}
	for key, i := range before {
		if _, ok := now[key]; !ok {
			f.all[i].Gone = s.At
		}
	}
	f.open[stream] = now
}

// preferFixed chooses between two versions of a package with the same finding:
// the one that can be fixed.
func preferFixed(a, b Finding) Finding {
	if a.Fixed == "" {
		return b
	}
	return a
}

func compareLifecycles(a, b Lifecycle) int {
	return cmp.Or(
		a.First.Compare(b.First),
		cmp.Compare(a.Repo, b.Repo),
		cmp.Compare(a.Target, b.Target),
		cmp.Compare(a.Kind, b.Kind),
		cmp.Compare(a.Finding.ID, b.Finding.ID),
		cmp.Compare(a.Finding.Package, b.Finding.Package),
	)
}
