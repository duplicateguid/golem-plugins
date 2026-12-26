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
	// CIScansFile holds the security scans of a repository's CI runs.
	CIScansFile = "scans.jsonl"
	// maxCIRuns and maxCIScans limit the history, which a branch of the
	// repository holds.
	maxCIRuns  = 2000
	maxCIScans = 500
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

// SaveCI adds CI runs to the files in dir and draws the card again from them
// and from the scans in dir, with what content asks for. A run that was saved
// before is replaced.
func SaveCI(dir string, add []Run, content CICard, now time.Time) error {
	path := filepath.Join(dir, CIRunsFile)
	runs, err := LoadCI(dir)
	if err != nil {
		return err
	}
	scans, err := LoadScanFile(filepath.Join(dir, CIScansFile))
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

	if err := writeLines(path, runs); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, CICardFile), []byte(Card(runs, scans, content, now)), 0o644); err != nil {
		return fmt.Errorf("failed to save the card: %w", err)
	}
	return nil
}

// writeLines replaces the file at path with one line of JSON for each item.
func writeLines[T any](path string, items []T) error {
	var lines []byte
	for _, item := range items {
		line, err := json.Marshal(item)
		if err != nil {
			return fmt.Errorf("failed to encode stats: %w", err)
		}
		lines = append(append(lines, line...), '\n')
	}
	if err := os.WriteFile(path, lines, 0o644); err != nil {
		return fmt.Errorf("failed to save stats: %w", err)
	}
	return nil
}

// ActionsRun names the GitHub Actions run that scans are saved for.
type ActionsRun struct {
	Repo    string
	ID      string
	Attempt int
}

// ReadRunScans reads the scan records that gol saved in dir and marks them as
// those of run. Records of another repository are left out and counted, because
// saving them would publish its scans with this one's.
func ReadRunScans(dir string, run ActionsRun) (scans []Scan, others int, err error) {
	all, err := LoadAllScans(dir)
	if err != nil {
		return nil, 0, err
	}
	for _, s := range all {
		if !run.isOfRepo(s) {
			others++
			continue
		}
		s.Repo, s.Source, s.ID, s.Attempt = run.Repo, SourceCI, run.ID, run.Attempt
		scans = append(scans, s)
	}
	return scans, others, nil
}

// isOfRepo reports whether s is a scan of the repository of the run. The job
// that scans in CI has no checkout, and gol then names the repository after the
// directory it ran in.
func (r ActionsRun) isOfRepo(s Scan) bool {
	return s.Repo == r.Repo || s.Source == SourceCI && filepath.IsAbs(s.Repo)
}

// SaveCIScans adds scans to the scan file in dir, replacing what was saved of
// the same run before, and keeps the latest ones. At any detail but DetailFull
// no record keeps its findings, including those saved earlier.
//
// The file is written again from the fields this package knows, so other fields
// of a record and lines that cannot be read are gone. Without a file and with
// nothing to add, no file is made.
func SaveCIScans(dir string, add []Scan, detail CIDetail) error {
	path := filepath.Join(dir, CIScansFile)
	data, err := read(path)
	if err != nil {
		return err
	}
	if len(data) == 0 && len(add) == 0 {
		return nil
	}
	added := map[string]bool{}
	for _, s := range add {
		added[s.ID] = true
	}
	scans := slices.DeleteFunc(parseScans(data), func(s Scan) bool { return added[s.ID] })
	scans = append(scans, add...)
	slices.SortStableFunc(scans, compareScans)
	scans = scans[max(0, len(scans)-maxCIScans):]
	if detail != DetailFull {
		dropFindings(scans)
	}
	return writeLines(path, scans)
}

// dropFindings removes the findings of every target, and leaves the counts.
func dropFindings(scans []Scan) {
	for i := range scans {
		scans[i].Targets = slices.Clone(scans[i].Targets)
		for j := range scans[i].Targets {
			scans[i].Targets[j].Findings = nil
		}
	}
}
