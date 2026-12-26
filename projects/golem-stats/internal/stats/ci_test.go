package stats

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const runJSON = `{"id":7,"attempt":2,"event":"pull_request","commit":"0123456789","jobs":[
{"name":"test","conclusion":"failure","started_at":"2026-01-01T10:05:00Z","completed_at":"2026-01-01T10:09:00Z"},
{"name":"build / api","conclusion":"success","started_at":"2026-01-01T10:00:00Z","completed_at":"2026-01-01T10:04:00Z"},
{"name":"docs","conclusion":"skipped","started_at":"2026-01-01T10:00:00Z","completed_at":"2026-01-01T10:00:00Z"},
{"name":"build / web","conclusion":"success","started_at":"2026-01-01T10:01:00Z","completed_at":"2026-01-01T10:03:00Z"},
{"name":"stats","conclusion":null,"started_at":"2026-01-01T10:10:00Z","completed_at":null}]}
`

func TestReadCI(t *testing.T) {
	noJobs := `{"id":8,"attempt":1,"event":"push","commit":"","jobs":[]}`
	runs, err := ReadCI(strings.NewReader(runJSON+noJobs), "github.com/a/b")
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %+v, %v, want only the one with jobs that ended", runs, err)
	}
	r := runs[0]
	if r.Source != SourceCI || r.ID != "7" || r.Attempt != 2 || r.Trigger != TriggerPR || r.Commit != "0123456" || r.Result != Failed || r.Command != "ci" {
		t.Errorf("run = %+v", r)
	}
	if r.Seconds != 480 {
		t.Errorf("seconds = %v, want 480: only the time a job was running", r.Seconds)
	}
	names := make([]string, 0, len(r.Steps))
	for _, s := range r.Steps {
		names = append(names, s.Name)
	}
	if got := strings.Join(names, ","); got != "build / api,build / web,test" {
		t.Errorf("steps = %s, want the jobs that ended, by start", got)
	}
	if last := r.Steps[2]; last.Start != 300 || last.Seconds != 240 || last.Result != Failed {
		t.Errorf("last step = %+v", last)
	}
}

func TestReadCIResult(t *testing.T) {
	tests := []struct {
		conclusions []string
		want        string
	}{
		{[]string{"success", "neutral"}, Passed},
		{[]string{"success", "cancelled"}, Stopped},
		{[]string{"timed_out", "cancelled"}, Failed},
		{[]string{"cancelled", "failure"}, Failed},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.conclusions, " and "), func(t *testing.T) {
			var jobs []string
			for i, c := range tt.conclusions {
				jobs = append(jobs, fmt.Sprintf(`{"name":"j%d","conclusion":%q,"started_at":"2026-01-01T10:0%d:00Z","completed_at":"2026-01-01T10:09:00Z"}`, i, c, i))
			}
			runs, err := ReadCI(strings.NewReader(`{"id":1,"event":"push","jobs":[`+strings.Join(jobs, ",")+`]}`), "r")
			if err != nil || len(runs) != 1 || runs[0].Result != tt.want || runs[0].Trigger != TriggerMain {
				t.Errorf("runs = %+v, %v, want %q", runs, err, tt.want)
			}
		})
	}
}

func TestReadCIErrors(t *testing.T) {
	for name, in := range map[string]io.Reader{
		"not json":   strings.NewReader("<html>"),
		"read error": brokenReader{},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadCI(in, "r"); err == nil {
				t.Error("want an error")
			}
		})
	}
}

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, errors.New("broken pipe") }

func finishedCI(id string, at time.Time, seconds float64, result string) Run {
	return Run{Schema: Schema, Repo: "github.com/a/b", Source: SourceCI, ID: id, Trigger: TriggerMain, Command: ciCommand, At: at, Seconds: seconds, Result: result, Steps: []Step{}}
}

func TestSaveCI(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	for _, add := range [][]Run{
		{finishedCI("2", now.Add(-time.Hour), 60, Failed), finishedCI("1", now.Add(-2*time.Hour), 90, Passed)},
		{finishedCI("2", now.Add(-time.Hour), 70, Passed)}, // rerun
	} {
		if err := SaveCI(dir, add, CardSummary, now); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := LoadCI(dir)
	if err != nil || len(runs) != 2 || runs[0].ID != "1" || runs[1].Seconds != 70 {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	card, err := os.ReadFile(filepath.Join(dir, CICardFile))
	if err != nil || !strings.Contains(string(card), ">100%<") || !strings.Contains(string(card), ">1m 20s<") {
		t.Errorf("card = %s, %v", card, err)
	}
}

func TestSaveCILimitsTheHistory(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	var lines []byte
	for i := range maxCIRuns {
		line, err := json.Marshal(finishedCI(fmt.Sprint(i), now.Add(time.Duration(i)*time.Second), 1, Passed))
		if err != nil {
			t.Fatal(err)
		}
		lines = append(append(lines, line...), '\n')
	}
	if err := os.WriteFile(filepath.Join(dir, CIRunsFile), lines, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveCI(dir, []Run{finishedCI("new", now.Add(time.Hour), 1, Passed)}, CardFull, now); err != nil {
		t.Fatal(err)
	}
	runs, err := LoadCI(dir)
	if err != nil || len(runs) != maxCIRuns || runs[0].ID != "1" || runs[len(runs)-1].ID != "new" {
		t.Errorf("%d runs, %v", len(runs), err)
	}
}

func TestCard(t *testing.T) {
	now := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	jobs := func(result string) []Step {
		return []Step{{Name: "build_golem / build", Seconds: 90, Result: Passed}, {Name: "tests / unit", Seconds: 30, Result: result}, {Name: "tests / e2e", Seconds: 60, Result: Passed}}
	}
	const n = 50
	many, green := make([]Run, 0, n), make([]Run, 0, n)
	for i := range n {
		r := finishedCI(fmt.Sprint(i), now.Add(time.Duration(i-n)*time.Hour), 64, Passed)
		r.Steps = jobs(Passed)
		green = append(green, r)
		if i%5 == 4 {
			r.Trigger, r.Result, r.Seconds, r.Steps = TriggerPR, Failed, 20, jobs(Failed)
		}
		many = append(many, r)
	}
	old := []Run{finishedCI("1", now.AddDate(0, -3, 0), 60, Passed)}
	odd := finishedCI("1", now, 60, Failed)
	odd.Repo = `git.acme.io/a&b/<script>"` + strings.Repeat("x", 60)
	odd.Steps = []Step{{Name: "<b>&", Result: Failed}}

	tests := []struct {
		name   string
		runs   []Run
		failed int
		want   []string
	}{
		{"failed pull requests", many, 8, []string{">50<", ">80%<", ">1m 04s<", "a/b", "latest 40", ">build_golem<", ">unit<", ">10×<"}},
		{"always green", green, 0, []string{">100%<", "nothing failed", ">build_golem<"}},
		{"only old runs", old, 0, []string{">0<", ">–<", "latest 1"}},
		{"no runs", nil, 0, []string{">0<", "latest 0"}},
		{"names are escaped", []Run{odd}, 1, []string{"a&amp;b/&lt;script&gt;", "&lt;b&gt;&amp;"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			card := Card(tt.runs, nil, CardSummary, now)
			for _, want := range tt.want {
				if !strings.Contains(card, want) {
					t.Errorf("lacks %q:\n%s", want, card)
				}
			}
			if got := strings.Count(card, `<circle class="bad"`); got != tt.failed {
				t.Errorf("%d failed bars, want %d", got, tt.failed)
			}
			for _, part := range logoParts {
				if got := strings.Count(card, `<path class="`+part.class+`"`); got != len(part.paths) {
					t.Errorf("%d %s parts of the logo, want %d", got, part.class, len(part.paths))
				}
				if got := strings.Count(card, "."+part.class+"{fill:"); got != 2 {
					t.Errorf("%d colours for %s, want one for light and one for dark", got, part.class)
				}
			}
			for dec := xml.NewDecoder(strings.NewReader(card)); ; {
				if _, err := dec.Token(); errors.Is(err, io.EOF) {
					break
				} else if err != nil {
					t.Fatalf("not valid XML: %v", err)
				}
			}
		})
	}
}

func TestJobNames(t *testing.T) {
	got := jobNames([]string{"gate", "build / build", "docker / build", "tests / unit", "tests / e2e", "tests / build", "tests / unit"})
	want := map[string]string{
		"gate": "gate", "build / build": "build", "docker / build": "docker",
		"tests / unit": "unit", "tests / e2e": "e2e", "tests / build": "tests / build",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("jobNames = %v, want %v", got, want)
	}
}

func TestSaveCIErrors(t *testing.T) {
	for _, name := range []string{CIRunsFile, CIScansFile, CICardFile} {
		t.Run(name+" is a directory", func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := SaveCI(dir, nil, CardSummary, time.Time{}); err == nil {
				t.Error("SaveCI succeeded")
			}
		})
	}
}
