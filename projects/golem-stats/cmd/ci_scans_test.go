package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/golem-stats/internal/stats"
)

const (
	leakedID      = "CVE-2026-9999"
	leakedPackage = "secretlib"
	fullFile      = "stats:\n  ci:\n    detail: full\n"
)

func actionsEnv() map[string]string {
	return map[string]string{envRepository: "acme/shop", envRunID: "42", envRunAttempt: "1"}
}

// scanDir is what gol validate security --record-dir leaves in a job without a
// checkout.
func scanDir(t *testing.T, target string) string {
	t.Helper()
	dir := t.TempDir()
	line := `{"schema":1,"repo":"` + filepath.ToSlash(dir) + `","source":"ci","at":"2026-01-01T10:00:00Z","targets":[` +
		`{"name":"` + target + `","kind":"image","mode":"sbom","symbols":true,"counts":{"high":1},"fixable":0,` +
		`"findings":[{"id":"` + leakedID + `","severity":"high","package":"` + leakedPackage + `","version":"1"}]}]}` + "\n"
	writeText(t, filepath.Join(dir, "scans.jsonl"), line)
	return dir
}

func writeText(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func golemFile(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".golem.yaml")
	writeText(t, path, text)
	return path
}

func savedScans(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, stats.CIScansFile))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCIScansDetail(t *testing.T) {
	missing := filepath.Join(t.TempDir(), ".golem.yaml")
	tests := []struct {
		name    string
		args    []string
		full    bool
		warning bool
	}{
		{name: "no flags"},
		{name: "file says full", args: []string{"--golem-file", golemFile(t, fullFile)}, full: true},
		{name: "file says summary", args: []string{"--golem-file", golemFile(t, "stats: {ci: {detail: summary}}")}},
		{name: "file that does not exist", args: []string{"--golem-file", missing}},
		{name: "file with another value", args: []string{"--golem-file", golemFile(t, "stats: {ci: {detail: all}}")}, warning: true},
		{name: "file that is not YAML", args: []string{"--golem-file", golemFile(t, "stats: [")}, warning: true},
		{name: "file that cannot be read", args: []string{"--golem-file", t.TempDir()}, warning: true},
		{name: "flag says full", args: []string{"--detail", "full"}, full: true},
		{name: "flag wins with full", args: []string{"--detail", "full", "--golem-file", golemFile(t, "stats: [")}, full: true},
		{name: "flag wins with summary", args: []string{"--detail", "summary", "--golem-file", golemFile(t, fullFile)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			args := append([]string{"--dir", dir, "--scans", scanDir(t, "web")}, tt.args...)
			out, err := runCI(actionsEnv(), oneCIRun, args...)
			if err != nil || !strings.Contains(out, "Scans saved: 1.\nRuns saved: 1.\n") {
				t.Fatalf("save = %q, %v", out, err)
			}
			if strings.Contains(out, "Warning:") != tt.warning {
				t.Errorf("warning = %v, want %v: %q", !tt.warning, tt.warning, out)
			}
			got := savedScans(t, dir)
			for _, name := range []string{leakedID, leakedPackage} {
				if strings.Contains(got, name) != tt.full {
					t.Errorf("holds %q: %v, want %v\n%s", name, !tt.full, tt.full, got)
				}
			}
			for _, want := range []string{`"repo":"github.com/acme/shop"`, `"source":"ci","id":"42","attempt":1`, `"high":1`} {
				if !strings.Contains(got, want) {
					t.Errorf("lacks %s:\n%s", want, got)
				}
			}
		})
	}
}

// Going back to summary removes the findings that were kept, with or without a
// scan in the run that says so.
func TestCIScansBackToSummary(t *testing.T) {
	for _, withScan := range []bool{true, false} {
		name := "without scans"
		if withScan {
			name = "with a scan"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if _, err := runCI(actionsEnv(), oneCIRun, "--dir", dir, "--scans", scanDir(t, "web"), "--detail", "full"); err != nil {
				t.Fatal(err)
			}
			env := actionsEnv()
			env[envRunID] = "43"
			args := []string{"--dir", dir}
			if withScan {
				args = append(args, "--scans", scanDir(t, "api"))
			}
			if _, err := runCI(env, "", args...); err != nil {
				t.Fatal(err)
			}
			got := savedScans(t, dir)
			if strings.Contains(got, leakedID) || strings.Contains(got, leakedPackage) || !strings.Contains(got, `"name":"web"`) {
				t.Errorf("scans:\n%s", got)
			}
		})
	}
}

func TestCIScansRerun(t *testing.T) {
	dir := t.TempDir()
	env := actionsEnv()
	for _, target := range []string{"web", "api"} {
		if _, err := runCI(env, "", "--dir", dir, "--scans", scanDir(t, target)); err != nil {
			t.Fatal(err)
		}
		env[envRunAttempt] = "2"
	}
	got := savedScans(t, dir)
	if strings.Count(got, "\n") != 1 || !strings.Contains(got, `"attempt":2`) || !strings.Contains(got, `"name":"api"`) {
		t.Errorf("scans:\n%s", got)
	}
}

func TestCIScansOfAnotherRepository(t *testing.T) {
	dir, from := t.TempDir(), t.TempDir()
	writeText(t, filepath.Join(from, "other.jsonl"),
		`{"schema":1,"repo":"github.com/acme/other","source":"ci","targets":[{"name":"hidden","kind":"repo"}]}`+"\n")
	out, err := runCI(actionsEnv(), "", "--dir", dir, "--scans", from, "--detail", "full")
	if err != nil || !strings.Contains(out, "Scans saved: 0.\nScans of other repositories left out: 1.\n") {
		t.Fatalf("save = %q, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(dir, stats.CIScansFile)); !os.IsNotExist(err) {
		t.Errorf("stat = %v, want no file", err)
	}
}

func TestCIListLeavesTheScans(t *testing.T) {
	dir := t.TempDir()
	if _, err := runCI(actionsEnv(), oneCIRun, "--dir", dir, "--scans", scanDir(t, "web"), "--detail", "full"); err != nil {
		t.Fatal(err)
	}
	before := savedScans(t, dir)
	if out, err := runCI(nil, "", "--dir", dir, "--list"); err != nil || out != "42\t3\n" {
		t.Fatalf("list = %q, %v", out, err)
	}
	if got := savedScans(t, dir); got != before {
		t.Errorf("list changed the scans:\n%s", got)
	}
}

// A failure must leave nothing new behind.
func TestCIScansErrors(t *testing.T) {
	notADir := golemFile(t, "")
	unreadable := t.TempDir()
	if err := os.Mkdir(filepath.Join(unreadable, stats.CIScansFile), 0o700); err != nil {
		t.Fatal(err)
	}
	without := func(name string) map[string]string {
		env := actionsEnv()
		delete(env, name)
		return env
	}
	tests := []struct {
		name  string
		env   map[string]string
		dir   string
		args  []string
		want  string
		usage bool
	}{
		{name: "another detail", args: []string{"--detail", "all"}, want: "--detail", usage: true},
		{name: "empty detail", args: []string{"--detail="}, want: "--detail", usage: true},
		{name: "no run id", env: without(envRunID), args: []string{"--scans", "."}, want: envRunID},
		{name: "no attempt", env: without(envRunAttempt), args: []string{"--scans", "."}, want: envRunAttempt},
		{name: "scans that cannot be listed", args: []string{"--scans", notADir}, want: "list stats files"},
		{name: "scan file that cannot be read", dir: unreadable, want: "read stats file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := tt.dir
			if dir == "" {
				dir = t.TempDir()
			}
			env := tt.env
			if env == nil {
				env = actionsEnv()
			}
			_, err := runCI(env, oneCIRun, append([]string{"--dir", dir}, tt.args...)...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want one with %q", err, tt.want)
			}
			if errors.Is(err, errUsage) != tt.usage {
				t.Errorf("usage error = %v, want %v", !tt.usage, tt.usage)
			}
			if _, err := os.Stat(filepath.Join(dir, stats.CIRunsFile)); !os.IsNotExist(err) {
				t.Errorf("runs were saved: %v", err)
			}
		})
	}
}
