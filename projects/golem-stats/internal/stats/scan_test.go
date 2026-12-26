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

const sampleScans = "testdata/scans-v1.jsonl"

func scan(repo string, day int, targets ...Target) Scan {
	return Scan{Schema: ScanSchema, Repo: repo, Source: "local", At: onDay(day), Targets: targets}
}

func onDay(day int) time.Time { return time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC) }

func writeScans(t *testing.T, path string, scans ...Scan) {
	t.Helper()
	var b strings.Builder
	for _, s := range scans {
		line, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(append(line, '\n'))
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadScanFileReadsTheSampleFile(t *testing.T) {
	data, err := os.ReadFile(sampleScans)
	if err != nil {
		t.Fatal(err)
	}
	scans, err := LoadScanFile(sampleScans)
	if err != nil {
		t.Fatal(err)
	}
	if len(scans) != 3 {
		t.Fatalf("read %d scans, want 3", len(scans))
	}
	repo, web := scans[0].Targets[0], scans[0].Targets[1]
	if repo.Kind != KindRepo || repo.Findings == nil || len(repo.Findings) != 0 {
		t.Errorf("repository target = %+v", repo)
	}
	if !web.Symbols || web.Packages != 412 || web.Counts.Total() != 2 || web.Fixable != 1 || web.Findings[0].Fixed != "0.39.0" {
		t.Errorf("image target = %+v", web)
	}
	if dir := scans[1].Targets[0]; dir.Kind != KindFilesystem || dir.Mode != ModeFilesystem || dir.Packages != 0 {
		t.Errorf("filesystem target = %+v", dir)
	}
	if ci := scans[2]; ci.Source != SourceCI || ci.ID != "20551234567" || ci.Attempt != 2 || ci.DB.IsZero() {
		t.Errorf("CI scan = %+v", ci)
	}
	// Nothing in the sample is lost, so every field is read, and empty findings
	// stay apart from findings that were left out.
	for i, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		got, err := json.Marshal(scans[i])
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != line {
			t.Errorf("line %d is read as\n%s\nwant\n%s", i+1, got, line)
		}
	}
}

func TestLoadScans(t *testing.T) {
	dir := t.TempDir()
	web := Target{Name: "web"}
	writeScans(t, filepath.Join(dir, "a.jsonl"), scan("h/a", 3, web), scan("h/a", 1, web))
	writeScans(t, filepath.Join(dir, "b.jsonl"), scan("h/b", 2, web))
	writeScans(t, filepath.Join(dir, "a.jsonl.bak"), scan("h/a", 9, web))

	tests := []struct {
		name string
		load func() ([]Scan, error)
		want []int
	}{
		{"one repository", func() ([]Scan, error) { return LoadScans(dir, "h/a") }, []int{1, 3}},
		{"unknown repository", func() ([]Scan, error) { return LoadScans(dir, "h/none") }, nil},
		{"all", func() ([]Scan, error) { return LoadAllScans(dir) }, []int{1, 2, 3}},
		{"one file", func() ([]Scan, error) { return LoadScanFile(filepath.Join(dir, "a.jsonl")) }, []int{1, 3}},
		{"no directory", func() ([]Scan, error) { return LoadAllScans(filepath.Join(dir, "none")) }, nil},
		{"no file", func() ([]Scan, error) { return LoadScanFile(filepath.Join(dir, "none")) }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scans, err := tt.load()
			if err != nil {
				t.Fatal(err)
			}
			var got []int
			for _, s := range scans {
				got = append(got, s.At.Day())
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("days = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLoadScansThatCannotBeRead(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	writeScans(t, file)
	if _, err := LoadAllScans(file); err == nil {
		t.Error("LoadAllScans of a file must fail")
	}
	if _, err := LoadScanFile(t.TempDir()); err == nil {
		t.Error("LoadScanFile of a directory must fail")
	}
}

func TestParseScansSkipsLinesItCannotRead(t *testing.T) {
	line, err := json.Marshal(scan("h/a", 1, Target{Name: "web"}))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, data string
		want       int
	}{
		{"unknown field", strings.Replace(string(line), "{", `{"new":true,`, 1), 1},
		{"other schema", strings.Replace(string(line), `"schema":1`, `"schema":2`, 1), 0},
		{"a run", `{"schema":1,"repo":"h/a","command":"build"}`, 0},
		{"not json", "nonsense\n\n", 0},
		{"cut line", `{"schema":1,"rep`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseScans([]byte(tt.data)); len(got) != tt.want {
				t.Errorf("scans = %+v, want %d", got, tt.want)
			}
		})
	}
}

func TestHasFindings(t *testing.T) {
	tests := []struct {
		name     string
		findings []Finding
		want     bool
	}{
		{"left out", nil, false},
		{"none found", []Finding{}, true},
		{"kept", []Finding{{ID: "a"}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := HasFindings([]Scan{scan("h/a", 1, Target{Findings: tt.findings})}); got != tt.want {
				t.Errorf("HasFindings = %v, want %v", got, tt.want)
			}
		})
	}
}
