package stats

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

// at is noon on a day of March 2026, after whatever scan(r, n) makes on the
// days before.
func at(n int) time.Time { return scan("r", n).At }

// packaged is a clean target with a number of packages.
func packaged(name string, packages int) Target {
	return Target{Name: name, Kind: KindImage, Packages: packages}
}

// image is a target whose findings were kept, with counts to match.
func imageTarget(name string, symbols bool, findings ...Finding) Target {
	t := Target{Name: name, Kind: KindImage, Symbols: symbols, Findings: append([]Finding{}, findings...)}
	for _, f := range findings {
		t.Counts.count(f.Severity)
		if f.Fixed != "" {
			t.Fixable++
		}
	}
	return t
}

var (
	critical = Finding{ID: "C", Package: "openssl", Severity: SeverityCritical, Fixed: "2"}
	high     = Finding{ID: "H", Package: "zlib", Severity: SeverityHigh}
	low      = Finding{ID: "L", Package: "zlib", Severity: SeverityLow}
)

func TestSummarizeSecurityWithoutScans(t *testing.T) {
	got := SummarizeSecurity(nil, nil, time.Time{}, at(1))
	if got.Scans+got.Targets+len(got.History)+len(got.Sizes)+got.Coverage.Images != 0 || got.HasFindings || !got.Freshness.Last.IsZero() {
		t.Errorf("summary = %+v, want an empty one", got)
	}
	if got.FixableShare() != 0 || got.SymbolShare() != 0 || got.Coverage.Share() != 0 {
		t.Error("shares of nothing are not 0")
	}
}

func TestSummarizeSecurity(t *testing.T) {
	// The scans are out of order, to show that they are sorted.
	first := scan("r", 1, imageTarget("web", true, critical, high), imageTarget("api", false, low))
	first.Targets[0].Packages, first.DB = 40, at(1).Add(-time.Hour)
	last := scan("r", 5, imageTarget("web", true, high, low))
	last.Targets[0].Packages, last.DB = 30, at(3)
	scans := []Scan{last, first, scan("r", 3, imageTarget("web", true, critical, high))}

	got := SummarizeSecurity(scans, nil, time.Time{}, at(8))

	want := SecuritySummary{
		Scans: 3, HasFindings: true,
		Open: Counts{High: 1, Low: 2},
		History: []OpenPoint{
			{at(1), Counts{Critical: 1, High: 1, Low: 1}},
			{at(3), Counts{Critical: 1, High: 1, Low: 1}},
			{at(5), Counts{High: 1, Low: 2}},
		},
		MostVulnerable: []TargetRisk{
			{"r", KindImage, "web", Counts{High: 1, Low: 1}},
			{"r", KindImage, "api", Counts{Low: 1}},
		},
		TimeToFix: []FixTime{{SeverityCritical, 4, 1}},
		Oldest:    got.Oldest,
		New:       1, Fixed: 1,
		WorstPackages: []PackageRisk{{"zlib", Counts{High: 1, Low: 2}}},
		Freshness:     Freshness{Last: at(5), Age: 3 * day, DBAge: 2 * day, DBKnown: true},
		Sizes:         []TargetSize{{"r", KindImage, "web", 40, 30}},
		WithSymbols:   1, Targets: 2,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("summary = %+v\nwant %+v", got, want)
	}
	if o := got.Oldest; o == nil || o.Finding != low || o.Target != "api" || !o.First.Equal(at(1)) {
		t.Errorf("oldest = %+v, want the low finding of api from day 1", o)
	}
	if got.FixableShare() != 0 || got.SymbolShare() != 0.5 {
		t.Errorf("shares = %v %v, want 0 and 0.5", got.FixableShare(), got.SymbolShare())
	}
}

func TestSummarizeSecurityOfAPeriod(t *testing.T) {
	scans := []Scan{
		scan("r", 1, imageTarget("web", true, critical)),
		scan("r", 2, imageTarget("web", true, high)),
		scan("r", 6, imageTarget("web", true, high)),
	}

	got := SummarizeSecurity(scans, nil, at(4), at(6))

	if got.Scans != 1 || len(got.History) != 1 || got.New != 0 || got.Fixed != 0 || got.TimeToFix != nil {
		t.Errorf("summary = %+v, want one scan and nothing new or fixed", got)
	}
	if got.Open != (Counts{High: 1}) || got.Oldest == nil || !got.Oldest.First.Equal(at(2)) {
		t.Errorf("open = %+v %+v, want what is open now", got.Open, got.Oldest)
	}
	if got.Freshness.DBKnown {
		t.Error("the age of an unknown database is known")
	}
}

func TestSummarizeSecurityWithoutFindings(t *testing.T) {
	kept := Target{Name: "web", Kind: KindImage, Counts: Counts{High: 2}, Fixable: 1}
	got := SummarizeSecurity([]Scan{scan("r", 1, kept)}, nil, time.Time{}, at(1))

	if got.HasFindings || got.Oldest != nil || got.TimeToFix != nil || got.WorstPackages != nil ||
		got.New != 0 || got.Fixed != 0 {
		t.Errorf("summary = %+v, want nothing about single findings", got)
	}
	if got.Open != kept.Counts || got.Fixable != 1 || got.FixableShare() != 0.5 || len(got.MostVulnerable) != 1 {
		t.Errorf("summary = %+v, want what the counts tell", got)
	}
}

func TestNewAndFixed(t *testing.T) {
	clean := imageTarget("web", true)
	summaryClean := Target{Name: "web", Kind: KindImage, Symbols: true}
	tests := []struct {
		name       string
		scans      []Scan
		new, fixed int
	}{
		{"the first scan is where it starts", []Scan{scan("r", 1, imageTarget("web", true, high))}, 0, 0},
		{"appears", []Scan{scan("r", 1, clean), scan("r", 2, imageTarget("web", true, high))}, 1, 0},
		{"gone", []Scan{scan("r", 1, imageTarget("web", true, high)), scan("r", 2, clean)}, 0, 1},
		{"gone by zero counts", []Scan{scan("r", 1, imageTarget("web", true, high)), scan("r", 2, summaryClean)}, 0, 1},
		{"comes back and goes again", []Scan{
			scan("r", 1, imageTarget("web", true, high)), scan("r", 2, clean),
			scan("r", 3, imageTarget("web", true, high)), scan("r", 4, clean),
		}, 1, 2},
		{"fixed with both symbols is one fix", []Scan{
			scan("r", 1, imageTarget("web", false, high)), scan("r", 2, imageTarget("web", true, high)),
			scan("r", 3, imageTarget("web", false)), scan("r", 4, clean),
		}, 0, 1},
		{"other symbols are not a fix", []Scan{
			scan("r", 1, imageTarget("web", false, high)), scan("r", 2, clean),
		}, 0, 0},
		{"other symbols are not new", []Scan{
			scan("r", 1, imageTarget("web", false)), scan("r", 2, imageTarget("web", true, high)),
		}, 0, 0},
		{"still there with the latest symbols", []Scan{
			scan("r", 1, imageTarget("web", false, high)), scan("r", 2, imageTarget("web", true, high)),
			scan("r", 3, imageTarget("web", false)), scan("r", 4, imageTarget("web", true, high)),
		}, 0, 0},
		{"gone with the latest symbols", []Scan{
			scan("r", 1, imageTarget("web", false, high)), scan("r", 2, imageTarget("web", true, high)),
			scan("r", 3, clean),
		}, 0, 1},
		{"the same finding in two targets", []Scan{
			scan("r", 1, imageTarget("web", true, high), imageTarget("api", true, high)),
			scan("r", 2, clean, imageTarget("api", true)),
		}, 0, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SummarizeSecurity(tt.scans, nil, time.Time{}, at(9))
			if got.New != tt.new || got.Fixed != tt.fixed {
				t.Errorf("new, fixed = %d, %d, want %d, %d", got.New, got.Fixed, tt.new, tt.fixed)
			}
		})
	}
}

func TestFixes(t *testing.T) {
	scans := []Scan{
		scan("r", 1, imageTarget("web", false, critical, high)), scan("r", 2, imageTarget("web", true, critical)),
		scan("r", 3, imageTarget("web", false, high)), scan("r", 5, imageTarget("web", true)),
		scan("r", 6, imageTarget("web", false)),
	}

	fixes := Fixes(Lifecycles(scans))
	got := make([]string, 0, len(fixes))
	for _, f := range fixes {
		got = append(got, fmt.Sprintf("%s %s %s %s", f.Repo, f.Target, f.Finding.ID, f.Took()))
	}

	// Both are timed with the scans of one Symbols value.
	want := []string{"r web C 48h0m0s", "r web H 120h0m0s"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("fixes = %q, want %q", got, want)
	}
}

func TestTimeToFix(t *testing.T) {
	fix := func(severity string, days int) Fix {
		return Fix{Finding: Finding{Severity: severity}, First: at(1), Gone: at(1 + days)}
	}
	got := timeToFix([]Fix{
		fix(SeverityLow, 1), fix("odd", 6), fix(SeverityCritical, 2), fix(SeverityCritical, 5),
	})
	want := []FixTime{{SeverityCritical, 3.5, 2}, {SeverityLow, 1, 1}, {SeverityUnknown, 6, 1}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("times = %+v, want %+v", got, want)
	}
}

func TestCountsCount(t *testing.T) {
	var got Counts
	for _, severity := range append([]string{"odd"}, severities...) {
		got.count(severity)
	}
	if want := (Counts{1, 1, 1, 1, 1, 2}); got != want {
		t.Errorf("counts = %+v, want %+v", got, want)
	}
	if got.minus(got) != (Counts{}) {
		t.Error("counts less themselves are not zero")
	}
}

func TestWorstPackages(t *testing.T) {
	open := func(pkg, severity string) Lifecycle {
		return Lifecycle{Finding: Finding{Package: pkg, Severity: severity}}
	}
	closed := open("gone", SeverityCritical)
	closed.Gone = at(2)

	got := worstPackages([]Lifecycle{
		open("b", SeverityLow), open("a", SeverityLow), open("z", SeverityHigh),
		open("two", SeverityLow), open("two", SeverityLow), closed,
	})

	want := []PackageRisk{
		{"two", Counts{Low: 2}}, {"z", Counts{High: 1}}, {"a", Counts{Low: 1}}, {"b", Counts{Low: 1}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("packages = %+v, want %+v", got, want)
	}
}

func TestCover(t *testing.T) {
	built := func(repo string, day int, step, result string, names ...string) Run {
		s := Step{Name: step}
		for _, name := range names {
			s.Items = append(s.Items, Item{Kind: KindImage, Name: name, Result: result})
		}
		s.Items = append(s.Items, Item{Kind: "project", Name: "lib", Result: Passed})
		return Run{Repo: repo, At: at(day), Steps: []Step{s}}
	}
	const step = "Build container images"
	runs := []Run{
		built("r", 2, step, Passed, "web", "api", "base"),
		built("r", 3, step, Passed, "web"),
		built("r", 3, step, Failed, "broken"),
		built("r", 3, "Push images to registry", Passed, "pushed"),
		built("s", 3, step, Passed, "web"),
		built("r", 1, step, Passed, "old"),
		built("r", 9, step, Passed, "later"),
	}
	scans := []Scan{
		scan("r", 1, imageTarget("api", true)),
		scan("r", 4, imageTarget("web", true), imageTarget("registry.example/base", true), Target{Name: "api", Kind: KindRepo}),
	}

	got := Cover(scans, runs, at(1), at(5))

	want := Coverage{Images: 4, Missing: []Image{{"r", "api"}, {"s", "web"}}}
	if !reflect.DeepEqual(got, want) || got.Scanned() != 2 || got.Share() != 0.5 {
		t.Errorf("coverage = %+v, want %+v", got, want)
	}
	if all := Cover(scans, runs, time.Time{}, time.Time{}); all.Images != 6 {
		t.Errorf("images of all time = %d, want 6", all.Images)
	}
}

func TestSizes(t *testing.T) {
	scans := []Scan{
		scan("r", 1, packaged("web", 0), packaged("api", 10)),
		scan("r", 2, packaged("web", 8)),
		scan("r", 3, packaged("web", 6), packaged("api", 0), packaged("none", 0)),
	}
	want := []TargetSize{{"r", KindImage, "api", 10, 10}, {"r", KindImage, "web", 8, 6}}
	if got := Sizes(scans); !reflect.DeepEqual(got, want) {
		t.Errorf("sizes = %+v, want %+v", got, want)
	}
}
