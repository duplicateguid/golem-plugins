package stats

import (
	"bytes"
	"encoding/json"
	"slices"
	"time"
)

// ScanSchema is the version of the scan record this package reads.
const ScanSchema = 1

// ScanDirName is the directory below the config directory that holds the scan
// records, one file per repository, named as the run files are. Clear and
// ClearAll delete them too when they are given this directory.
const ScanDirName = "scans"

// What a scan target is.
const (
	KindRepo       = "repo"
	KindImage      = "image"
	KindFilesystem = "filesystem"
)

// How a target was scanned.
const (
	ModeSBOM       = "sbom"
	ModeFilesystem = "filesystem"
)

// Severities of a finding.
const (
	SeverityCritical   = "critical"
	SeverityHigh       = "high"
	SeverityMedium     = "medium"
	SeverityLow        = "low"
	SeverityNegligible = "negligible"
	SeverityUnknown    = "unknown"
)

// Scan is one line of a scan file: one finished security scan.
type Scan struct {
	Schema int    `json:"schema"`
	Repo   string `json:"repo"`
	Source string `json:"source"`
	// ID and Attempt are only there for a CI scan.
	ID      string `json:"id,omitempty"`
	Attempt int    `json:"attempt,omitempty"`
	// At is when the scan finished.
	At     time.Time `json:"at"`
	Gol    string    `json:"gol,omitempty"`
	Commit string    `json:"commit,omitempty"`
	Grype  string    `json:"grype,omitempty"`
	// DB is when the vulnerability database was built.
	DB      time.Time `json:"db,omitzero"`
	Targets []Target  `json:"targets"`
}

// Target is a repository, image or directory that a scan looked at.
type Target struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Mode string `json:"mode"`
	// Symbols says that grype read the syft-json scan SBOM. Findings of scans
	// that differ in it cannot be compared.
	Symbols bool `json:"symbols"`
	// Packages is 0 when it is not known.
	Packages int    `json:"packages,omitempty"`
	Counts   Counts `json:"counts"`
	Fixable  int    `json:"fixable"`
	// Findings is nil when they were not kept (detail summary), and empty but
	// not nil when they were and there are none.
	Findings []Finding `json:"findings,omitzero"`
}

// FindingsKnown reports whether it is known which findings the target had:
// they were kept, or the counts say that there were none.
func (t Target) FindingsKnown() bool { return t.Findings != nil || t.Counts.Total() == 0 }

// Counts is the number of findings by severity.
type Counts struct {
	Critical   int `json:"critical"`
	High       int `json:"high"`
	Medium     int `json:"medium"`
	Low        int `json:"low"`
	Negligible int `json:"negligible"`
	Unknown    int `json:"unknown"`
}

// Total is the number of findings of any severity.
func (c Counts) Total() int {
	return c.Critical + c.High + c.Medium + c.Low + c.Negligible + c.Unknown
}

// Finding is a vulnerability in a package of a target.
type Finding struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Package  string `json:"package"`
	Version  string `json:"version"`
	Type     string `json:"type"`
	// Fixed is the version with the fix, or "" when there is none.
	Fixed string `json:"fixed,omitempty"`
}

// HasFindings reports whether any record keeps its findings, without which the
// stats about single findings are not available.
func HasFindings(scans []Scan) bool {
	return slices.ContainsFunc(scans, func(s Scan) bool {
		return slices.ContainsFunc(s.Targets, func(t Target) bool { return t.Findings != nil })
	})
}

// LoadScans returns the scans of a repository in dir, oldest first.
func LoadScans(dir, repo string) ([]Scan, error) {
	all, err := LoadAllScans(dir)
	return slices.DeleteFunc(all, func(s Scan) bool { return s.Repo != repo }), err
}

// LoadAllScans returns the scans of every repository in dir, oldest first.
func LoadAllScans(dir string) ([]Scan, error) {
	return loadAll(dir, parseScans, compareScans)
}

// LoadScanFile returns the scans in the file at path, oldest first. A file that
// does not exist has none.
func LoadScanFile(path string) ([]Scan, error) {
	data, err := read(path)
	scans := parseScans(data)
	slices.SortStableFunc(scans, compareScans)
	return scans, err
}

func compareScans(a, b Scan) int { return a.At.Compare(b.At) }

// parseScans returns the scans in data. A line that cannot be read, that has
// another schema or that has no target is skipped.
func parseScans(data []byte) []Scan {
	var scans []Scan
	for line := range bytes.Lines(data) {
		var s Scan
		if json.Unmarshal(line, &s) == nil && s.Schema == ScanSchema && len(s.Targets) > 0 {
			scans = append(scans, s)
		}
	}
	return scans
}
