package stats

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseCIDetail(t *testing.T) {
	tests := []struct {
		in    string
		want  CIDetail
		fails bool
	}{
		{in: "summary", want: DetailSummary},
		{in: "full", want: DetailFull},
		{in: "", want: DetailSummary, fails: true},
		{in: "Full", want: DetailSummary, fails: true},
		{in: "full ", want: DetailSummary, fails: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseCIDetail(tt.in)
			if got != tt.want || (err != nil) != tt.fails {
				t.Errorf("ParseCIDetail(%q) = %q, %v", tt.in, got, err)
			}
		})
	}
}

func TestReadCIDetail(t *testing.T) {
	tests := []struct {
		name  string
		file  string
		want  CIDetail
		fails bool
	}{
		{name: "full", file: "stats:\n  ci:\n    detail: full\n", want: DetailFull},
		{name: "quoted, among other keys", file: "dirs:\n  projects: apps\nstats:\n  new: 1\n  ci: {detail: \"full\", new: 2}\n", want: DetailFull},
		{name: "summary", file: "stats:\n  ci:\n    detail: summary\n", want: DetailSummary},
		{name: "empty file", file: "", want: DetailSummary},
		{name: "no stats key", file: "dirs:\n  projects: apps\n", want: DetailSummary},
		{name: "no value", file: "stats:\n  ci:\n    detail:\n", want: DetailSummary},
		{name: "empty value", file: "stats:\n  ci:\n    detail: \"\"\n", want: DetailSummary},
		{name: "stats is null", file: "stats:\n", want: DetailSummary},
		{name: "ci is empty", file: "stats:\n  ci: {}\n", want: DetailSummary},
		{name: "misspelled key", file: "stats:\n  ci:\n    detial: full\n", want: DetailSummary},
		{name: "key at the wrong level", file: "detail: full\nstats:\n  detail: full\n", want: DetailSummary},
		{name: "only in a second document", file: "dirs: {}\n---\nstats: {ci: {detail: full}}\n", want: DetailSummary},
		{name: "error of the API", file: `{"message":"Not Found","status":"404"}`, want: DetailSummary},
		{name: "other value", file: "stats:\n  ci:\n    detail: everything\n", want: DetailSummary, fails: true},
		{name: "capitalised value", file: "stats:\n  ci:\n    detail: Full\n", want: DetailSummary, fails: true},
		{name: "value with a trailing space", file: "stats:\n  ci:\n    detail: \"full \"\n", want: DetailSummary, fails: true},
		{name: "list", file: "stats:\n  ci:\n    detail: [full]\n", want: DetailSummary, fails: true},
		{name: "stats is a value", file: "stats: full\n", want: DetailSummary, fails: true},
		{name: "duplicate key", file: "stats: {ci: {detail: full, detail: full}}\n", want: DetailSummary, fails: true},
		{name: "not YAML", file: "stats:\n  ci:\n    detail: full\n\t- [", want: DetailSummary, fails: true},
		{name: "HTML", file: "<html>\n<body>", want: DetailSummary, fails: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), ".golem.yaml")
			if err := os.WriteFile(path, []byte(tt.file), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := ReadCIDetail(path)
			if got != tt.want || (err != nil) != tt.fails {
				t.Errorf("ReadCIDetail = %q, %v, want %q, error %v", got, err, tt.want, tt.fails)
			}
		})
	}
}

func TestReadCIDetailWithoutAFile(t *testing.T) {
	got, err := ReadCIDetail(filepath.Join(t.TempDir(), ".golem.yaml"))
	if got != DetailSummary || err != nil {
		t.Errorf("missing file = %q, %v", got, err)
	}
	got, err = ReadCIDetail(t.TempDir())
	if got != DetailSummary || err == nil {
		t.Errorf("directory = %q, %v", got, err)
	}
}
