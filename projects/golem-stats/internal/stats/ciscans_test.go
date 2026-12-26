package stats

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	ciRepo  = "github.com/a/b"
	leakID  = "CVE-2026-9999"
	leakPkg = "secretlib"
)

// ciTarget is a target with one finding, which summary must not keep.
func ciTarget(name string) Target {
	return Target{
		Name: name, Kind: KindImage, Mode: ModeSBOM, Symbols: true, Packages: 7,
		Counts: Counts{High: 1}, Fixable: 1,
		Findings: []Finding{{ID: leakID, Severity: SeverityHigh, Package: leakPkg, Version: "1", Fixed: "2"}},
	}
}

func ciScan(id string, day int) Scan {
	s := scan(ciRepo, day, ciTarget("web"))
	s.Source, s.ID, s.Attempt = SourceCI, id, 1
	return s
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func scanIDs(t *testing.T, path string) string {
	t.Helper()
	scans, err := LoadScanFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(scans))
	for _, s := range scans {
		ids = append(ids, s.ID+"."+strconv.Itoa(s.Attempt))
	}
	return strings.Join(ids, " ")
}

func TestSaveCIScansByDetail(t *testing.T) {
	tests := []struct {
		name   string
		detail CIDetail
		kept   bool
	}{
		{"full", DetailFull, true},
		{"summary", DetailSummary, false},
		{"unset", "", false},
		{"unknown", "everything", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, CIScansFile)
			add := []Scan{ciScan("2", 2)}
			writeScans(t, path, ciScan("1", 1))
			if err := SaveCIScans(dir, add, tt.detail); err != nil {
				t.Fatal(err)
			}
			got := readFile(t, path)
			for _, name := range []string{leakID, leakPkg, `"findings"`} {
				if strings.Contains(got, name) != tt.kept {
					t.Errorf("holds %q: %v, want %v\n%s", name, !tt.kept, tt.kept, got)
				}
			}
			if strings.Count(got, `"packages":7`) != 2 || strings.Count(got, `"high":1`) != 2 || strings.Count(got, `"fixable":1`) != 2 {
				t.Errorf("counts are gone:\n%s", got)
			}
			if add[0].Targets[0].Findings == nil {
				t.Error("the scans of the caller were changed")
			}
		})
	}
}

func TestSaveCIScansKeepsNoFindingsAsNone(t *testing.T) {
	dir := t.TempDir()
	s := scan(ciRepo, 1, Target{Name: "web", Kind: KindImage, Findings: []Finding{}})
	if err := SaveCIScans(dir, []Scan{s}, DetailFull); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, CIScansFile)); !strings.Contains(got, `"findings":[]`) {
		t.Errorf("an empty list of findings was dropped:\n%s", got)
	}
}

func TestSaveCIScansWritesOnlyWhatItKnows(t *testing.T) {
	for _, detail := range []CIDetail{DetailSummary, DetailFull} {
		t.Run(string(detail), func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, CIScansFile)
			lines := []string{
				`{"schema":1,"repo":"r","source":"ci","id":"1","at":"2026-01-01T00:00:00Z","novel":"n1",` +
					`"targets":[{"name":"web","kind":"image","novel":"n2","counts":{"novel":3}}]}`,
				`{"schema":2,"repo":"r","targets":[{"name":"n3"}]}`,
				`{"schema":1,"repo":"r","targets":[{"name":"n4"`,
				`n5`,
				`{"schema":1,"repo":"r","targets":[],"novel":"n6"}`,
			}
			if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := SaveCIScans(dir, nil, detail); err != nil {
				t.Fatal(err)
			}
			got := readFile(t, path)
			if strings.Contains(got, "novel") || strings.Contains(got, "n3") || strings.Contains(got, "n4") || strings.Contains(got, "n5") {
				t.Errorf("kept what it does not know:\n%s", got)
			}
			if scanIDs(t, path) != "1.0" {
				t.Errorf("lost the record it can read:\n%s", got)
			}
		})
	}
}

func TestSaveCIScansReplacesARunAndKeepsTheOrder(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, CIScansFile)
	rerun := ciScan("1", 4)
	rerun.Attempt = 2
	for _, add := range [][]Scan{
		{ciScan("2", 3), ciScan("1", 1)},
		{ciScan("1", 2), ciScan("1", 2)}, // two scans of one run
		{rerun},
		nil, // a run without a scan keeps what there is
	} {
		if err := SaveCIScans(dir, add, DetailFull); err != nil {
			t.Fatal(err)
		}
	}
	if got := scanIDs(t, path); got != "2.1 1.2" {
		t.Errorf("scans = %q", got)
	}
}

func TestSaveCIScansLimitsTheHistory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, CIScansFile)
	old := make([]Scan, 0, maxCIScans)
	for i := range maxCIScans {
		old = append(old, ciScan(strconv.Itoa(i), 1))
	}
	writeScans(t, path, old...)
	if err := SaveCIScans(dir, []Scan{ciScan("new", 2)}, DetailSummary); err != nil {
		t.Fatal(err)
	}
	scans, err := LoadScanFile(path)
	if err != nil || len(scans) != maxCIScans || scans[0].ID != "1" || scans[len(scans)-1].ID != "new" {
		t.Errorf("%d scans, %v", len(scans), err)
	}
}

func TestSaveCIScansMakesNoEmptyFile(t *testing.T) {
	dir := t.TempDir()
	if err := SaveCIScans(dir, nil, DetailFull); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, CIScansFile)); !os.IsNotExist(err) {
		t.Errorf("stat = %v, want no file", err)
	}
}

func TestSaveCIScansErrors(t *testing.T) {
	unreadable := t.TempDir()
	if err := os.Mkdir(filepath.Join(unreadable, CIScansFile), 0o700); err != nil {
		t.Fatal(err)
	}
	tests := map[string]string{
		"file that cannot be read":      unreadable,
		"directory that does not exist": filepath.Join(t.TempDir(), "missing"),
	}
	for name, dir := range tests {
		t.Run(name, func(t *testing.T) {
			if err := SaveCIScans(dir, []Scan{ciScan("1", 1)}, DetailSummary); err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestWriteLinesEncodeError(t *testing.T) {
	path := filepath.Join(t.TempDir(), CIRunsFile)
	if err := writeLines(path, []Run{{Seconds: math.NaN()}}); err == nil {
		t.Error("want an error")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("stat = %v, want no file", err)
	}
}

func TestReadRunScans(t *testing.T) {
	dir := t.TempDir()
	workDir := filepath.Join(dir, "work")
	of := func(repo, source string, day int) Scan {
		s := scan(repo, day, ciTarget("web"))
		s.Source, s.ID, s.Attempt = source, "old", 9
		return s
	}
	writeScans(t, filepath.Join(dir, "a.jsonl"),
		of(ciRepo, "local", 1),
		of(workDir, SourceCI, 2),
		of(workDir, "local", 3),
		of("github.com/other/thing", SourceCI, 4),
		of("", SourceCI, 5),
	)
	scans, others, err := ReadRunScans(dir, ActionsRun{Repo: ciRepo, ID: "5", Attempt: 2})
	if err != nil || len(scans) != 2 || others != 3 {
		t.Fatalf("scans = %+v, others = %d, %v", scans, others, err)
	}
	for _, s := range scans {
		line, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if s.Repo != ciRepo || s.Source != SourceCI || s.ID != "5" || s.Attempt != 2 || strings.Contains(string(line), workDir) {
			t.Errorf("scan = %s", line)
		}
	}
}

func TestReadRunScansOfNothing(t *testing.T) {
	scans, others, err := ReadRunScans(filepath.Join(t.TempDir(), "missing"), ActionsRun{Repo: ciRepo, ID: "1"})
	if err != nil || len(scans) != 0 || others != 0 {
		t.Errorf("scans = %+v, others = %d, %v", scans, others, err)
	}
	notADir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadRunScans(notADir, ActionsRun{}); err == nil {
		t.Error("want an error")
	}
}
