package stats

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"
)

// scansWith is one scan of the web image on each of the days of 2026, from
// January 1, with what of returns for it.
func scansWith(n int, of func(i int) Target) []Scan {
	out := make([]Scan, n)
	for i := range out {
		out[i] = scan("h/a", i+1, of(i))
	}
	return out
}

func always(t Target) func(int) Target { return func(int) Target { return t } }

// untold is a target of which the findings were not kept.
func untold(c Counts) Target { return Target{Name: "web", Kind: KindImage, Counts: c} }

func withDB(scans []Scan, age time.Duration) []Scan {
	for i := range scans {
		scans[i].DB = scans[i].At.Add(-age)
	}
	return scans
}

// buildOn is a build of the images on a day of 2026, counted from January 1.
func buildOn(day int, images ...string) Run {
	r := ended("build", Passed, 0, 1)
	r.At = onDay(day).Add(time.Hour)
	for _, name := range images {
		r.Steps = append(r.Steps, image("Build", name, Passed, 1))
	}
	return r
}

func builds(n int) []Run {
	out := make([]Run, n)
	for i := range out {
		out[i] = buildOn(i + 1)
	}
	return out
}

// fixedFindings is a scan with n findings and one without them.
func fixedFindings(n int) []Scan {
	findings := make([]Finding, n)
	for i := range findings {
		findings[i] = Finding{ID: fmt.Sprint(i), Package: "p", Severity: SeverityLow}
	}
	return []Scan{
		scan("h/a", 1, imageTarget("web", true, findings...)),
		scan("h/a", 2, imageTarget("web", true)),
	}
}

func criticalFixedAfter(d time.Duration) []Scan {
	s := []Scan{
		scan("h/a", 1, imageTarget("web", true, critical)),
		scan("h/a", 1, imageTarget("web", true)),
	}
	s[1].At = s[1].At.Add(d)
	return s
}

func TestSecurityAchievements(t *testing.T) {
	clean := always(imageTarget("web", true))
	waiting := always(imageTarget("web", true, critical))
	unfixable := always(imageTarget("web", true, high))
	sizes := func(first, latest int) []Scan {
		return []Scan{scan("h/a", 1, packaged("web", first)), scan("h/a", 2, packaged("web", latest))}
	}
	scanWeb := func(day int) []Scan { return []Scan{scan("h/a", day, imageTarget("reg.io/h/web", true))} }
	tests := []struct {
		name, id string
		scans    []Scan
		runs     []Run
		earned   bool
		tier     string
		progress float64
	}{
		{name: "nothing bad", id: IDCleanSweep, scans: scansWith(1, always(imageTarget("web", true, low))), earned: true, progress: 1},
		{name: "a high", id: IDCleanSweep, scans: scansWith(1, unfixable)},
		{
			name: "another target still has a high", id: IDCleanSweep,
			scans: []Scan{scan("h/a", 1, imageTarget("api", true, high)), scan("h/a", 2, imageTarget("web", true, low))},
		},
		{
			name: "every target clean in its latest scan", id: IDCleanSweep, earned: true, progress: 1,
			scans: []Scan{
				scan("h/a", 1, imageTarget("api", true, high)), scan("h/a", 2, imageTarget("web", true, low)),
				scan("h/a", 3, imageTarget("api", true, low)),
			},
		},
		{name: "once is enough", id: IDCleanSweep, scans: append(scansWith(1, clean), scan("h/a", 2, imageTarget("web", true, high))), earned: true, progress: 1},

		{name: "thirty days", id: IDCleanStreak, scans: scansWith(30, unfixable), earned: true, progress: 1},
		{name: "a critical starts again", id: IDCleanStreak, scans: scansWith(30, func(i int) Target {
			if i == 15 {
				return imageTarget("web", true, critical)
			}
			return imageTarget("web", true)
		}), progress: 0.5},
		{name: "one day counts once", id: IDCleanStreak, scans: []Scan{scansWith(1, clean)[0], scansWith(1, clean)[0]}, progress: 1.0 / 30},

		{name: "gone in a day", id: IDPatchTuesday, scans: criticalFixedAfter(24 * time.Hour), earned: true, progress: 1},
		{name: "gone in two", id: IDPatchTuesday, scans: criticalFixedAfter(48 * time.Hour), progress: 0.5},
		{name: "not a critical", id: IDPatchTuesday, scans: fixedFindings(1)},

		{name: "nothing to fix", id: IDZeroDayZero, scans: scansWith(5, unfixable), earned: true, progress: 1},
		{name: "a fix may wait a week", id: IDZeroDayZero, scans: scansWith(8, waiting), earned: true, progress: 1},
		{name: "overdue ends the row", id: IDZeroDayZero, scans: []Scan{
			scan("h/a", 1, imageTarget("web", true, critical)),
			scan("h/a", 10, imageTarget("web", true, critical)),
			scan("h/a", 11, imageTarget("web", true, critical)),
			scan("h/a", 12, imageTarget("web", true)),
		}, progress: 0.2},
		{name: "age survives a change of symbols", id: IDZeroDayZero, scans: []Scan{
			scan("h/a", 1, imageTarget("web", true, critical)),
			scan("h/a", 10, imageTarget("web", false, critical)),
			scan("h/a", 11, imageTarget("web", true, critical)),
		}, progress: 0.2},
		{name: "untold scans count for nothing", id: IDZeroDayZero, scans: append(scansWith(2, clean),
			scan("h/a", 3, untold(Counts{High: 1}))), progress: 0.4},

		{name: "99 fixed", id: IDExterminator, scans: fixedFindings(99), progress: 0.99},
		{name: "100 fixed", id: IDExterminator, scans: fixedFindings(100), earned: true, tier: TierBronze, progress: 0.2},
		{name: "1000 fixed", id: IDExterminator, scans: fixedFindings(1000), earned: true, tier: TierGold, progress: 1},

		{name: "a quarter less", id: IDDiet, scans: sizes(100, 75), earned: true, progress: 1},
		{name: "an eighth less", id: IDDiet, scans: sizes(80, 70), progress: 0.5},
		{name: "grown", id: IDDiet, scans: sizes(70, 80)},

		{name: "thirty build days", id: IDWatchful, scans: scansWith(30, clean), runs: builds(30), earned: true, progress: 1},
		{name: "a build day without a scan", id: IDWatchful, scans: scansWith(15, clean), runs: builds(30), progress: 0.5},
		{name: "days without a build do not matter", id: IDWatchful, scans: scansWith(30, clean), runs: []Run{buildOn(1), buildOn(1), buildOn(9)}, progress: 2.0 / 30},
		{name: "tests are no builds", id: IDWatchful, scans: scansWith(1, clean), runs: []Run{ended("test", Passed, 0, 1)}},

		// January 5, 2026 is a Monday.
		{name: "scanned in the week", id: IDFullyCovered, scans: scanWeb(11), runs: []Run{buildOn(5, "web")}, earned: true, progress: 1},
		{name: "scanned a week later", id: IDFullyCovered, scans: scanWeb(12), runs: []Run{buildOn(5, "web")}},
		{name: "half", id: IDFullyCovered, scans: scanWeb(6), runs: []Run{buildOn(5, "web", "api")}, progress: 0.5},
		{name: "one good week", id: IDFullyCovered, scans: scanWeb(13), runs: []Run{buildOn(5, "web", "api"), buildOn(13, "web")}, earned: true, progress: 1},
		{name: "ci runs name no image", id: IDFullyCovered, scans: scanWeb(5), runs: []Run{ended("ci", Passed, int(onDay(5).Unix()), 1)}},

		{name: "twenty fresh", id: IDFreshEyes, scans: withDB(scansWith(20, clean), 72*time.Hour), earned: true, progress: 1},
		{name: "an old database", id: IDFreshEyes, scans: withDB(scansWith(20, clean), 73*time.Hour)},
		{name: "an unknown database", id: IDFreshEyes, scans: append(withDB(scansWith(10, clean), time.Hour), scan("h/a", 11, imageTarget("web", true))), progress: 0.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := find(t, SecurityAchievements(tt.scans, tt.runs, time.UTC), tt.id)
			if a.Earned() != tt.earned || a.Tier != tt.tier || a.Progress != tt.progress {
				t.Errorf("%s = %+v, want earned %v, tier %q, progress %v", a.ID, a, tt.earned, tt.tier, tt.progress)
			}
		})
	}
}

func securityIDs(withFindings bool) []string {
	out := []string{"clean-sweep", "clean-streak"}
	if withFindings {
		out = append(out, "patch-tuesday", "zero-day-zero", "exterminator")
	}
	return append(out, "diet", "watchful", "fully-covered", "fresh-eyes")
}

func TestSecurityAchievementList(t *testing.T) {
	summary := []Scan{scan("h/a", 1, untold(Counts{High: 1}))}
	full := []Scan{scan("h/b", 1, imageTarget("web", true))}
	tests := []struct {
		name  string
		scans []Scan
		want  []string
	}{
		{"no scans", nil, securityIDs(false)},
		{"counts only", summary, securityIDs(false)},
		{"findings", full, securityIDs(true)},
		{"findings in one repository", slices.Concat(summary, full), securityIDs(true)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, got := range [][]Achievement{
				SecurityAchievements(tt.scans, nil, time.UTC),
				AllSecurityAchievements(tt.scans, nil, time.UTC),
			} {
				if !reflect.DeepEqual(ids(got), tt.want) {
					t.Errorf("ids = %v, want %v", ids(got), tt.want)
				}
				for _, a := range got {
					if a.Name == "" || a.About == "" || a.Group != GroupSecurity {
						t.Errorf("%s = %+v", a.ID, a)
					}
				}
			}
		})
	}
}

func TestAllSecurityAchievementsTakeTheBestRepository(t *testing.T) {
	scans := make([]Scan, 0, 4)
	scans = append(scans,
		scan("h/a", 1, packaged("web", 100)),
		scan("h/b", 2, packaged("web", 100)),
		scan("h/b", 3, packaged("web", 50)),
	)
	// The same name in two repositories is two targets.
	if a := find(t, AllSecurityAchievements(scans, nil, time.UTC), IDDiet); a.Now != "50%" {
		t.Errorf("diet = %+v", a)
	}
	runs := []Run{buildOn(5, "web")}
	runs[0].Repo = "h/b"
	scans = append(scans, scan("h/a", 5, packaged("web", 100)))
	if a := find(t, AllSecurityAchievements(scans, runs, time.UTC), IDFullyCovered); a.Earned() {
		t.Errorf("a scan of another repository covers nothing: %+v", a)
	}
}

func TestCollectAchievements(t *testing.T) {
	for _, all := range []bool{false, true} {
		want := ids(Achievements(nil, time.UTC))
		if all {
			want = ids(AllAchievements(nil, time.UTC))
		}
		want = append(want, securityIDs(false)...)
		if got := ids(CollectAchievements(nil, nil, time.UTC, all)); !reflect.DeepEqual(got, want) {
			t.Errorf("all %v: ids = %v, want %v", all, got, want)
		}
	}
}

func TestWeeksFollowTheZone(t *testing.T) {
	zone := time.FixedZone("test", 13*60*60)
	// Noon UTC on Sunday is Monday in the zone.
	got := weekOf(time.Date(2026, 1, 11, 12, 0, 0, 0, time.UTC), zone)
	if want := time.Date(2026, 1, 12, 0, 0, 0, 0, zone); !got.Equal(want) {
		t.Errorf("week = %v, want %v", got, want)
	}
}
