package stats

import (
	"reflect"
	"testing"
	"time"
)

func ended(command, result string, at int, seconds float64, steps ...Step) Run {
	return Run{Repo: "h/a", Command: command, Result: result, At: time.Unix(int64(at), 0), Seconds: seconds, Steps: steps}
}

func image(step, name, result string, seconds float64) Step {
	return Step{Name: step, Result: result, Items: []Item{{Kind: "image", Name: name, Result: result, Seconds: seconds}}}
}

func TestSummarize(t *testing.T) {
	s := Summarize([]Run{
		ended("build", Passed, 1, 10, image("Build", "web", Passed, 6), image("Push", "web", Passed, 2)),
		ended("build", Failed, 2, 4, image("Build", "web", Failed, 1), image("Build", "api", Failed, 1)),
		ended("build", Passed, 3, 20, image("Build", "web", Passed, 8)),
		ended("deploy", Failed, 4, 30, Step{Name: "Install Helm charts", Result: Failed}, image("Build", "web", Failed, 1)),
		ended("build", Stopped, 5, 1, Step{Name: "Install Helm charts", Result: Passed, Seconds: 7.5}),
	})
	if s.Runs != 5 || s.Passed != 2 || s.Failed != 2 || s.Stopped != 1 || s.Seconds != 65 || s.PassRate() != 0.5 {
		t.Errorf("totals = %+v", s)
	}
	if s.Main != "build" || s.Typical != 15 || !s.Last.Equal(time.Unix(5, 0)) {
		t.Errorf("main = %+v", s)
	}
	wantSlow := []Work{{Name: "Install Helm charts", Typical: 7.5}, {Kind: "image", Name: "web", Typical: 7}}
	if !reflect.DeepEqual(s.Slowest, wantSlow) {
		t.Errorf("slowest = %+v, want %+v", s.Slowest, wantSlow)
	}
	wantFails := []Work{{Kind: "image", Name: "web", Failed: 2}, {Name: "Install Helm charts", Failed: 1}, {Kind: "image", Name: "api", Failed: 1}}
	if !reflect.DeepEqual(s.FailsMost, wantFails) {
		t.Errorf("fails most = %+v, want %+v", s.FailsMost, wantFails)
	}
	if empty := Summarize(nil); empty.PassRate() != 0 || empty.Typical != 0 {
		t.Errorf("no runs = %+v", empty)
	}
}

func TestMainCommandTie(t *testing.T) {
	if got := mainCommand([]Run{ended("build go", Passed, 1, 1), ended("build", Passed, 2, 1)}); got != "build" {
		t.Errorf("mainCommand = %q", got)
	}
}

func TestByRepo(t *testing.T) {
	groups := ByRepo([]Run{{Repo: "b"}, {Repo: "a"}, {Repo: "c"}, {Repo: "c"}})
	got := make([]string, 0, len(groups))
	for _, g := range groups {
		got = append(got, g[0].Repo)
	}
	if want := []string{"c", "a", "b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("ByRepo = %v, want %v", got, want)
	}
}

func many(n int, result string, seconds float64) []Run {
	out := make([]Run, n)
	for i := range out {
		out[i] = ended("build", result, i*1000, seconds)
	}
	return out
}

func TestAchievements(t *testing.T) {
	tests := []struct {
		name, achievement string
		runs              []Run
		earned            bool
	}{
		{"ten passes", "Ten in a row", many(10, Passed, 1), true},
		{"a failure breaks the row", "Ten in a row", append(many(9, Passed, 1), append(many(1, Failed, 1), many(9, Passed, 1)...)...), false},
		{"a stopped run does not", "Ten in a row", append(many(9, Passed, 1), append(many(1, Stopped, 1), many(1, Passed, 1)...)...), true},
		{"fixed after a minute", "Quick fix", []Run{ended("build", Failed, 0, 10), ended("build", Passed, 60, 10)}, true},
		{"fixed after ten minutes", "Quick fix", []Run{ended("build", Failed, 0, 10), ended("build", Passed, 600, 10)}, false},
		{"another command fixes nothing", "Quick fix", []Run{ended("build", Failed, 0, 10), ended("test", Passed, 60, 10)}, false},
		{"a quarter faster", "Spring cleaning", append(many(10, Passed, 100), many(10, Passed, 75)...), true},
		{"a tenth faster", "Spring cleaning", append(many(10, Passed, 100), many(10, Passed, 90)...), false},
		{"too few runs to compare", "Spring cleaning", append(many(5, Passed, 100), many(5, Passed, 10)...), false},
		{"500 runs", "Golem keeper", many(500, Failed, 1), true},
		{"499 runs", "Golem keeper", many(499, Failed, 1), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, a := range Achievements(tt.runs) {
				if a.Name == tt.achievement && a.Earned() != tt.earned {
					t.Errorf("%s = %+v, want earned %v", a.Name, a, tt.earned)
				}
			}
		})
	}
}

func TestFormatSeconds(t *testing.T) {
	for seconds, want := range map[float64]string{4.21: "4.2s", 59.97: "1m 00s", 64: "1m 04s", 11520: "3h 12m"} {
		if got := FormatSeconds(seconds); got != want {
			t.Errorf("FormatSeconds(%v) = %q, want %q", seconds, got, want)
		}
	}
}
