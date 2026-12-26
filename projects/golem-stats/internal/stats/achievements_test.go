package stats

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"
)

const (
	daySeconds = 24 * 60 * 60
	noon       = 12 * 60 * 60
	commit     = "abc1234"
)

func on(r Run, commit, gol string) Run {
	r.Commit, r.Gol = commit, gol
	return r
}

// commits is one build of each of n commits.
func commits(n int, result string) []Run {
	out := make([]Run, n)
	for i := range out {
		out[i] = on(ended("build", result, i, 1), fmt.Sprintf("%s-%d", result, i), "")
	}
	return out
}

// daily is one run at noon UTC on each of the days.
func daily(days ...int) []Run {
	out := make([]Run, len(days))
	for i, d := range days {
		out[i] = ended("build", Passed, d*daySeconds+noon, 1)
	}
	return out
}

func sequence(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

// flaky is a push of an image that fails and passes on one commit, followed by
// passes more passes.
func flaky(passes int, after ...string) []Run {
	run := func(result string) Run {
		return on(ended("build", result, 0, 1, image("Build", "web", result, 1)), commit, "")
	}
	out := make([]Run, 0, 2+passes+len(after))
	out = append(out, run(Failed), run(Passed))
	for range passes {
		out = append(out, run(Passed))
	}
	for _, result := range after {
		out = append(out, run(result))
	}
	return out
}

func find(t *testing.T, all []Achievement, id string) Achievement {
	t.Helper()
	i := slices.IndexFunc(all, func(a Achievement) bool { return a.ID == id })
	if i < 0 {
		t.Fatalf("no achievement %q", id)
	}
	return all[i]
}

func TestAchievements(t *testing.T) {
	failures := func(n int, then ...Run) []Run { return append(many(n, Failed, 1), then...) }
	full := func(commands ...string) []Run {
		out := make([]Run, 0, len(commands))
		for _, c := range commands {
			out = append(out, on(ended(c, Passed, 0, 1), commit, ""))
		}
		return out
	}
	tests := []struct {
		name, id string
		runs     []Run
		earned   bool
		tier     string
		progress float64
	}{
		{"ten passes", IDTenInARow, many(10, Passed, 1), true, TierBronze, 0.2},
		{"62 passes", IDTenInARow, many(62, Passed, 1), true, TierSilver, 0.62},
		{"100 passes", IDTenInARow, many(100, Passed, 1), true, TierGold, 1},
		{"a failure breaks the row", IDTenInARow, slices.Concat(many(9, Passed, 1), many(1, Failed, 1), many(9, Passed, 1)), false, "", 0.9},
		{"a stopped run does not", IDTenInARow, slices.Concat(many(9, Passed, 1), many(1, Stopped, 1), many(1, Passed, 1)), true, TierBronze, 0.2},
		{"fixed after a minute", IDQuickFix, []Run{ended("build", Failed, 0, 10), ended("build", Passed, 60, 10)}, true, "", 1},
		{"fixed after four minutes", IDQuickFix, []Run{ended("build", Failed, 0, 0), ended("build", Passed, 240, 0)}, false, "", 0.5},
		{"another command fixes nothing", IDQuickFix, []Run{ended("build", Failed, 0, 10), ended("test", Passed, 60, 10)}, false, "", 0},
		{"a quarter faster", IDSpringCleaning, append(many(10, Passed, 100), many(10, Passed, 75)...), true, TierBronze, 0.5},
		{"half the time", IDSpringCleaning, append(many(10, Passed, 100), many(10, Passed, 50)...), true, TierSilver, 1},
		{"too few runs to compare", IDSpringCleaning, append(many(5, Passed, 100), many(5, Passed, 10)...), false, "", 0},
		{"500 runs", IDGolemKeeper, many(500, Failed, 1), true, TierBronze, 0.25},
		{"499 runs", IDGolemKeeper, many(499, Failed, 1), false, "", 0.998},

		{"ten commits at once", IDFirstTry, commits(10, Passed), true, "", 1},
		{"a failed first build", IDFirstTry, slices.Concat(commits(5, Passed), commits(1, Failed), commits(5, Passed)[:4]), false, "", 0.5},
		{"a later pass is not the first", IDFirstTry, full("test"), false, "", 0},

		{"fast builds", IDUnderAMinute, many(10, Passed, 59), true, "", 1},
		{"ci runs are builds", IDUnderAMinute, []Run{ended("ci", Passed, 0, 30)}, false, "", 0.1},
		{"two minute builds", IDUnderAMinute, many(10, Passed, 120), false, "", 0.5},
		{"exactly a minute", IDUnderAMinute, many(10, Passed, 60), false, "", almost},
		{"only the latest count", IDUnderAMinute, append(many(20, Passed, 500), many(10, Passed, 20)...), true, "", 1},
		{"no builds", IDUnderAMinute, full("deploy"), false, "", 0},

		{"flaky then fifty passes", IDFlakeHunter, flaky(50), true, "", 1},
		{"a failure starts again", IDFlakeHunter, flaky(25, Failed, Passed), false, "", 0.5},
		{"never flaky", IDFlakeHunter, []Run{ended("build", Passed, 0, 1, image("Build", "web", Passed, 1))}, false, "", 0},
		{"steps without items", IDFlakeHunter, []Run{
			on(ended("ci", Failed, 0, 1, Step{Name: "lint", Result: Failed}), commit, ""),
			on(ended("ci", Passed, 1, 1, Step{Name: "lint", Result: Passed}), commit, ""),
			on(ended("ci", Passed, 2, 1, Step{Name: "lint", Result: Passed}), commit, ""),
		}, false, "", 0.02},

		{"night", IDNightOwl, []Run{ended("build", Failed, 3600, 1)}, true, "", 1},
		{"night is not early", IDEarlyBird, []Run{ended("build", Failed, 3600, 1)}, false, "", 0},
		{"early", IDEarlyBird, []Run{ended("build", Passed, 5*3600, 1)}, true, "", 1},
		{"six is late", IDEarlyBird, []Run{ended("build", Passed, 6*3600, 1)}, false, "", 0},

		{"thirty days", IDDailyDriver, daily(sequence(30)...), true, "", 1},
		{"a day off", IDDailyDriver, daily(0, 1, 2, 4, 5, 6, 6), false, "", 0.1},

		{"full house", IDFullHouse, full("build go", "test chart", "deploy"), true, "", 1},
		{"no deploy", IDFullHouse, full("build", "test", "lint"), false, "", 2.0 / 3},

		{"back after five", IDComeback, failures(5, many(1, Passed, 1)...), true, "", 1},
		{"back after four", IDComeback, failures(4, many(1, Passed, 1)...), false, "", 4.0 / 6},
		{"still failing", IDComeback, failures(9), false, "", 5.0 / 6},

		{"upgraded", IDUpToDate, []Run{on(ended("build", Passed, 0, 1), "", "1.0.0"), on(ended("build", Passed, 1, 1), "", "1.1.0")}, true, "", 1},
		{"one version", IDUpToDate, []Run{on(ended("build", Passed, 0, 1), "", "1.0.0"), ended("build", Passed, 1, 1)}, false, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := find(t, Achievements(tt.runs, time.UTC), tt.id)
			if a.Earned() != tt.earned || a.Tier != tt.tier || a.Progress != tt.progress {
				t.Errorf("%s = %+v, want earned %v, tier %q, progress %v", a.ID, a, tt.earned, tt.tier, tt.progress)
			}
		})
	}
}

// A saved version reaches the terminal without what could control it.
func TestUpToDateDropsUnprintableCharacters(t *testing.T) {
	runs := []Run{on(ended("build", Passed, 0, 1), "", "1.0.0\x1b[2J\n")}
	if a := find(t, Achievements(runs, time.UTC), IDUpToDate); a.Now != "on 1.0.0[2J" {
		t.Errorf("now = %q", a.Now)
	}
}

func TestAchievementHoursFollowTheZone(t *testing.T) {
	runs := []Run{ended("build", Passed, noon, 1)}
	zone := time.FixedZone("test", 13*60*60)
	if a := find(t, Achievements(runs, zone), IDNightOwl); !a.Earned() {
		t.Errorf("night owl = %+v", a)
	}
}

func ids(all []Achievement) []string {
	out := make([]string, 0, len(all))
	for _, a := range all {
		out = append(out, a.ID)
	}
	return out
}

func TestAchievementList(t *testing.T) {
	want := make([]string, 0, 14)
	want = append(want,
		"ten-in-a-row", "quick-fix", "spring-cleaning", "golem-keeper", "first-try", "under-a-minute",
		"flake-hunter", "night-owl", "early-bird", "daily-driver", "full-house", "comeback", "up-to-date",
	)
	if got := ids(Achievements(nil, time.UTC)); !reflect.DeepEqual(got, want) {
		t.Errorf("ids = %v, want %v", got, want)
	}
	all := AllAchievements(nil, time.UTC)
	if got := ids(all); !reflect.DeepEqual(got, append(want, "polyglot")) {
		t.Errorf("all ids = %v", got)
	}
	for _, a := range all {
		if a.Name == "" || a.About == "" || a.Group != GroupRuns || a.Earned() {
			t.Errorf("%s = %+v", a.ID, a)
		}
	}
}

func TestAllAchievements(t *testing.T) {
	in := func(repo string, runs []Run) []Run {
		for i := range runs {
			runs[i].Repo = repo
		}
		return runs
	}
	runs := slices.Concat(
		in("a", many(60, Failed, 1)), in("b", many(12, Passed, 1)),
		in("c", many(1, Passed, 1)), in("d", many(1, Passed, 1)), in("e", many(1, Passed, 1)),
	)
	all := AllAchievements(runs, time.UTC)
	if a := find(t, all, IDTenInARow); a.Tier != TierBronze || a.Now != "best 12" {
		t.Errorf("ten in a row = %+v", a)
	}
	// The repository with the most runs is the furthest, not the sum of all.
	if a := find(t, all, IDGolemKeeper); a.Now != "60" {
		t.Errorf("golem keeper = %+v", a)
	}
	if a := find(t, all, IDPolyglot); !a.Earned() || a.Now != "5 repositories" {
		t.Errorf("polyglot = %+v", a)
	}
}

func TestFurther(t *testing.T) {
	bronze := Achievement{}.tiered(10, streakGoals...)
	none := Achievement{}.tiered(9, streakGoals...)
	if !further(bronze, none) || further(none, bronze) {
		t.Errorf("a tier counts for more than progress: %+v, %+v", bronze, none)
	}
}

func TestPlural(t *testing.T) {
	tests := map[int]string{0: "0 images", 1: "1 image", 2: "2 images"}
	for n, want := range tests {
		if got := plural(n, "image", "images"); got != want {
			t.Errorf("plural(%d) = %q, want %q", n, got, want)
		}
	}
}
