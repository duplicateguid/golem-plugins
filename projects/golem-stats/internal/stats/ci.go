package stats

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"
)

const (
	// CIRunsFile and CICardFile are the files kept for a repository's CI runs.
	CIRunsFile = "runs.jsonl"
	CICardFile = "stats.svg"
	// maxCIRuns limits the history, which a branch of the repository holds.
	maxCIRuns = 2000
	// ciCommand is the command under which CI runs are saved.
	ciCommand = "ci"
)

// What started a CI run.
const (
	TriggerMain = "main"
	TriggerPR   = "pr"
)

// ciRun is a finished or running GitHub Actions run with its jobs, as the
// golem-stats.yaml workflow puts it together from the GitHub API.
type ciRun struct {
	ID      int64  `json:"id"`
	Attempt int    `json:"attempt"`
	Event   string `json:"event"`
	Commit  string `json:"commit"`
	Jobs    []job  `json:"jobs"`
}

// job is what the GitHub API tells about a job of a run.
type job struct {
	Name       string    `json:"name"`
	Conclusion string    `json:"conclusion"`
	Started    time.Time `json:"started_at"`
	Completed  time.Time `json:"completed_at"`
}

// ReadCI reads the GitHub Actions runs of repo from r, one JSON object after the
// other. The steps of a run are its jobs. A run of which no job has ended is
// left out.
func ReadCI(r io.Reader, repo string) ([]Run, error) {
	var runs []Run
	for dec := json.NewDecoder(r); ; {
		var c ciRun
		err := dec.Decode(&c)
		if errors.Is(err, io.EOF) {
			return runs, nil
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read the runs: %w", err)
		}
		if run, ok := c.run(repo); ok {
			runs = append(runs, run)
		}
	}
}

// run adds up the jobs. Jobs that were skipped or have not ended, such as the
// one that calls this, are left out.
func (c ciRun) run(repo string) (Run, bool) {
	run := Run{
		Schema: Schema, Repo: repo, Source: SourceCI, ID: strconv.FormatInt(c.ID, 10), Attempt: c.Attempt,
		Trigger: TriggerMain, Command: ciCommand, Commit: c.Commit[:min(7, len(c.Commit))], Result: Passed,
	}
	if c.Event == "pull_request" {
		run.Trigger = TriggerPR
	}
	jobs := slices.DeleteFunc(slices.Clone(c.Jobs), func(j job) bool { return jobResult(j) == "" })
	if len(jobs) == 0 {
		return Run{}, false
	}
	slices.SortStableFunc(jobs, func(a, b job) int { return a.Started.Compare(b.Started) })
	run.At = jobs[0].Started
	run.Seconds = busy(jobs).Seconds()
	for _, j := range jobs {
		result := jobResult(j)
		if result == Failed || result == Stopped && run.Result == Passed {
			run.Result = result
		}
		run.Steps = append(run.Steps, Step{
			Name: j.Name, Result: result,
			Start: seconds(j.Started.Sub(run.At)), Seconds: seconds(j.Completed.Sub(j.Started)),
		})
	}
	return run, true
}

func jobResult(j job) string {
	if j.Started.IsZero() || j.Completed.Before(j.Started) {
		return ""
	}
	switch j.Conclusion {
	case "success", "neutral":
		return Passed
	case "failure", "timed_out", "startup_failure", "action_required":
		return Failed
	case "cancelled":
		return Stopped
	default:
		return ""
	}
}

// seconds rounds to hundredths, which is all a history needs.
func seconds(d time.Duration) float64 { return math.Round(d.Seconds()*100) / 100 }

// busy is how long at least one job ran. It leaves out the hours between a
// failed run and the rerun of its failed jobs. jobs are ordered by start.
func busy(jobs []job) time.Duration {
	var total time.Duration
	var until time.Time
	for _, j := range jobs {
		from := j.Started
		if from.Before(until) {
			from = until
		}
		if j.Completed.After(from) {
			total += j.Completed.Sub(from)
			until = j.Completed
		}
	}
	return total
}

// LoadCI returns the CI runs that were saved in dir, oldest first.
func LoadCI(dir string) ([]Run, error) {
	data, err := read(filepath.Join(dir, CIRunsFile))
	return parse(data), err
}

// SaveCI adds CI runs to the files in dir and draws the card again. A run that
// was saved before is replaced.
func SaveCI(dir string, add []Run, now time.Time) error {
	path := filepath.Join(dir, CIRunsFile)
	runs, err := LoadCI(dir)
	if err != nil {
		return err
	}
	added := map[string]bool{}
	for _, r := range add {
		added[r.ID] = true
	}
	runs = slices.DeleteFunc(runs, func(r Run) bool { return added[r.ID] })
	runs = append(runs, add...)
	slices.SortStableFunc(runs, func(a, b Run) int { return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.ID, b.ID)) })
	runs = runs[max(0, len(runs)-maxCIRuns):]

	var lines []byte
	for _, r := range runs {
		line, err := json.Marshal(r)
		if err != nil {
			return fmt.Errorf("failed to encode stats: %w", err)
		}
		lines = append(append(lines, line...), '\n')
	}
	if err := os.WriteFile(path, lines, 0o644); err != nil {
		return fmt.Errorf("failed to save stats: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, CICardFile), []byte(Card(runs, now)), 0o644); err != nil {
		return fmt.Errorf("failed to save the card: %w", err)
	}
	return nil
}
