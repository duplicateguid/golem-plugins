package stats

import (
	"math"
	"reflect"
	"testing"
	"time"
)

var timingNow = time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC)

// daysAgo is a run that started n days before timingNow.
func daysAgo(n float64, command, result string, seconds float64) Run {
	at := timingNow.Add(-time.Duration(n * float64(24*time.Hour)))
	return Run{Repo: "h/a", Command: command, Result: result, At: at, Seconds: seconds}
}

func golRun(version, result string, seconds float64) Run {
	r := ended(buildVerb, result, 1, seconds)
	r.Gol = version
	return r
}

func step(name string, start, seconds float64, items ...float64) Step {
	s := Step{Name: name, Start: start, Seconds: seconds, Result: Passed}
	for _, took := range items {
		s.Items = append(s.Items, Item{Kind: "image", Name: "x", Seconds: took, Result: Passed})
	}
	return s
}

func TestStepTimings(t *testing.T) {
	build := func(result string, seconds float64, steps ...Step) Run {
		return ended(buildVerb, result, 1, seconds, steps...)
	}
	tests := []struct {
		name string
		runs []Run
		want []StepTiming
	}{
		{"no runs", nil, nil},
		{"nothing passed", []Run{build(Failed, 10, step("a", 0, 10))}, nil},
		{"in start order with parallelism", []Run{
			build(Passed, 10, step("Push", 8, 2, 2), step("Build", 0, 8, 8, 8)),
			build(Passed, 10, step("Build", 0, 6, 3, 3, 3), step("Push", 6, 4, 4)),
			build(Failed, 99, step("Build", 0, 99)),
			ended("test", Passed, 1, 500, step("Other", 0, 500)),
		}, []StepTiming{
			{Name: "Build", Seconds: 7, Share: 0.7, Parallelism: 1.75},
			{Name: "Push", Seconds: 3, Share: 0.3},
		}},
		{"a step of few runs is left out", []Run{
			build(Passed, 10, step("a", 0, 10), step("rare", 0, 5)),
			build(Passed, 10, step("a", 0, 10)),
			build(Passed, 10, step("a", 0, 10)),
		}, []StepTiming{{Name: "a", Seconds: 10, Share: 1}}},
		{"steps of one name count as one, ties by name", []Run{
			build(Passed, 10, step("b", 0, 2, 2), step("b", 0, 3, 8), step("a", 0, 20)),
		}, []StepTiming{
			{Name: "a", Seconds: 20, Share: 1},
			{Name: "b", Seconds: 5, Share: 0.5, Parallelism: 2},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StepTimings(tt.runs); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("steps = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestTrendOf(t *testing.T) {
	now := daysAgo(1, buildVerb, Passed, 30)
	before := daysAgo(10, buildVerb, Passed, 40)
	tests := []struct {
		name    string
		history []Run
		days    int
		want    Trend
		ok      bool
	}{
		{"all time", []Run{before, now}, 0, Trend{}, false},
		{"nothing before", []Run{now}, 7, Trend{}, false},
		{"nothing now", []Run{before}, 7, Trend{}, false},
		{"both", []Run{
			daysAgo(20, buildVerb, Passed, 999), daysAgo(14, buildVerb, Passed, 999),
			before, daysAgo(7, buildVerb, Failed, 1), daysAgo(2, buildVerb, Stopped, 1), now,
		}, 7, Trend{
			Command: buildVerb,
			Now:     TrendPeriod{Runs: 2, Passed: 1, Typical: 30},
			Before:  TrendPeriod{Runs: 2, Passed: 1, Failed: 1, Typical: 40},
		}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := TrendOf(tt.history, timingNow, tt.days)
			if ok != tt.ok || got != tt.want {
				t.Errorf("trend = %+v %v, want %+v %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestTrendChanges(t *testing.T) {
	full := TrendPeriod{Passed: 1, Failed: 1, Typical: 40}
	tests := []struct {
		name         string
		trend        Trend
		time, pass   float64
		timeOK, noOK bool
	}{
		{"faster and better", Trend{Now: TrendPeriod{Passed: 3, Typical: 30}, Before: full}, -0.25, 0.5, true, true},
		{"nothing before", Trend{Now: full}, 0, 0, false, false},
		{"nothing now", Trend{Before: full}, 0, 0, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			took, ok := tt.trend.TimeChange()
			if ok != tt.timeOK || took != tt.time {
				t.Errorf("time = %v %v, want %v %v", took, ok, tt.time, tt.timeOK)
			}
			pass, ok := tt.trend.PassChange()
			if ok != tt.noOK || pass != tt.pass {
				t.Errorf("pass = %v %v, want %v %v", pass, ok, tt.pass, tt.noOK)
			}
		})
	}
}

func TestBusiestTimes(t *testing.T) {
	// Sunday 2026-03-01 at 23:30 UTC.
	at := time.Date(2026, 3, 1, 23, 30, 0, 0, time.UTC)
	tests := []struct {
		name string
		loc  *time.Location
		hour int
		day  time.Weekday
	}{
		{"UTC", time.UTC, 23, time.Sunday},
		{"east", time.FixedZone("east", 2*3600), 1, time.Monday},
		{"west", time.FixedZone("west", -5*3600), 18, time.Sunday},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var want Busiest
			want.Hours[tt.hour] = 2
			want.Weekdays[tt.day] = 2
			got := BusiestTimes([]Run{{At: at, Result: Passed}, {At: at, Result: Stopped}}, tt.loc)
			if got != want {
				t.Errorf("busiest = %+v, want %+v", got, want)
			}
		})
	}
}

func TestTypicalByVersion(t *testing.T) {
	tests := []struct {
		name string
		runs []Run
		want []VersionTiming
	}{
		{"no runs", nil, nil},
		{"no version", []Run{golRun("", Passed, 1)}, nil},
		{"in order of first appearance", []Run{
			golRun("1.9.0", Passed, 10), golRun("1.10.0", Passed, 4), golRun("1.9.0", Passed, 20),
			golRun("1.10.0", Failed, 99),
		}, []VersionTiming{{Version: "1.9.0", Runs: 2, Typical: 15}, {Version: "1.10.0", Runs: 1, Typical: 4}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := TypicalByVersion(tt.runs); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("versions = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSummarizeDeploys(t *testing.T) {
	const minute = 1.0 / (24 * 60)
	other := daysAgo(2, "deploy", Passed, 5)
	other.Repo = "h/b"
	tests := []struct {
		name    string
		history []Run
		days    int
		want    Deploys
	}{
		{"no runs", nil, 30, Deploys{}},
		{"young history counts as a week", []Run{daysAgo(1, "deploy", Passed, 5)}, 30, Deploys{Count: 1, PerWeek: 1}},
		{"weeks of the period", []Run{
			daysAgo(100, buildVerb, Passed, 60), daysAgo(20, "deploy", Passed, 5),
			daysAgo(3, "deploy app", Passed, 5), daysAgo(2, "deploy", Failed, 5),
		}, 14, Deploys{Count: 1, PerWeek: 0.5, Gap: 97*86400 - 60, Gaps: 1}},
		{"all time from the first run", []Run{
			daysAgo(21, "deploy", Passed, 5), daysAgo(14, "deploy", Passed, 5), daysAgo(7, "deploy", Passed, 5),
		}, 0, Deploys{Count: 3, PerWeek: 1}},
		{"last passing build that ended, same repository", []Run{
			daysAgo(2+10*minute, buildVerb, Passed, 60),
			daysAgo(2+5*minute, "build go", Passed, 60),
			daysAgo(2+4*minute, buildVerb, Failed, 60),
			daysAgo(2+minute, buildVerb, Passed, 600),
			daysAgo(2, "deploy", Passed, 5),
			other,
		}, 7, Deploys{Count: 2, PerWeek: 2, Gap: 240, Gaps: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SummarizeDeploys(tt.history, timingNow, tt.days)
			// Fractions of a day are not exact.
			got.Gap = math.Round(got.Gap)
			if got != tt.want {
				t.Errorf("deploys = %+v, want %+v", got, tt.want)
			}
		})
	}
}
