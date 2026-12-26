package stats

import (
	"os"
	"path/filepath"
	"strings"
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
		{in: "", want: DetailFull, fails: true},
		{in: "Summary", want: DetailFull, fails: true},
		{in: "summary ", want: DetailFull, fails: true},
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

func TestParseCICard(t *testing.T) {
	tests := []struct {
		in    string
		want  CICard
		fails bool
	}{
		{in: "summary", want: CardSummary},
		{in: "full", want: CardFull},
		{in: "", want: CardSummary, fails: true},
		{in: "Full", want: CardSummary, fails: true},
		{in: "full ", want: CardSummary, fails: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseCICard(tt.in)
			if got != tt.want || (err != nil) != tt.fails {
				t.Errorf("ParseCICard(%q) = %q, %v", tt.in, got, err)
			}
		})
	}
}

func TestReadCIOptions(t *testing.T) {
	var (
		def         = DefaultCIOptions()
		summaryFull = CIOptions{Detail: DetailSummary, Card: CardFull}
		summaryOnly = CIOptions{Detail: DetailSummary, Card: CardSummary}
		cardOnly    = CIOptions{Detail: DetailFull, Card: CardFull}
	)
	tests := []struct {
		name string
		file string
		want CIOptions
		// badDetail and badCard say which key comes with an error.
		badDetail, badCard bool
	}{
		{name: "both", file: "stats:\n  ci:\n    detail: summary\n    card: full\n", want: summaryFull},
		{name: "quoted, among other keys", file: "dirs:\n  projects: apps\nstats:\n  new: 1\n  ci: {detail: \"summary\", card: \"full\", new: 2}\n", want: summaryFull},
		{name: "both defaults written out", file: "stats: {ci: {detail: full, card: summary}}\n", want: def},
		{name: "detail only", file: "stats: {ci: {detail: summary}}\n", want: summaryOnly},
		{name: "card only", file: "stats: {ci: {card: full}}\n", want: cardOnly},
		{name: "alias", file: "x: &level summary\nstats: {ci: {detail: *level}}\n", want: summaryOnly},
		{name: "empty file", file: "", want: def},
		{name: "no stats key", file: "dirs:\n  projects: apps\n", want: def},
		{name: "no values", file: "stats:\n  ci:\n    detail:\n    card: ~\n", want: def},
		{name: "empty values", file: "stats: {ci: {detail: \"\", card: \"\"}}\n", want: def},
		{name: "stats is null", file: "stats:\n", want: def},
		{name: "ci is empty", file: "stats:\n  ci: {}\n", want: def},
		{name: "misspelled keys", file: "stats:\n  ci:\n    detial: summary\n    crad: full\n", want: def},
		{name: "keys at the wrong level", file: "detail: summary\nstats:\n  card: full\n", want: def},
		{name: "only in a second document", file: "dirs: {}\n---\nstats: {ci: {detail: summary, card: full}}\n", want: def},
		{name: "error of the API", file: `{"message":"Not Found","status":"404"}`, want: def},
		{name: "other detail keeps the card", file: "stats: {ci: {detail: everything, card: full}}\n", want: cardOnly, badDetail: true},
		{name: "other card keeps the detail", file: "stats: {ci: {detail: summary, card: everything}}\n", want: summaryOnly, badCard: true},
		{name: "other values", file: "stats: {ci: {detail: Summary, card: Full}}\n", want: def, badDetail: true, badCard: true},
		{name: "list for the detail keeps the card", file: "stats: {ci: {detail: [summary], card: full}}\n", want: cardOnly, badDetail: true},
		{name: "map for the card keeps the detail", file: "stats: {ci: {detail: summary, card: {a: b}}}\n", want: summaryOnly, badCard: true},
		{name: "number", file: "stats: {ci: {card: 1}}\n", want: def, badCard: true},
		{name: "stats is a value", file: "stats: full\n", want: def, badDetail: true, badCard: true},
		{name: "duplicate key", file: "stats: {ci: {card: full, card: full}}\n", want: def, badDetail: true, badCard: true},
		{name: "not YAML", file: "stats:\n  ci:\n    detail: summary\n\t- [", want: def, badDetail: true, badCard: true},
		{name: "HTML", file: "<html>\n<body>", want: def, badDetail: true, badCard: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), ".golem.yaml")
			if err := os.WriteFile(path, []byte(tt.file), 0o600); err != nil {
				t.Fatal(err)
			}
			got, detailErr, cardErr := ReadCIOptions(path)
			if got != tt.want {
				t.Errorf("options = %+v, want %+v", got, tt.want)
			}
			if (detailErr != nil) != tt.badDetail || (cardErr != nil) != tt.badCard {
				t.Errorf("errors = %v, %v, want %v, %v", detailErr, cardErr, tt.badDetail, tt.badCard)
			}
		})
	}
}

// An error about one value names its key.
func TestReadCIOptionsNamesTheKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".golem.yaml")
	if err := os.WriteFile(path, []byte("stats: {ci: {detail: all, card: [full]}}"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, detailErr, cardErr := ReadCIOptions(path)
	for key, err := range map[string]error{"stats.ci.detail": detailErr, "stats.ci.card": cardErr} {
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("error = %v, want one that names %s", err, key)
		}
	}
}

func TestReadCIOptionsWithoutAFile(t *testing.T) {
	got, detailErr, cardErr := ReadCIOptions(filepath.Join(t.TempDir(), ".golem.yaml"))
	if got != DefaultCIOptions() || detailErr != nil || cardErr != nil {
		t.Errorf("missing file = %+v, %v, %v", got, detailErr, cardErr)
	}
	got, detailErr, cardErr = ReadCIOptions(t.TempDir())
	if got != DefaultCIOptions() || detailErr == nil || cardErr == nil {
		t.Errorf("directory = %+v, %v, %v", got, detailErr, cardErr)
	}
}
