package stats

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Noun is something that is counted, in the singular and the plural.
type Noun struct{ One, Many string }

// Nouns that are counted in more than one place.
var (
	NounRun    = Noun{"run", "runs"}
	NounScan   = Noun{"scan", "scans"}
	NounTarget = Noun{"target", "targets"}
	NounDay    = Noun{"day", "days"}
	NounImage  = Noun{"image", "images"}
)

// Count is n with the form of the noun that goes with it, such as "1 run".
func (n Noun) Count(count int) string { return plural(count, n.One, n.Many) }

// plural is n with the noun that goes with it.
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Times tells how often something happened.
func Times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}

// Printable drops what a terminal would not show as text from a saved string:
// control and other unprintable characters. What the files hold is written by
// other programs, and an escape sequence in it would otherwise reach the
// terminal.
func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r == utf8.RuneError || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
}

// PrintableRuns returns a copy of runs in which every text is Printable, for
// drawing in a terminal. runs is left as it is.
func PrintableRuns(runs []Run) []Run {
	out := slices.Clone(runs)
	for i := range out {
		r := &out[i]
		clean(&r.Repo, &r.Source, &r.ID, &r.Trigger, &r.Command, &r.Gol, &r.Commit, &r.Result)
		r.Steps = slices.Clone(r.Steps)
		for j := range r.Steps {
			r.Steps[j] = printableStep(r.Steps[j])
		}
	}
	return out
}

func printableStep(s Step) Step {
	clean(&s.Name, &s.Result)
	s.Items = slices.Clone(s.Items)
	for i := range s.Items {
		clean(&s.Items[i].Kind, &s.Items[i].Name, &s.Items[i].Result)
	}
	return s
}

// PrintableScans returns a copy of scans in which every text is Printable, for
// drawing in a terminal. scans is left as it is.
func PrintableScans(scans []Scan) []Scan {
	out := slices.Clone(scans)
	for i := range out {
		s := &out[i]
		clean(&s.Repo, &s.Source, &s.ID, &s.Gol, &s.Commit, &s.Grype)
		s.Targets = slices.Clone(s.Targets)
		for j := range s.Targets {
			s.Targets[j] = printableTarget(s.Targets[j])
		}
	}
	return out
}

func printableTarget(t Target) Target {
	clean(&t.Name, &t.Kind, &t.Mode)
	// A nil list says that the findings were not kept, so it stays nil.
	t.Findings = slices.Clone(t.Findings)
	for i := range t.Findings {
		f := &t.Findings[i]
		clean(&f.ID, &f.Severity, &f.Package, &f.Version, &f.Type, &f.Fixed)
	}
	return t
}

// clean makes each of the texts Printable.
func clean(texts ...*string) {
	for _, t := range texts {
		*t = Printable(*t)
	}
}
