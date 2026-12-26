package stats

import (
	"reflect"
	"testing"
)

func onCommit(commit, result string, at int, steps ...Step) Run {
	r := ended("build", result, at, 10, steps...)
	r.Commit = commit
	return r
}

func ciEnded(trigger, result string, at, attempt int) Run {
	r := ended(ciCommand, result, at, 10, Step{Name: "test", Result: result})
	r.Source, r.Trigger, r.Attempt, r.Commit = SourceCI, trigger, attempt, "abc"
	return r
}

func TestFlakyWork(t *testing.T) {
	web := func(result string) Step { return image("Build", "web", result, 1) }
	lint := func(result string) Step { return Step{Name: "lint", Result: result} }
	flaky := func(times int) []FlakyWork {
		return []FlakyWork{{Repo: "h/a", Kind: "image", Name: "web", Times: times}}
	}
	elsewhere := func(result string, at int) Run {
		r := onCommit("c1", result, at, web(result))
		r.Repo = "h/b"
		return r
	}
	other := elsewhere(Passed, 20)
	tests := []struct {
		name string
		runs []Run
		want []FlakyWork
	}{
		{"none", nil, nil},
		{"same commit", []Run{onCommit("c1", Failed, 1, web(Failed)), onCommit("c1", Passed, 20, web(Passed))}, flaky(1)},
		{"failures in a row count once", []Run{onCommit("c1", Failed, 1, web(Failed)), onCommit("c1", Failed, 20, web(Failed)), onCommit("c1", Passed, 40, web(Passed)), onCommit("c1", Passed, 60, web(Passed))}, flaky(1)},
		{"twice", []Run{onCommit("c1", Failed, 1, web(Failed)), onCommit("c1", Passed, 20, web(Passed)), onCommit("c1", Failed, 40, web(Failed)), onCommit("c1", Passed, 60, web(Passed))}, flaky(2)},
		{"a stopped item changes nothing", []Run{onCommit("c1", Failed, 1, web(Failed)), onCommit("c1", Stopped, 20, web(Stopped)), onCommit("c1", Passed, 40, web(Passed))}, flaky(1)},
		{"fixed by a commit", []Run{onCommit("c1", Failed, 1, web(Failed)), onCommit("c2", Passed, 20, web(Passed))}, nil},
		{"no commit", []Run{onCommit("", Failed, 1, web(Failed)), onCommit("", Passed, 20, web(Passed))}, nil},
		{"another step", []Run{onCommit("c1", Failed, 1, web(Failed)), onCommit("c1", Passed, 20, image("Push", "web", Passed, 1))}, nil},
		{"another repository", []Run{onCommit("c1", Failed, 1, web(Failed)), other}, nil},
		{"the same work of two repositories is kept apart", []Run{
			onCommit("c1", Failed, 1, web(Failed)), elsewhere(Failed, 10),
			onCommit("c1", Passed, 20, web(Passed)), elsewhere(Passed, 30),
		}, []FlakyWork{{Repo: "h/a", Kind: "image", Name: "web", Times: 1}, {Repo: "h/b", Kind: "image", Name: "web", Times: 1}}},
		{"most first, then by name", []Run{
			onCommit("c1", Failed, 1, web(Failed), lint(Failed), image("Push", "api", Failed, 1)),
			onCommit("c1", Passed, 20, web(Passed), lint(Passed), image("Push", "api", Passed, 1)),
			onCommit("c2", Failed, 40, web(Failed)),
			onCommit("c2", Passed, 60, web(Passed)),
		}, []FlakyWork{
			{Repo: "h/a", Kind: "image", Name: "web", Times: 2},
			{Repo: "h/a", Kind: "image", Name: "api", Times: 1},
			{Repo: "h/a", Name: "lint", Times: 1},
		}},
		{"CI runs have no flaky work", []Run{ciEnded(TriggerMain, Failed, 1, 1), ciEnded(TriggerMain, Passed, 20, 1)}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SummarizeReliability(tt.runs).Flaky; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("flaky = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSummarizeReliability(t *testing.T) {
	tests := []struct {
		name  string
		runs  []Run
		want  Reliability
		share float64
	}{
		{name: "none"},
		{
			name: "time lost and stopped",
			runs: []Run{
				ended("build", Failed, 1, 4),
				ended("test", Failed, 10, 6),
				ended("build", Stopped, 20, 1),
				ended("build", Stopped, 30, 5),
			},
			want:  Reliability{Runs: 4, TimeLost: 10, Stopped: 2, StoppedTypical: 3},
			share: 0.5,
		},
		{
			name: "recovery is the median per command, from the latest failure",
			runs: []Run{
				ended("build", Failed, 0, 10),
				ended("build", Failed, 100, 10),
				ended("test", Passed, 120, 10),
				ended("build", Stopped, 150, 10),
				ended("build", Passed, 200, 10), // 100s after the second failure
				ended("test", Failed, 300, 10),
				ended("test", Passed, 600, 10), // 300s
				ended("build", Passed, 700, 10),
			},
			want:  Reliability{Runs: 8, TimeLost: 30, Recovery: 200, Recoveries: 2, Stopped: 1, StoppedTypical: 10},
			share: 0.125,
		},
		{
			name: "an overlapping pass is no recovery",
			runs: []Run{ended("build", Failed, 0, 100), ended("build", Passed, 1, 10)},
			want: Reliability{Runs: 2, TimeLost: 100},
		},
		{
			name: "CI",
			runs: []Run{
				ciEnded(TriggerMain, Failed, 0, 1),
				ciEnded(TriggerPR, Passed, 50, 1),
				ciEnded(TriggerMain, Passed, 100, 2),
				ciEnded(TriggerPR, Failed, 200, 3),
			},
			want: Reliability{Runs: 4, FlakyReruns: 1, TimeLost: 20, Recovery: 100, Recoveries: 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SummarizeReliability(tt.runs)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("reliability = %+v, want %+v", got, tt.want)
			}
			if share := got.StoppedShare(); share != tt.share {
				t.Errorf("stopped share = %v, want %v", share, tt.share)
			}
		})
	}
}
