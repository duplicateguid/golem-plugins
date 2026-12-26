package stats

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

var (
	findingA = Finding{ID: "A", Package: "p", Severity: SeverityHigh}
	findingB = Finding{ID: "B", Package: "p", Severity: SeverityLow}
)

// found is a target whose findings were kept.
func found(name string, symbols bool, findings ...Finding) Target {
	return Target{
		Name: name, Symbols: symbols, Counts: Counts{High: len(findings)},
		Findings: append([]Finding{}, findings...),
	}
}

// lives writes a lifecycle as "repo target symbols id first-last gone state".
func lives(all []Lifecycle) []string {
	out := make([]string, 0, len(all))
	for _, l := range all {
		gone, state := 0, "closed"
		if !l.Gone.IsZero() {
			gone = l.Gone.Day()
		}
		if l.Open() {
			state = "open"
		}
		out = append(out, fmt.Sprintf("%s %s %t %s %d-%d %d %s",
			l.Repo, l.Target, l.Symbols, l.Finding.ID, l.First.Day(), l.Last.Day(), gone, state))
	}
	return out
}

func TestLifecycles(t *testing.T) {
	summary := Target{Name: "web", Symbols: true, Counts: Counts{High: 1}}
	clean := Target{Name: "web", Symbols: true}
	tests := []struct {
		name  string
		scans []Scan
		want  []string
	}{
		{"no scans", nil, []string{}},
		{"open", []Scan{
			scan("r", 1, found("web", true, findingA)), scan("r", 2, found("web", true, findingA)),
		}, []string{"r web true A 1-2 0 open"}},
		{"gone, in any order of the scans", []Scan{
			scan("r", 3, found("web", true)), scan("r", 1, found("web", true, findingA, findingB)),
			scan("r", 2, found("web", true, findingB)),
		}, []string{"r web true A 1-1 2 closed", "r web true B 1-2 3 closed"}},
		{"comes back", []Scan{
			scan("r", 1, found("web", true, findingA)), scan("r", 2, found("web", true)),
			scan("r", 3, found("web", true, findingA)),
		}, []string{"r web true A 1-1 2 closed", "r web true A 3-3 0 open"}},
		{"summary record says nothing", []Scan{
			scan("r", 1, found("web", true, findingA)), scan("r", 2, summary),
		}, []string{"r web true A 1-1 0 open"}},
		{"counts of zero say it is gone", []Scan{
			scan("r", 1, found("web", true, findingA)), scan("r", 2, clean),
		}, []string{"r web true A 1-1 2 closed"}},
		{"target not in the scan", []Scan{
			scan("r", 1, found("web", true, findingA)), scan("r", 2, found("api", true)),
		}, []string{"r web true A 1-1 0 open"}},
		{"targets and repositories apart", []Scan{
			scan("r", 1, found("web", true, findingA), found("api", true, findingA)),
			scan("s", 2, found("web", true)),
			scan("r", 3, found("api", true)),
		}, []string{"r api true A 1-1 3 closed", "r web true A 1-1 0 open"}},
		{"symbols are not compared", []Scan{
			scan("r", 1, found("web", false, findingA, findingB)), scan("r", 2, found("web", true, findingA)),
		}, []string{"r web false A 1-1 0 closed", "r web false B 1-1 0 closed", "r web true A 2-2 0 open"}},
		{"back to the first symbols", []Scan{
			scan("r", 1, found("web", false, findingA)), scan("r", 2, found("web", true)),
			scan("r", 3, found("web", false, findingA)),
		}, []string{"r web false A 1-3 0 open"}},
		{"summary with other symbols supersedes", []Scan{
			scan("r", 1, found("web", false, findingA)), scan("r", 2, summary),
		}, []string{"r web false A 1-1 0 closed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := lives(Lifecycles(tt.scans)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("lifecycles:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func TestLifecycleKeepsTheLatestFinding(t *testing.T) {
	old, fixed := findingA, findingA
	old.Version, fixed.Version, fixed.Fixed = "1", "2", "3"
	tests := []struct {
		name  string
		scans []Scan
		want  Finding
	}{
		{"a fix that appeared", []Scan{
			scan("r", 1, found("web", true, old)), scan("r", 2, found("web", true, fixed)),
		}, fixed},
		{"two versions, fix second", []Scan{scan("r", 1, found("web", true, old, fixed))}, fixed},
		{"two versions, fix first", []Scan{scan("r", 1, found("web", true, fixed, old))}, fixed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Lifecycles(tt.scans)
			if len(got) != 1 || got[0].Finding != tt.want {
				t.Errorf("lifecycles = %+v, want one of %+v", got, tt.want)
			}
		})
	}
}

func TestLifecyclesOfTheSampleFile(t *testing.T) {
	scans, err := LoadScanFile(sampleScans)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"web image CVE-2026-1234 open",
		"web image GO-2026-5970 closed",
		"filesystem filesystem GO-2026-5970 open",
	}
	if got := targets(Lifecycles(scans)); !reflect.DeepEqual(got, want) {
		t.Errorf("lifecycles = %q, want %q", got, want)
	}
}

// targets writes a lifecycle as "target kind id state".
func targets(all []Lifecycle) []string {
	out := make([]string, 0, len(all))
	for _, l := range all {
		state := "closed"
		if l.Open() {
			state = "open"
		}
		out = append(out, strings.Join([]string{l.Target, l.Kind, l.Finding.ID, state}, " "))
	}
	return out
}

func TestLifecyclesKeepKindsApart(t *testing.T) {
	repo := func(symbols bool, findings ...Finding) Target {
		target := found("web", symbols, findings...)
		target.Kind = KindRepo
		return target
	}
	image := func(findings ...Finding) Target {
		target := found("web", true, findings...)
		target.Kind = KindImage
		return target
	}
	tests := []struct {
		name  string
		scans []Scan
		want  []string
	}{
		{"the same finding in both", []Scan{
			scan("r", 1, repo(true, findingA), image(findingA)), scan("r", 2, repo(true), image(findingA)),
		}, []string{"web image A open", "web repo A closed"}},
		{"one is not in the scan of the other", []Scan{
			scan("r", 1, repo(true, findingA)), scan("r", 2, image()),
		}, []string{"web repo A open"}},
		{"other symbols of one do not supersede the other", []Scan{
			scan("r", 1, repo(false, findingA)), scan("r", 2, image(findingB)),
		}, []string{"web repo A open", "web image B open"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := targets(Lifecycles(tt.scans)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("lifecycles = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLifecyclesOfTwoVersionsOfAPackage(t *testing.T) {
	first, second := findingA, findingA
	first.Version, second.Version = "1", "2"
	tests := []struct {
		name  string
		later []Finding
		want  []string
	}{
		{"both left", []Finding{first, second}, []string{"web  A open"}},
		{"one version left", []Finding{second}, []string{"web  A open"}},
		{"no version left", nil, []string{"web  A closed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Lifecycles([]Scan{
				scan("r", 1, found("web", true, first, second)), scan("r", 2, found("web", true, tt.later...)),
			})
			if !reflect.DeepEqual(targets(got), tt.want) {
				t.Errorf("lifecycles = %q, want %q", targets(got), tt.want)
			}
		})
	}
}
