package stats

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// churnTarget is a target with some of a few findings, so that scan after scan
// they come and go. Now and then it tells only how many there are.
func (g generator) churnTarget(symbols bool) Target {
	var findings []Finding
	for _, id := range []string{"A", "B", "C"} {
		if g.IntN(2) == 0 {
			continue
		}
		f := Finding{ID: id, Package: "p", Severity: g.pick(SeverityCritical, SeverityCritical, SeverityLow)}
		if g.IntN(3) == 0 {
			f.Fixed = "2"
		}
		findings = append(findings, f)
	}
	t := imageTarget(g.pick("web", "web", "api"), symbols, findings...)
	if g.IntN(8) == 0 {
		t.Findings = nil
	}
	return t
}

// churn is scans, oldest first, that open, fix and supersede findings all the
// time. Many are of the same time as the one before, some tell no time, and one
// may have a target twice.
func (g generator) churn(scans int) []Scan {
	at, symbols := onDay(1), true
	out := make([]Scan, scans)
	untimed := g.IntN(3)
	for i := range out {
		at = at.Add(time.Duration(g.IntN(3)*g.IntN(5)) * day / 2)
		if g.IntN(4) == 0 {
			symbols = !symbols
		}
		out[i] = Scan{Schema: ScanSchema, Repo: g.pick(repoA, repoA, repoB), At: at}
		if i < untimed {
			out[i].At = time.Time{}
		}
		for range 1 + g.IntN(2) {
			out[i].Targets = append(out[i].Targets, g.churnTarget(symbols != (g.IntN(8) == 0)))
		}
	}
	return out
}

// ratedTotals is what the achievements about single findings are rated from,
// worked out from all the scans at once.
func ratedTotals(scans []Scan) (fixed, fast int, row string) {
	lifecycles := Lifecycles(scans)
	fixes := Fixes(lifecycles)
	quick := map[identity]bool{}
	for _, f := range fixes {
		if patchTuesdayAchievement([]Fix{f}).Earned() {
			id := identity{targetKey{f.Repo, f.Kind, f.Target}, findingKey{f.Finding.ID, f.Finding.Package}}
			quick[id] = true
		}
	}
	return len(fixes), len(quick), zeroDayZeroAchievement(scans, lifecycles).Now
}

// The totals that are kept scan by scan are those that rating the scans so far
// gives.
func TestTotalFindingsAgainstEveryBeginning(t *testing.T) {
	const seeds, length = 500, 60
	for seed := range uint64(seeds) {
		scans := generator{rand.New(rand.NewPCG(seed, 3))}.churn(length)
		slices.SortStableFunc(scans, compareScans)
		for i, got := range totalFindings(scans) {
			fixed, fast, row := ratedTotals(scans[:i+1])
			if got.fixed != fixed || got.fast != fast || got.zeroDayZero().Now != row {
				t.Fatalf("seed %d, after %d scans: fixed %d, fast %d, %s, want %d, %d, %s",
					seed, i+1, got.fixed, got.fast, got.zeroDayZero().Now, fixed, fast, row)
			}
		}
	}
}
