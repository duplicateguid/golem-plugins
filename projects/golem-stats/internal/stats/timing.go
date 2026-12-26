package stats

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

const week = 7 * 24 * time.Hour

// StepTiming is what a step takes in a typical run of the main command.
type StepTiming struct {
	Name string
	// Seconds is the median time of the step over the passing runs, counting 0
	// for a run without it.
	Seconds float64
	// Share is Seconds as a part of the typical run, from 0 to 1. Steps can
	// overlap or leave gaps, so the shares need not add up to 1.
	Share float64
	// Parallelism is the median of the item times added up over the time of the
	// step. It is 0 when the step never worked on two items or more.
	Parallelism float64
}

type stepSample struct {
	starts, seconds, parallel []float64
}

// StepTimings tells where the time of a typical passing run of the main command
// goes, in the order the steps start. A step missing from most runs is left out.
func StepTimings(runs []Run) []StepTiming {
	passing := passingMain(runs)
	whole := typical(passing)
	if whole <= 0 {
		return nil
	}
	samples := sampleSteps(passing)
	var names []string
	for name := range samples {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(Median(samples[a].starts), Median(samples[b].starts)), cmp.Compare(a, b))
	})
	var out []StepTiming
	for _, name := range names {
		s := samples[name]
		// The runs without the step took no time in it.
		took := Median(append(make([]float64, len(passing)-len(s.seconds)), s.seconds...))
		if took <= 0 {
			continue
		}
		out = append(out, StepTiming{
			Name: name, Seconds: took, Share: min(1, took/whole), Parallelism: Median(s.parallel),
		})
	}
	return out
}

// passingMain are the passing runs of the command that ran most often.
func passingMain(runs []Run) []Run {
	main := mainCommand(runs)
	var out []Run
	for _, r := range runs {
		if r.Command == main && r.Result == Passed {
			out = append(out, r)
		}
	}
	return out
}

// sampleSteps collects the steps by name. Steps of one run that share a name
// count as one.
func sampleSteps(runs []Run) map[string]*stepSample {
	samples := map[string]*stepSample{}
	for _, r := range runs {
		for name, steps := range byStepName(r.Steps) {
			s := samples[name]
			if s == nil {
				s = &stepSample{}
				samples[name] = s
			}
			s.add(steps)
		}
	}
	return samples
}

func byStepName(steps []Step) map[string][]Step {
	out := map[string][]Step{}
	for _, s := range steps {
		out[s.Name] = append(out[s.Name], s)
	}
	return out
}

func (s *stepSample) add(steps []Step) {
	start, took, itemTime, items := steps[0].Start, 0.0, 0.0, 0
	for _, step := range steps {
		start = min(start, step.Start)
		took += step.Seconds
		items += len(step.Items)
		for _, it := range step.Items {
			itemTime += it.Seconds
		}
	}
	s.starts = append(s.starts, start)
	s.seconds = append(s.seconds, took)
	if items > 1 && took > 0 {
		s.parallel = append(s.parallel, itemTime/took)
	}
}

// TrendPeriod is what the runs of one period add up to.
type TrendPeriod struct {
	Runs, Passed, Failed int
	// Typical is the median time of the passing runs of the command, or 0 when
	// none passed.
	Typical float64
}

// PassRate is the share of runs that passed, of those that ended by themselves.
func (p TrendPeriod) PassRate() float64 {
	return Summary{Passed: p.Passed, Failed: p.Failed}.PassRate()
}

// Trend sets a period against the period of the same length before it.
type Trend struct {
	// Command is the main command of the period, whose typical times are set
	// against each other.
	Command     string
	Now, Before TrendPeriod
}

// TimeChange is by which part the typical time grew, negative when it got
// faster. It is not known when either period has no passing run.
func (t Trend) TimeChange() (float64, bool) {
	if t.Now.Typical <= 0 || t.Before.Typical <= 0 {
		return 0, false
	}
	return t.Now.Typical/t.Before.Typical - 1, true
}

// PassChange is by how much the pass rate rose, as a difference of shares. It
// is not known when either period has no run that passed or failed.
func (t Trend) PassChange() (float64, bool) {
	if t.Now.Passed+t.Now.Failed == 0 || t.Before.Passed+t.Before.Failed == 0 {
		return 0, false
	}
	return t.Now.PassRate() - t.Before.PassRate(), true
}

// TrendOf compares the last days of history, which is ordered oldest first,
// with as many days before them. It reports false when days is 0, which covers
// everything, or when either period has no runs.
func TrendOf(history []Run, now time.Time, days int) (Trend, bool) {
	if days <= 0 {
		return Trend{}, false
	}
	from := now.AddDate(0, 0, -days)
	current := Since(history, from)
	previous := slices.DeleteFunc(Since(history, now.AddDate(0, 0, -2*days)), func(r Run) bool { return r.At.After(from) })
	if len(current) == 0 || len(previous) == 0 {
		return Trend{}, false
	}
	command := mainCommand(current)
	return Trend{Command: command, Now: trendPeriod(current, command), Before: trendPeriod(previous, command)}, true
}

func trendPeriod(runs []Run, command string) TrendPeriod {
	s := Summarize(runs)
	return TrendPeriod{Runs: s.Runs, Passed: s.Passed, Failed: s.Failed, Typical: typical(OfCommand(runs, command))}
}

// Busiest counts runs by the local time at which they started.
type Busiest struct {
	// Hours is indexed by the hour of the day.
	Hours [24]int
	// Weekdays is indexed by time.Weekday, so Sunday comes first.
	Weekdays [7]int
}

// BusiestTimes counts all runs by hour of day and weekday in loc.
func BusiestTimes(runs []Run, loc *time.Location) Busiest {
	var b Busiest
	for _, r := range runs {
		at := r.At.In(loc)
		b.Hours[at.Hour()]++
		b.Weekdays[at.Weekday()]++
	}
	return b
}

// VersionTiming is the typical time of the main command on one gol version.
type VersionTiming struct {
	Version string
	// Runs counts the passing runs that Typical is the median of.
	Runs    int
	Typical float64
}

// TypicalByVersion lists the typical time of the main command per gol version,
// in the order the versions first appear in runs, which are ordered oldest
// first. Runs that tell no version are left out.
func TypicalByVersion(runs []Run) []VersionTiming {
	var versions []string
	times := map[string][]float64{}
	for _, r := range passingMain(runs) {
		if r.Gol == "" {
			continue
		}
		if _, ok := times[r.Gol]; !ok {
			versions = append(versions, r.Gol)
		}
		times[r.Gol] = append(times[r.Gol], r.Seconds)
	}
	out := slices.Grow([]VersionTiming(nil), len(versions))
	for _, v := range versions {
		out = append(out, VersionTiming{Version: v, Runs: len(times[v]), Typical: Median(times[v])})
	}
	return out
}

// Deploys is how often a repository is deployed, and how soon after a build.
type Deploys struct {
	// Count is the number of passing deploys in the period.
	Count   int
	PerWeek float64
	// Gap is the median of the seconds from the end of the last passing build to
	// the start of a deploy. It means nothing when Gaps is 0.
	Gap  float64
	Gaps int
}

// SummarizeDeploys adds up the deploys of the last days of history, or of all
// of it when days is 0. history is ordered oldest first, and a build from
// before the period still counts for the gap. The weeks are counted from the
// first run when that is later than the start of the period, and are never
// less than one.
func SummarizeDeploys(history []Run, now time.Time, days int) Deploys {
	var d Deploys
	if len(history) == 0 {
		return d
	}
	span, from := now.Sub(history[0].At), time.Time{}
	if days > 0 {
		from = now.AddDate(0, 0, -days)
		span = min(span, now.Sub(from))
	}
	var gaps []float64
	// built holds when the passing builds of each repository ended.
	built := map[string][]time.Time{}
	for _, r := range history {
		switch {
		case r.Result != Passed:
		case isDeploy(r):
			if days > 0 && !r.At.After(from) {
				continue
			}
			d.Count++
			if end, ok := lastUntil(built[r.Repo], r.At); ok {
				gaps = append(gaps, r.At.Sub(end).Seconds())
			}
		case countsAsBuild(r):
			built[r.Repo] = append(built[r.Repo], r.At.Add(time.Duration(r.Seconds*float64(time.Second))))
		}
	}
	d.PerWeek = float64(d.Count) / (float64(max(span, week)) / float64(week))
	d.Gaps, d.Gap = len(gaps), Median(gaps)
	return d
}

// lastUntil is the latest of ends that is not after at. A build that ended
// after a deploy started is not what was deployed.
func lastUntil(ends []time.Time, at time.Time) (time.Time, bool) {
	var last time.Time
	for _, end := range ends {
		if !end.After(at) && end.After(last) {
			last = end
		}
	}
	return last, !last.IsZero()
}

func isDeploy(r Run) bool {
	return r.Command == deployVerb || strings.HasPrefix(r.Command, deployVerb+" ")
}
