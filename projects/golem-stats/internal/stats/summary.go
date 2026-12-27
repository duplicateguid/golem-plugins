package stats

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"time"
)

// Summary is what a set of runs adds up to.
type Summary struct {
	Runs, Passed, Failed, Stopped int
	// Seconds is the time all runs took together.
	Seconds float64
	// Main is the command that ran most often, and Typical the median time of
	// its passing runs.
	Main    string
	Typical float64
	// Slowest and FailsMost list the work that costs the most, worst first.
	Slowest   []Work
	FailsMost []Work
	Last      time.Time
}

// Work is a project, image or chart, or a step that has none of those.
type Work struct {
	Kind, Name string
	// Typical is the median of the times it passed.
	Typical float64
	// Failed counts the runs it failed in.
	Failed int
}

// PassRate is the share of runs that passed, of those that ended by themselves.
func (s Summary) PassRate() float64 {
	if s.Passed+s.Failed == 0 {
		return 0
	}
	return float64(s.Passed) / float64(s.Passed+s.Failed)
}

// Summarize adds up runs, which are ordered oldest first.
func Summarize(runs []Run) Summary {
	s := Summary{Runs: len(runs), Main: mainCommand(runs)}
	for _, r := range runs {
		s.Seconds += r.Seconds
		switch r.Result {
		case Passed:
			s.Passed++
		case Failed:
			s.Failed++
		default:
			s.Stopped++
		}
	}
	if len(runs) > 0 {
		s.Last = runs[len(runs)-1].At
	}
	s.Typical = typical(OfCommand(runs, s.Main))
	s.Slowest, s.FailsMost = rankWork(runs)
	return s
}

// OfCommand returns the runs of one command that ended by themselves.
func OfCommand(runs []Run, command string) []Run {
	var out []Run
	for _, r := range runs {
		if r.Command == command && r.Result != Stopped {
			out = append(out, r)
		}
	}
	return out
}

// Since returns the runs from after a time.
func Since(runs []Run, after time.Time) []Run {
	var out []Run
	for _, r := range runs {
		if r.At.After(after) {
			out = append(out, r)
		}
	}
	return out
}

// typical is the median time of the runs that passed.
func typical(runs []Run) float64 {
	var times []float64
	for _, r := range runs {
		if r.Result == Passed {
			times = append(times, r.Seconds)
		}
	}
	return Median(times)
}

// Median is the middle value, or 0 when there are none.
func Median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(values))
	mid := len(sorted) / 2
	if len(sorted)%2 == 0 {
		return (sorted[mid-1] + sorted[mid]) / 2
	}
	return sorted[mid]
}

func mainCommand(runs []Run) string {
	count := map[string]int{}
	for _, r := range runs {
		count[r.Command]++
	}
	return mostOften(count)
}

// mostOften is the command with the highest count.
func mostOften(count map[string]int) string {
	best := ""
	for command, n := range count {
		// The shorter name wins a tie, so "build" comes before "build go".
		if best == "" || n > count[best] || n == count[best] && less(command, best) {
			best = command
		}
	}
	return best
}

func less(a, b string) bool {
	return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b)) < 0
}

type workKey struct{ kind, name string }

// tally collects the times and failures of each piece of work.
type tally struct {
	// times are kept per step, since pushing an image is not building it.
	times  map[workKey]map[string][]float64
	failed map[workKey]int
}

func (t tally) add(key workKey, step, result string, seconds float64) {
	switch result {
	case Passed:
		if t.times[key] == nil {
			t.times[key] = map[string][]float64{}
		}
		t.times[key][step] = append(t.times[key][step], seconds)
	case Failed:
		t.failed[key]++
	}
}

func rankWork(runs []Run) (slowest, failsMost []Work) {
	t := tally{times: map[workKey]map[string][]float64{}, failed: map[workKey]int{}}
	for _, r := range runs {
		for _, s := range r.Steps {
			if len(s.Items) == 0 {
				t.add(workKey{name: s.Name}, s.Name, s.Result, s.Seconds)
			}
			for _, it := range s.Items {
				t.add(workKey{kind: it.Kind, name: it.Name}, s.Name, it.Result, it.Seconds)
			}
		}
	}
	for key, steps := range t.times {
		w := Work{Kind: key.kind, Name: key.name}
		for _, times := range steps {
			w.Typical = max(w.Typical, Median(times))
		}
		slowest = append(slowest, w)
	}
	for key, n := range t.failed {
		failsMost = append(failsMost, Work{Kind: key.kind, Name: key.name, Failed: n})
	}
	byName := func(a, b Work) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Kind, b.Kind)) }
	slices.SortFunc(slowest, func(a, b Work) int { return cmp.Or(cmp.Compare(b.Typical, a.Typical), byName(a, b)) })
	slices.SortFunc(failsMost, func(a, b Work) int { return cmp.Or(cmp.Compare(b.Failed, a.Failed), byName(a, b)) })
	return slowest, failsMost
}

// ByRepo groups runs by repository, the one with the most runs first.
func ByRepo(runs []Run) [][]Run {
	groups := map[string][]Run{}
	for _, r := range runs {
		groups[r.Repo] = append(groups[r.Repo], r)
	}
	out := make([][]Run, 0, len(groups))
	for _, g := range groups {
		out = append(out, g)
	}
	slices.SortFunc(out, func(a, b []Run) int {
		return cmp.Or(cmp.Compare(len(b), len(a)), cmp.Compare(a[0].Repo, b[0].Repo))
	})
	return out
}

// FormatSeconds is 4.2s, 1m 04s or 3h 12m.
func FormatSeconds(seconds float64) string {
	if seconds < 59.95 {
		return fmt.Sprintf("%.1fs", seconds)
	}
	s := int(math.Round(seconds))
	if s < 3600 {
		return fmt.Sprintf("%dm %02ds", s/60, s%60)
	}
	return fmt.Sprintf("%dh %02dm", s/3600, s/60%60)
}
