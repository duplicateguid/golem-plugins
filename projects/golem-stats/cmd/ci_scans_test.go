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
	summaryFile   = "stats:\n  ci:\n    detail: summary\n"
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
		name     string
		args     []string
		summary  bool
		warnings []string
	}{
		{name: "no flags"},
		{name: "file says full", args: []string{"--golem-file", golemFile(t, "stats: {ci: {detail: full}}")}},
		{name: "file says summary", args: []string{"--golem-file", golemFile(t, summaryFile)}, summary: true},
		{name: "file that does not exist", args: []string{"--golem-file", missing}},
		{
			name: "file with another detail", args: []string{"--golem-file", golemFile(t, "stats: {ci: {detail: all}}")},
			warnings: []string{"default detail: full"},
		},
		{
			name: "file with another card", args: []string{"--golem-file", golemFile(t, "stats: {ci: {detail: summary, card: all}}")},
			summary: true, warnings: []string{"default card: summary"},
		},
		{
			name: "file that is not YAML", args: []string{"--golem-file", golemFile(t, "stats: [")},
			warnings: []string{"default detail: full", "default card: summary"},
		},
		{
			name: "file that cannot be read", args: []string{"--golem-file", t.TempDir()},
			warnings: []string{"default detail: full", "default card: summary"},
		},
		{name: "flag says summary", args: []string{"--detail", "summary"}, summary: true},
		{
			name: "flag wins with full", args: []string{"--detail", "full", "--golem-file", golemFile(t, summaryFile)},
		},
		{
			name: "flag wins with summary", args: []string{"--detail", "summary", "--golem-file", golemFile(t, "stats: {ci: {detail: full}}")},
			summary: true,
		},
		{
			name: "both flags leave a broken file unread", args: []string{"--detail", "full", "--card", "full", "--golem-file", golemFile(t, "stats: [")},
		},
		{
			name: "flag hides the warning of its key only", args: []string{"--card", "full", "--golem-file", golemFile(t, "stats: [")},
			warnings: []string{"default detail: full"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			args := append([]string{"--dir", dir, "--scans", scanDir(t, "web")}, tt.args...)
			out, err := runCI(actionsEnv(), oneCIRun, args...)
			if err != nil || !strings.Contains(out, "Scans saved: 1.\nRuns saved: 1.\n") {
				t.Fatalf("save = %q, %v", out, err)
			}
			if got := strings.Count(out, "Warning:"); got != len(tt.warnings) {
				t.Errorf("warnings = %d, want %d: %q", got, len(tt.warnings), out)
			}
			for _, want := range tt.warnings {
				if !strings.Contains(out, want) {
					t.Errorf("output lacks %q: %q", want, out)
				}
			}
			got := savedScans(t, dir)
			for _, name := range []string{leakedID, leakedPackage} {
				if strings.Contains(got, name) == tt.summary {
					t.Errorf("holds %q: %v, want %v\n%s", name, tt.summary, !tt.summary, got)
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

func TestCISettings(t *testing.T) {
	both := golemFile(t, "stats: {ci: {detail: summary, card: full}}")
	def := stats.DefaultCIOptions()
	tests := []struct {
		name string
		args []string
		want stats.CIOptions
	}{
		{name: "nothing", want: def},
		{name: "file", args: []string{"--golem-file", both}, want: stats.CIOptions{Detail: stats.DetailSummary, Card: stats.CardFull}},
		{name: "card flag", args: []string{"--card", "full"}, want: stats.CIOptions{Detail: stats.DetailFull, Card: stats.CardFull}},
		{
			name: "card flag wins", args: []string{"--card", "summary", "--golem-file", both},
			want: stats.CIOptions{Detail: stats.DetailSummary, Card: stats.CardSummary},
		},
		{
			name: "detail flag wins", args: []string{"--detail", "full", "--golem-file", both},
			want: stats.CIOptions{Detail: stats.DetailFull, Card: stats.CardFull},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := newCICmd(newApp())
			if err := cmd.ParseFlags(tt.args); err != nil {
				t.Fatal(err)
			}
			var opts ciOptions
			for name, value := range map[string]*string{flagGolemFile: &opts.golemFile, flagDetail: &opts.detail, flagCard: &opts.card} {
				got, err := cmd.Flags().GetString(name)
				if err != nil {
					t.Fatal(err)
				}
				*value = got
			}
			got, err := ciSettings(cmd, opts)
			if err != nil || got != tt.want {
				t.Errorf("settings = %+v, %v, want %+v", got, err, tt.want)
			}
		})
	}
}

// At summary the findings that were kept are removed, with or without a scan in
// the run that says so.
func TestCIScansBackToSummary(t *testing.T) {
	for _, withScan := range []bool{true, false} {
		name := "without scans"
		if withScan {
			name = "with a scan"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if _, err := runCI(actionsEnv(), oneCIRun, "--dir", dir, "--scans", scanDir(t, "web")); err != nil {
				t.Fatal(err)
			}
			env := actionsEnv()
			env[envRunID] = "43"
			args := []string{"--dir", dir, "--detail", "summary"}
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

// A save that cannot use the file keeps what is there.
func TestCIScansKeptWithABrokenFile(t *testing.T) {
	dir := t.TempDir()
	if _, err := runCI(actionsEnv(), oneCIRun, "--dir", dir, "--scans", scanDir(t, "web")); err != nil {
		t.Fatal(err)
	}
	before := savedScans(t, dir)
	if _, err := runCI(actionsEnv(), "", "--dir", dir, "--golem-file", golemFile(t, "stats: [")); err != nil {
		t.Fatal(err)
	}
	if got := savedScans(t, dir); got != before || !strings.Contains(got, leakedID) {
		t.Errorf("scans:\n%s\nwant:\n%s", got, before)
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
		{name: "another card", args: []string{"--card", "all"}, want: "--card", usage: true},
		{name: "empty card", args: []string{"--card="}, want: "--card", usage: true},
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

func TestCICard(t *testing.T) {
	const (
		row     = ">Security<"
		section = ">Reliability and time<"
	)
	tests := []struct {
		name string
		args []string
		full bool
	}{
		{name: "default"},
		{name: "flag", args: []string{"--card", "full"}, full: true},
		{name: "file", args: []string{"--golem-file", golemFile(t, "stats: {ci: {card: full}}")}, full: true},
		{name: "flag wins over the file", args: []string{"--card", "summary", "--golem-file", golemFile(t, "stats: {ci: {card: full}}")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			args := append([]string{"--dir", dir, "--scans", scanDir(t, "web")}, tt.args...)
			if out, err := runCI(actionsEnv(), oneCIRun, args...); err != nil {
				t.Fatalf("save = %q, %v", out, err)
			}
			card, err := os.ReadFile(filepath.Join(dir, stats.CICardFile))
			if err != nil || !strings.Contains(string(card), row) {
				t.Fatalf("card = %s, %v", card, err)
			}
			if got := strings.Contains(string(card), section); got != tt.full {
				t.Errorf("full = %v, want %v", got, tt.full)
			}
		})
	}
}
