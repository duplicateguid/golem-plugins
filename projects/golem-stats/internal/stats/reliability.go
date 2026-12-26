package stats

import (
	"cmp"
	"slices"
	"time"
)

// Reliability is how often a set of runs failed for no good reason, what the
// failures cost and how fast they were put right.
type Reliability struct {
	// Runs counts all runs.
	Runs int
	// Flaky lists the work of local runs that failed and then passed on the
	// same commit, the flakiest first.
	Flaky []FlakyWork
	// FlakyReruns counts the CI runs that passed on a later attempt.
	FlakyReruns int
	// TimeLost is the seconds that the runs that failed took together.
	TimeLost float64
	// Recovery is the median of the seconds from a failed run to the next pass
	// of the same command. It means nothing when Recoveries is 0.
	Recovery   float64
	Recoveries int
	// Stopped counts the runs that were stopped, and StoppedTypical is the
	// median of the seconds they ran before that.
	Stopped        int
	StoppedTypical float64
}

// FlakyWork is a project, image or chart, or a step that has none of those,
// of one repository that proved flaky.
type FlakyWork struct {
	Repo, Kind, Name string
	// Times counts the failures that a pass on the same commit followed.
	// Failures with no pass between them count once.
	Times int
}

// StoppedShare is the share of all runs that were stopped.
func (r Reliability) StoppedShare() float64 {
	if r.Runs == 0 {
		return 0
	}
	return float64(r.Stopped) / float64(r.Runs)
}

// SummarizeReliability adds up how reliable runs, which are ordered oldest
// first, were.
func SummarizeReliability(runs []Run) Reliability {
	rel := Reliability{Runs: len(runs), Flaky: flakyWork(runs)}
	var stopped []float64
	for _, r := range runs {
		switch r.Result {
		case Failed:
			rel.TimeLost += r.Seconds
		case Stopped:
			stopped = append(stopped, r.Seconds)
		case Passed:
			if r.Source == SourceCI && r.Attempt > 1 {
				rel.FlakyReruns++
			}
		}
	}
	rel.Stopped, rel.StoppedTypical = len(stopped), Median(stopped)
	took := recoveries(runs)
	rel.Recoveries, rel.Recovery = len(took), Median(took)
	return rel
}

// attempted is one piece of work on one commit. A step is kept apart from the
// others, since an image that pushes after it failed to build proves nothing.
type attempted struct {
	repo, commit, step string
	work               workKey
}

// repoWork is one piece of work of one repository.
type repoWork struct {
	repo string
	work workKey
}

// flakes follows what failed and has not passed since, and counts what did.
type flakes struct {
	failing map[attempted]bool
	times   map[repoWork]int
}

func (f flakes) add(key attempted, result string) {
	switch result {
	case Failed:
		f.failing[key] = true
	case Passed:
		if f.failing[key] {
			delete(f.failing, key)
			f.times[repoWork{key.repo, key.work}]++
		}
	}
}

func (f flakes) addRun(r Run) {
	for _, s := range r.Steps {
		key := attempted{repo: r.Repo, commit: r.Commit, step: s.Name}
		if len(s.Items) == 0 {
			key.work = workKey{name: s.Name}
			f.add(key, s.Result)
		}
		for _, it := range s.Items {
			key.work = workKey{kind: it.Kind, name: it.Name}
			f.add(key, it.Result)
		}
	}
}

// flakyWork looks at local runs only: a CI run is saved again when it is rerun,
// so its failure is gone, and its attempt tells instead.
func flakyWork(runs []Run) []FlakyWork {
	f := flakes{failing: map[attempted]bool{}, times: map[repoWork]int{}}
	for _, r := range runs {
		if r.Source != SourceCI && r.Commit != "" {
			f.addRun(r)
		}
	}
	out := slices.Grow([]FlakyWork(nil), len(f.times))
	for key, n := range f.times {
		out = append(out, FlakyWork{Repo: key.repo, Kind: key.work.kind, Name: key.work.name, Times: n})
	}
	slices.SortFunc(out, func(a, b FlakyWork) int {
		return cmp.Or(cmp.Compare(b.Times, a.Times), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Kind, b.Kind),
			cmp.Compare(a.Repo, b.Repo))
	})
	return out
}

// recoveries are the seconds from the end of a failed run to the end of the
// next passing run of the same command, measured from the latest failure as the
// Quick fix achievement does. A failing main branch is not put right by a pass
// of a pull request.
func recoveries(runs []Run) []float64 {
	type line struct{ repo, command, trigger string }
	failedAt := map[line]time.Time{}
	var took []float64
	for _, r := range runs {
		key := line{r.Repo, r.Command, r.Trigger}
		end := r.At.Add(time.Duration(r.Seconds * float64(time.Second)))
		switch r.Result {
		case Failed:
			failedAt[key] = end
		case Passed:
			since, ok := failedAt[key]
			delete(failedAt, key)
			if d := end.Sub(since); ok && d > 0 {
				took = append(took, d.Seconds())
			}
		}
	}
	return took
}
