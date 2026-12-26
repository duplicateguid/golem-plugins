package stats

import (
	"reflect"
	"testing"
)

const (
	// escapes is what a saved text can hold to control a terminal.
	escapes = "\x1b[2J\x07\r\n\x00\u009b"
	dirty   = "we" + escapes + "b"
	cleaned = "we[2Jb"
)

func TestCounts(t *testing.T) {
	tests := []struct {
		noun Noun
		n    int
		want string
	}{
		{NounImage, 0, "0 images"}, {NounImage, 1, "1 image"}, {NounImage, 2, "2 images"},
		{NounRun, 1, "1 run"}, {NounScan, 1, "1 scan"}, {NounTarget, 3, "3 targets"}, {NounDay, 1, "1 day"},
	}
	for _, tt := range tests {
		if got := tt.noun.Count(tt.n); got != tt.want {
			t.Errorf("Count(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
	for n, want := range map[int]string{1: "once", 2: "2 times", 0: "0 times"} {
		if got := Times(n); got != want {
			t.Errorf("Times(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestPrintable(t *testing.T) {
	tests := map[string]string{
		"":             "",
		"1.18.0":       "1.18.0",
		"héllo wörld":  "héllo wörld",
		dirty:          cleaned,
		"a\xffb":       "ab",
		"tab\there":    "tabhere",
		"\x1b]0;x\x07": "]0;x",
	}
	for in, want := range tests {
		if got := Printable(in); got != want {
			t.Errorf("Printable(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPrintableRuns(t *testing.T) {
	runs := []Run{{
		Repo: dirty, Source: dirty, ID: dirty, Trigger: dirty, Command: dirty, Gol: dirty, Commit: dirty, Result: dirty,
		Steps: []Step{{Name: dirty, Result: dirty, Items: []Item{{Kind: dirty, Name: dirty, Result: dirty}}}},
	}}
	want := []Run{{
		Repo: cleaned, Source: cleaned, ID: cleaned, Trigger: cleaned, Command: cleaned, Gol: cleaned, Commit: cleaned, Result: cleaned,
		Steps: []Step{{Name: cleaned, Result: cleaned, Items: []Item{{Kind: cleaned, Name: cleaned, Result: cleaned}}}},
	}}
	if got := PrintableRuns(runs); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	if runs[0].Repo != dirty || runs[0].Steps[0].Name != dirty || runs[0].Steps[0].Items[0].Name != dirty {
		t.Errorf("the runs were changed: %+v", runs)
	}
	if got := PrintableRuns(nil); len(got) != 0 {
		t.Errorf("of nothing = %+v", got)
	}
}

func TestPrintableScans(t *testing.T) {
	scans := []Scan{{
		Repo: dirty, Source: dirty, ID: dirty, Gol: dirty, Commit: dirty, Grype: dirty,
		Targets: []Target{
			{Name: dirty, Kind: dirty, Mode: dirty, Findings: []Finding{{
				ID: dirty, Severity: dirty, Package: dirty, Version: dirty, Type: dirty, Fixed: dirty,
			}}},
			{Name: "api"},
		},
	}}
	want := []Scan{{
		Repo: cleaned, Source: cleaned, ID: cleaned, Gol: cleaned, Commit: cleaned, Grype: cleaned,
		Targets: []Target{
			{Name: cleaned, Kind: cleaned, Mode: cleaned, Findings: []Finding{{
				ID: cleaned, Severity: cleaned, Package: cleaned, Version: cleaned, Type: cleaned, Fixed: cleaned,
			}}},
			{Name: "api"},
		},
	}}
	got := PrintableScans(scans)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	// Findings that were not kept stay not kept.
	if got[0].Targets[1].Findings != nil {
		t.Errorf("findings = %#v, want nil", got[0].Targets[1].Findings)
	}
	if scans[0].Targets[0].Name != dirty || scans[0].Targets[0].Findings[0].ID != dirty {
		t.Errorf("the scans were changed: %+v", scans)
	}
}
