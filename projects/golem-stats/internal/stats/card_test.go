package stats

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

var cardNow = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

// cardRuns are runs of the period and of the one before it, with failures,
// stops and reruns.
func cardRuns() []Run {
	const n = 60
	runs := make([]Run, 0, n)
	for i := range n {
		r := finishedCI(fmt.Sprint(i), cardNow.Add(time.Duration(i-60)*24*time.Hour), 90, Passed)
		r.Steps = []Step{{Name: "build", Seconds: 60, Result: Passed}, {Name: "a very long job name that does not fit anywhere", Start: 60, Seconds: 30, Result: Passed}}
		switch i % 10 {
		case 3:
			r.Result, r.Steps[0].Result = Failed, Failed
		case 5:
			r.Result = Stopped
		case 7:
			r.Attempt = 2
		}
		runs = append(runs, r)
	}
	return runs
}

// cardScans are two scans: the second lost the critical finding and packages.
func cardScans(withFindings bool) []Scan {
	high := Finding{ID: "CVE-2026-1", Severity: SeverityHigh, Package: "openssl", Version: "1", Fixed: "2"}
	critical := Finding{ID: "CVE-2026-2", Severity: SeverityCritical, Package: "zlib", Version: "1", Fixed: "2"}
	scan := func(age time.Duration, packages int, findings ...Finding) Scan {
		var counts Counts
		for _, f := range findings {
			counts.count(f.Severity)
		}
		counts.Negligible, counts.Unknown = 1, 2
		t := Target{Name: "web", Kind: KindImage, Symbols: true, Packages: packages, Counts: counts, Fixable: len(findings)}
		if withFindings {
			t.Findings = findings
		}
		at := cardNow.Add(-age)
		return Scan{Schema: ScanSchema, Repo: "github.com/a/b", Source: SourceCI, At: at, DB: at.Add(-time.Hour), Targets: []Target{t}}
	}
	return []Scan{scan(48*time.Hour, 100, high, critical), scan(3*time.Hour, 80, high)}
}

func wellFormed(t *testing.T, svg string) {
	t.Helper()
	for dec := xml.NewDecoder(strings.NewReader(svg)); ; {
		if _, err := dec.Token(); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			t.Fatalf("not valid XML: %v\n%s", err, svg)
		}
	}
}

// cardText is what a card says, without its markup.
func cardText(t *testing.T, svg string) string {
	t.Helper()
	wellFormed(t, svg)
	var words []string
	for dec := xml.NewDecoder(strings.NewReader(svg)); ; {
		token, err := dec.Token()
		if err != nil {
			return strings.Join(words, " ")
		}
		if data, ok := token.(xml.CharData); ok {
			words = append(words, strings.Fields(string(data))...)
		}
	}
}

func TestCardContent(t *testing.T) {
	const (
		row          = "Security 1 high, 3 other 1 of 4 fixable · scanned 3h ago"
		sections     = "Reliability and time"
		findingStats = "New and fixed"
	)
	// CI can never earn two of the run achievements and one of the scans.
	everyRun := len(Achievements(nil, time.UTC)) - 2
	everything := len(CollectAchievements(nil, cardScans(true), time.UTC, false)) - len(notInCI)
	counts := len(CollectAchievements(nil, cardScans(false), time.UTC, false)) - len(notInCI)
	tests := []struct {
		name         string
		scans        []Scan
		content      CICard
		badges       int
		want, absent []string
	}{
		{
			name: "summary without scans", content: CardSummary, badges: everyRun,
			want:   []string{"Achievements", "Ten in a row"},
			absent: []string{"Security", "Clean sweep", sections, "Full house", "Up to date"},
		},
		{
			name: "summary", content: CardSummary, scans: cardScans(true), badges: everything,
			want:   []string{row, "Exterminator", "Fresh eyes"},
			absent: []string{sections, "Open findings", "cut your typical run", "Full house", "Up to date", "Fully covered"},
		},
		{
			name: "full without scans", content: CardFull, badges: everyRun,
			want:   []string{sections, "a run between midnight and 4am"},
			absent: []string{"Security", "Open findings", "Clean sweep"},
		},
		{
			name: "full", content: CardFull, scans: cardScans(true), badges: everything,
			want: []string{
				row, "Open findings 1 high, 1 negligible, 2 unknown", "from 5 to 4 open in 2 scans", "Fixable 1 of 4 (25%)",
				findingStats + " 0 new, 1 fixed", "median critical 1.9 days (1 fixed)", "Oldest open CVE-2026-1 high openssl in web image, first seen 2d ago",
				"Worst packages openssl 1 high", "Most vulnerable web image", "SBOM packages web image 80, first 100",
				"Last scan 3h ago, database 1h old at that scan, 2 scans", "Scan coverage not available", "With symbols 1 of 1 target (100%)",
				sections, "runs that passed on a rerun: 3", "in failed runs", "from a failure to the next pass",
				"runs (10%), typically after 1m 30s", "typical run 1m 30s (was 1m 30s)", "Deploys none",
				"Runs by hour", "most at 00:00", "Runs by weekday", "Step share of a typical passing run", "67% 1m 00s",
				"By gol version no passing run", "cut your typical run",
			},
			absent: []string{"build, test, deploy on one commit", "upgrade gol", "a week's images"},
		},
		{
			name: "full without findings", content: CardFull, scans: cardScans(false), badges: counts,
			want:   []string{"Open findings", "Most vulnerable web image", "SBOM packages", "Clean sweep"},
			absent: []string{findingStats, "Time to fix", "Oldest open", "Worst packages", "Exterminator"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svg := Card(cardRuns(), tt.scans, tt.content, cardNow)
			text := cardText(t, svg)
			for _, want := range tt.want {
				if !strings.Contains(text, want) {
					t.Errorf("lacks %q:\n%s", want, text)
				}
			}
			for _, absent := range tt.absent {
				if strings.Contains(text, absent) {
					t.Errorf("has %q:\n%s", absent, text)
				}
			}
			if got := strings.Count(svg, `d="`+badgeFrame); got != tt.badges {
				t.Errorf("%d badges, want %d", got, tt.badges)
			}
		})
	}
}

// Everything is within the card, which is as high as what it holds.
func TestCardHeight(t *testing.T) {
	heights := make([]int, 0, 2)
	for _, content := range []CICard{CardSummary, CardFull} {
		var svg struct {
			Height int `xml:"height,attr"`
			Texts  []struct {
				Y float64 `xml:"y,attr"`
			} `xml:"text"`
		}
		if err := xml.Unmarshal([]byte(Card(cardRuns(), cardScans(true), content, cardNow)), &svg); err != nil {
			t.Fatal(err)
		}
		lowest := 0.0
		for _, text := range svg.Texts {
			lowest = max(lowest, text.Y)
		}
		if below := float64(svg.Height) - lowest; below < 8 || below > 2*cardPad {
			t.Errorf("%s: %v below the lowest text", content, below)
		}
		heights = append(heights, svg.Height)
	}
	if heights[0] >= heights[1] {
		t.Errorf("heights = %v, want the full card higher", heights)
	}
}

func TestCardSectionTexts(t *testing.T) {
	day1 := cardNow.AddDate(0, 0, -1)
	before := cardNow.AddDate(0, 0, -40)
	tests := []struct {
		name string
		got  piece
		want string
	}{
		{"no rerun", rerunsPiece(0), "no run passed on a rerun"},
		{"nothing lost", lostPiece(0), "none, no run failed"},
		{"no recovery", recoveryPiece(Reliability{}), "no failed run was followed by a pass"},
		{"none stopped", stoppedPiece(Reliability{}), "no run was stopped"},
		{"nothing fixed", timeToFixPiece(nil), "nothing was fixed in the period"},
		{"no period before", trendPiece(nil, cardNow), "not available, no runs in the period before"},
		{
			"nothing passed now", trendPiece([]Run{finishedCI("1", before, 60, Passed), finishedCI("2", day1, 60, Failed)}, cardNow),
			"no passing run (was 1m 00s), 0% passed (was 100%), over 30 days",
		},
		{"deploys", deploysPiece(Deploys{Count: 2, PerWeek: .5, Gaps: 1, Gap: 30}), "2, 0.5 a week, typically 30.0s after a build"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got.text != tt.want {
				t.Errorf("text = %q, want %q", tt.got.text, tt.want)
			}
		})
	}
}

// A section with nothing to show says so.
func TestCardEmptySections(t *testing.T) {
	var c card
	s := SummarizeSecurity([]Scan{{At: cardNow, Targets: []Target{{Name: "web", Findings: []Finding{}}}}}, nil, time.Time{}, cardNow)
	c.securitySection(s)
	c.securityRow(s)
	c.busiest(Busiest{})
	c.stepShare(nil)
	c.versions(nil)
	text := cardText(t, "<svg>"+c.String()+"</svg>")
	for _, want := range []string{
		"nothing open", "needs two scans", "Fixable none open", "Oldest open none open", "Worst packages none open",
		"tell no number of packages", "database age unknown", "just now", "no runs in the period", "no passing run has steps",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("lacks %q: %s", want, text)
		}
	}
}

func TestCardLongLists(t *testing.T) {
	rows := make([]listRow, fullList+2)
	for i := range rows {
		rows[i] = listRow{name: fmt.Sprint("row", i)}
	}
	var c card
	c.list("List", "", rows)
	c.versions([]VersionTiming{{Version: "1.0.0", Runs: 1, Typical: 1}, {Version: "2.0.0", Runs: 2, Typical: 2}})
	c.stepShare([]StepTiming{{Name: "build", Seconds: 1, Share: 1, Parallelism: 2.5}})
	text := cardText(t, "<svg>"+c.String()+"</svg>")
	for _, want := range []string{"row4 and 2 more", "2.0.0 2.0s typical of 2 runs 1.0.0", "100% 1.0s 2.5 at once"} {
		if !strings.Contains(text, want) {
			t.Errorf("lacks %q: %s", want, text)
		}
	}
	if strings.Contains(text, "row5") {
		t.Errorf("list is not cut: %s", text)
	}
}

func TestWrap(t *testing.T) {
	tests := []struct {
		name   string
		pieces []piece
		want   [][]piece
	}{
		{"nothing", nil, nil},
		{"one colour is one piece", []piece{{"a", "one"}, {"a", "two"}}, [][]piece{{{"a", "one two"}}}},
		{"breaks between words", []piece{{"a", "one two"}, {"b", "three"}}, [][]piece{{{"a", "one two"}}, {{"b", "three"}}}},
		{"cuts a long word", []piece{{"a", "abcdefghijkl"}}, [][]piece{{{"a", "abcdefg…"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := wrap(tt.pieces, 8); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrap = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestStandingAndNext(t *testing.T) {
	tiers := []string{TierBronze, TierSilver}
	tests := []struct {
		name           string
		a              Achievement
		standing, next string
	}{
		{"on the way", Achievement{About: "about", Progress: .5}, "50%", "about"},
		{"earned", Achievement{About: "about", Progress: 1}, "earned", "about"},
		{"a tier", Achievement{Tiers: tiers, Tier: TierBronze}, TierBronze, "next: " + TierSilver},
		{"every tier", Achievement{Tiers: tiers, Tier: TierSilver, Progress: 1}, TierSilver, "every tier earned"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, n := standing(tt.a), next(tt.a); got != tt.standing || n != tt.next {
				t.Errorf("standing, next = %q, %q, want %q, %q", got, n, tt.standing, tt.next)
			}
		})
	}
}

func TestAge(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{time.Second, "just now"},
		{5 * time.Minute, "5m ago"},
		{5 * time.Hour, "5h ago"},
		{50 * time.Hour, "2d ago"},
	}
	for _, tt := range tests {
		if got := ago(tt.d); got != tt.want {
			t.Errorf("ago(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestSaveCIDrawsTheSavedScans(t *testing.T) {
	dir := t.TempDir()
	if err := SaveCIScans(dir, cardScans(true), DetailFull); err != nil {
		t.Fatal(err)
	}
	if err := SaveCI(dir, cardRuns(), CardFull, cardNow); err != nil {
		t.Fatal(err)
	}
	card, err := os.ReadFile(filepath.Join(dir, CICardFile))
	if err != nil || !strings.Contains(cardText(t, string(card)), "Worst packages openssl") {
		t.Errorf("card = %s, %v", card, err)
	}
}

// The card shows no earned dates, so none are worked out for it, which takes a
// while on a long history.
func TestCardAchievementsAreNotDated(t *testing.T) {
	tests := []struct {
		name  string
		scans []Scan
	}{
		{name: "of runs"},
		{name: "of runs and scans", scans: []Scan{scanIn(repoA, 1, imageTarget("web", true))}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			all := cardAchievements(passing(repoA, 0, 12), tt.scans, time.UTC)
			if !slices.ContainsFunc(all, Achievement.Earned) {
				t.Fatal("nothing is earned, so nothing could have been dated")
			}
			for _, a := range all {
				if !a.EarnedAt.IsZero() {
					t.Errorf("%s was dated %v", a.ID, a.EarnedAt)
				}
			}
		})
	}
}
