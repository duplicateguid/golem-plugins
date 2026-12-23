package stats

import (
	"fmt"
	"math"
	"time"
)

const (
	streakGoal   = 10
	quickFix     = 2 * time.Minute
	keeperGoal   = 500
	cleaningGoal = 0.25
	// cleaningRuns is how many runs at each end of the history are compared.
	cleaningRuns = 10
)

// Achievement is something to be a little proud of.
type Achievement struct {
	Name, About string
	// Progress runs from 0 to 1, where 1 is earned.
	Progress float64
	// Now tells how far an achievement that is not earned yet has come.
	Now string
}

// Earned reports whether the goal was reached.
func (a Achievement) Earned() bool { return a.Progress >= 1 }

// Achievements rates the whole history of one repository, oldest run first.
func Achievements(runs []Run) []Achievement {
	streak, fixed := longestStreak(runs), fastestFix(runs)
	saved := timeSaved(OfCommand(runs, mainCommand(runs)))
	fix := Achievement{Name: "Quick fix", About: "back to passing within 2 minutes"}
	if fixed > 0 {
		fix.Progress = min(1, quickFix.Seconds()/fixed.Seconds())
		fix.Now = "fastest " + FormatSeconds(fixed.Seconds())
	}
	return []Achievement{
		{"Ten in a row", "ten passing runs without a failure", ratio(streak, streakGoal), fmt.Sprintf("best %d", streak)},
		fix,
		{"Spring cleaning", "cut your typical run by a quarter", min(1, saved/cleaningGoal), fmt.Sprintf("%d%%", int(math.Round(saved*100)))},
		{"Golem keeper", "500 runs in one repository", ratio(len(runs), keeperGoal), fmt.Sprint(len(runs))},
	}
}

func ratio(n, goal int) float64 { return min(1, float64(n)/float64(goal)) }

// longestStreak counts passing runs in a row. A stopped run changes nothing.
func longestStreak(runs []Run) int {
	best, now := 0, 0
	for _, r := range runs {
		switch r.Result {
		case Passed:
			now++
			best = max(best, now)
		case Failed:
			now = 0
		}
	}
	return best
}

// fastestFix is the shortest time from the end of a failed run to the end of a
// passing run of the same command, or 0 when nothing was fixed.
func fastestFix(runs []Run) time.Duration {
	failedAt := map[string]time.Time{}
	var best time.Duration
	for _, r := range runs {
		end := r.At.Add(time.Duration(r.Seconds * float64(time.Second)))
		switch r.Result {
		case Failed:
			failedAt[r.Command] = end
		case Passed:
			since, ok := failedAt[r.Command]
			delete(failedAt, r.Command)
			if took := end.Sub(since); ok && took > 0 && (best == 0 || took < best) {
				best = took
			}
		}
	}
	return best
}

// timeSaved is by which part the last runs are faster than the first ones.
func timeSaved(runs []Run) float64 {
	if len(runs) < 2*cleaningRuns {
		return 0
	}
	before, after := typical(runs[:cleaningRuns]), typical(runs[len(runs)-cleaningRuns:])
	if before <= 0 || after <= 0 {
		return 0
	}
	return max(0, 1-after/before)
}
