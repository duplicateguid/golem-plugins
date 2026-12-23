package stats

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	sampleFile = "testdata/runs-v1.jsonl"
	sampleRepo = "github.com/acme/shop"
)

func run(repo string, at int, seconds float64, result string) Run {
	return Run{Schema: Schema, Repo: repo, At: time.Unix(int64(at), 0), Command: "build", Result: result, Seconds: seconds}
}

func write(t *testing.T, path string, runs ...Run) {
	t.Helper()
	var b strings.Builder
	for _, r := range runs {
		line, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(append(line, '\n'))
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The sample file is the contract with gol, which has a test that writes it.
func TestLoadReadsTheSampleFile(t *testing.T) {
	data, err := os.ReadFile(sampleFile)
	if err != nil {
		t.Fatal(err)
	}
	runs := parse(data)
	if len(runs) != 3 {
		t.Fatalf("read %d runs, want 3", len(runs))
	}
	want := Run{
		Schema: 1, Repo: sampleRepo, Source: "local", At: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Command: "build", Gol: "1.5.0", Commit: "5078047", Result: Passed, Seconds: 61.2,
		Steps: []Step{
			{Name: "Build projects", Start: 0.01, Seconds: 34.8, Result: Passed, Items: []Item{
				{Kind: "project", Name: "api", Start: 0.01, Seconds: 34.79, Result: Passed}}},
			{Name: "Build container images", Start: 34.81, Seconds: 26.39, Result: Passed, Items: []Item{
				{Kind: "image", Name: "base", Start: 34.81, Seconds: 8.5, Result: Passed},
				{Kind: "image", Name: "web", Start: 43.31, Seconds: 17.89, Result: Passed}}},
		},
	}
	if !reflect.DeepEqual(runs[0], want) {
		t.Errorf("first run = %+v\nwant %+v", runs[0], want)
	}
	if runs[1].Result != Failed || runs[2].Result != Stopped || runs[2].Command != "test chart" {
		t.Errorf("other runs = %+v", runs[1:])
	}
	// Nothing in the sample is lost, so every documented field is read.
	for i, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		got, err := json.Marshal(runs[i])
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != line {
			t.Errorf("line %d is read as\n%s\nwant\n%s", i+1, got, line)
		}
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.jsonl"), run("h/a", 3, 7, Passed), run("h/a", 1, 5, Passed))
	write(t, filepath.Join(dir, "b.jsonl"), run("h/b", 2, 6, Failed))
	write(t, filepath.Join(dir, "b.jsonl.bak"), run("h/a", 9, 9, Passed))

	tests := []struct {
		name string
		load func() ([]Run, error)
		want []float64
	}{
		{"one repository", func() ([]Run, error) { return Load(dir, "h/a") }, []float64{5, 7}},
		{"unknown repository", func() ([]Run, error) { return Load(dir, "h/none") }, nil},
		{"all", func() ([]Run, error) { return LoadAll(dir) }, []float64{5, 6, 7}},
		{"no directory", func() ([]Run, error) { return LoadAll(filepath.Join(dir, "none")) }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runs, err := tt.load()
			if err != nil {
				t.Fatal(err)
			}
			var got []float64
			for _, r := range runs {
				got = append(got, r.Seconds)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("times = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseSkipsLinesItCannotRead(t *testing.T) {
	line, err := json.Marshal(run("h/a", 1, 5, Passed))
	if err != nil {
		t.Fatal(err)
	}
	unknownField := strings.Replace(string(line), "{", `{"new":true,`, 1)
	runs := parse([]byte("{\"schema\":2,\"repo\":\"h/a\"}\nnonsense\n\n" + unknownField + "\n{\"schema\":1,\"rep"))
	if len(runs) != 1 || runs[0].Seconds != 5 {
		t.Errorf("runs = %+v", runs)
	}
}

func TestClear(t *testing.T) {
	dir := t.TempDir()
	a, b, newer := filepath.Join(dir, "a.jsonl"), filepath.Join(dir, "b.jsonl"), filepath.Join(dir, "newer.jsonl")
	write(t, a, run("h/a", 1, 5, Passed))
	write(t, b, run("h/b", 1, 5, Passed))
	write(t, newer, Run{Schema: 2, Repo: "h/newer"})
	other := filepath.Join(dir, "notes.txt")
	write(t, other)

	steps := []struct {
		name  string
		clear func() error
		left  []string
	}{
		{"one", func() error { return Clear(dir, "h/a") }, []string{b, newer, other}},
		{"one again", func() error { return Clear(dir, "h/a") }, []string{b, newer, other}},
		{"another schema", func() error { return Clear(dir, "h/newer") }, []string{b, other}},
		{"all", func() error { return ClearAll(dir) }, []string{other}},
		{"no directory", func() error { return ClearAll(filepath.Join(dir, "none")) }, []string{other}},
	}
	for _, s := range steps {
		if err := s.clear(); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		left, err := filepath.Glob(filepath.Join(dir, "*"))
		if err != nil || !reflect.DeepEqual(left, s.left) {
			t.Errorf("%s: left %v, want %v (%v)", s.name, left, s.left, err)
		}
	}
}

func TestFilesThatCannotBeRead(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	write(t, file)
	if _, err := LoadAll(file); err == nil {
		t.Error("LoadAll of a file must fail")
	}
	if err := Clear(file, "h/a"); err == nil {
		t.Error("Clear of a file must fail")
	}
	if err := ClearAll(file); err == nil {
		t.Error("ClearAll of a file must fail")
	}
}
