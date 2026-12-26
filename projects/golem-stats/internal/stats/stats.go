// Package stats reads the files in which gol saves how long its commands took,
// and adds them up.
//
// The format is described in docs/content/docs/configuration/stats-files.md of
// the golem repository. testdata/runs-v1.jsonl is a copy of its sample file.
package stats

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Schema is the version of the line format this package reads.
const Schema = 1

// DirName is the directory below the config directory that holds the files.
const DirName = "stats"

const filePattern = "*.jsonl"

// Results of a run, a step or an item.
const (
	Passed  = "passed"
	Failed  = "failed"
	Stopped = "stopped"
)

// SourceCI marks a run in CI, where gol saves "local" for one on a machine.
const SourceCI = "ci"

// Run is one line of a stats file: one command that did some work.
type Run struct {
	Schema int    `json:"schema"`
	Repo   string `json:"repo"`
	Source string `json:"source"`
	// ID, Attempt and Trigger are only there for a CI run. It can be saved again
	// when some of its jobs are rerun.
	ID      string    `json:"id,omitempty"`
	Attempt int       `json:"attempt,omitempty"`
	Trigger string    `json:"trigger,omitempty"`
	At      time.Time `json:"at"`
	Command string    `json:"command"`
	Gol     string    `json:"gol,omitempty"`
	Commit  string    `json:"commit,omitempty"`
	Result  string    `json:"result"`
	Seconds float64   `json:"seconds"`
	Steps   []Step    `json:"steps"`
}

// Step is a part of a run. Start counts from the start of the run.
type Step struct {
	Name    string  `json:"name"`
	Start   float64 `json:"start"`
	Seconds float64 `json:"seconds"`
	Result  string  `json:"result"`
	Items   []Item  `json:"items,omitempty"`
}

// Item is a project, image or chart that a step worked on.
type Item struct {
	Kind    string  `json:"kind"`
	Name    string  `json:"name"`
	Start   float64 `json:"start"`
	Seconds float64 `json:"seconds"`
	Result  string  `json:"result"`
}

// Load returns the runs of a repository in dir, oldest first.
func Load(dir, repo string) ([]Run, error) {
	all, err := LoadAll(dir)
	return slices.DeleteFunc(all, func(r Run) bool { return r.Repo != repo }), err
}

// LoadAll returns the runs of every repository in dir, oldest first.
func LoadAll(dir string) ([]Run, error) {
	return loadAll(dir, parse, func(a, b Run) int { return a.At.Compare(b.At) })
}

// loadAll parses every file in dir and sorts what they hold by order.
func loadAll[T any](dir string, parse func([]byte) []T, order func(a, b T) int) ([]T, error) {
	files, err := list(dir)
	if err != nil {
		return nil, err
	}
	var all []T
	for _, path := range files {
		data, err := read(path)
		if err != nil {
			return nil, err
		}
		all = append(all, parse(data)...)
	}
	slices.SortStableFunc(all, order)
	return all, nil
}

// Clear deletes the file of a repository in dir. It is not an error when there
// is none.
func Clear(dir, repo string) error {
	files, err := list(dir)
	if err != nil {
		return err
	}
	for _, path := range files {
		data, err := read(path)
		if err != nil {
			return err
		}
		if !isOf(data, repo) {
			continue
		}
		if err := remove(path); err != nil {
			return err
		}
	}
	return nil
}

// ClearAll deletes the files of every repository in dir.
func ClearAll(dir string) error {
	files, err := list(dir)
	if err != nil {
		return err
	}
	for _, path := range files {
		if err := remove(path); err != nil {
			return err
		}
	}
	return nil
}

func list(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to list stats files: %w", err)
	}
	var files []string
	for _, e := range entries {
		if ok, _ := filepath.Match(filePattern, e.Name()); ok && !e.IsDir() {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	return files, nil
}

// read returns nothing for a file that was deleted in the meantime.
func read(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("failed to read stats file: %w", err)
	}
	return data, nil
}

func remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to delete stats: %w", err)
	}
	return nil
}

// parse returns the runs in data. A line that cannot be read, or that has
// another schema, is skipped, as the format asks.
func parse(data []byte) []Run {
	var runs []Run
	for line := range bytes.Lines(data) {
		var r Run
		if json.Unmarshal(line, &r) == nil && r.Schema == Schema {
			runs = append(runs, r)
		}
	}
	return runs
}

// isOf reports whether data holds runs of repo, of whatever schema.
func isOf(data []byte, repo string) bool {
	for line := range bytes.Lines(data) {
		var r struct {
			Repo string `json:"repo"`
		}
		if json.Unmarshal(line, &r) == nil && r.Repo == repo {
			return true
		}
	}
	return false
}
