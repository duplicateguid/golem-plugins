package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"udit.ca/golem-stats/internal/ident"
	"udit.ca/golem-stats/internal/stats"
)

const (
	cmdShow   = "show"
	otherRepo = "github.com/acme/other"
	day       = 24 * time.Hour
)

var testNow = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

// fixture is a config directory and a repository the commands run in.
type fixture struct {
	configDir, repo string
	app             *app
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	fx := &fixture{configDir: t.TempDir()}
	t.Chdir(t.TempDir())
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fx.repo = stats.RepoID(context.Background(), dir)
	fx.app = &app{
		getenv: func(name string) string {
			if name == ident.EnvConfigDir {
				return fx.configDir
			}
			return ""
		},
		now:      func() time.Time { return testNow },
		loc:      time.UTC,
		terminal: func() (int, bool) { return 0, true },

		toTerminal:  func() bool { return false },
		openConsole: func() (console, error) { return nil, os.ErrNotExist },
	}
	return fx
}

func (fx *fixture) run(args ...string) (string, error) {
	root := newRootCmd(fx.app)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{}, args...))
	err := root.Execute()
	return ansi.Strip(out.String()), err
}

func (fx *fixture) mustRun(t *testing.T, args ...string) string {
	t.Helper()
	out, err := fx.run(args...)
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out
}

func (fx *fixture) save(t *testing.T, repo, result string, ago time.Duration, seconds float64) {
	t.Helper()
	line, err := json.Marshal(stats.Run{
		Schema: stats.Schema, Repo: repo, At: testNow.Add(-ago), Command: "build", Result: result, Seconds: seconds,
		Steps: []stats.Step{{Name: "Build container images", Result: result, Items: []stats.Item{
			{Kind: "image", Name: "web", Seconds: seconds, Result: result}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(fx.configDir, stats.DirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(dir, filepath.Base(repo)+".jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(append(line, '\n')); err != nil {
		t.Fatal(err)
	}
}

func assertOutput(t *testing.T, got string, want, not []string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("lacks %q:\n%s", w, got)
		}
	}
	for _, n := range not {
		if strings.Contains(got, n) {
			t.Errorf("must not have %q:\n%s", n, got)
		}
	}
}

func TestShow(t *testing.T) {
	fx := newFixture(t)
	fx.save(t, fx.repo, stats.Passed, 90*day, 500)
	fx.save(t, fx.repo, stats.Failed, 2*time.Hour, 3)
	fx.save(t, fx.repo, stats.Passed, time.Hour, 64)
	fx.save(t, otherRepo, stats.Passed, time.Hour, 10)

	tests := []struct {
		name      string
		args      []string
		want, not []string
	}{
		{
			"this repository", nil,
			[]string{"last 30 days", "50%", "typical build", "1m 04s", "gol build, latest 2", "✗", "web image", "once", "Achievements"},
			[]string{"acme/other"},
		},
		{"everything", []string{"--days", "0"}, []string{"all time", "66%"}, nil},
		{
			"all repositories", []string{"--all"},
			[]string{"All repositories", "acme/other", "build 10.0s", "1h ago", "Achievements", "Polyglot"},
			[]string{"Slowest"},
		},
		{"flags of the host", []string{"-v", "--no-sudo", "--prerelease-name=x", "--fail-on-drift", "--skip-preflight"}, []string{"50%"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertOutput(t, fx.mustRun(t, append([]string{cmdShow}, tt.args...)...), tt.want, tt.not)
		})
	}
}

func TestShowWithoutRuns(t *testing.T) {
	fx := newFixture(t)
	config := filepath.Join(fx.configDir, configFile)
	steps := []struct{ name, config, want string }{
		{"no config", "", "No runs saved yet"},
		{"saving is on", "save-stats: true\n", "No runs saved yet"},
		{"config that is not YAML", "{", "No runs saved yet"},
		{"saving is off", "save-stats: false\n", "save-stats is false in " + config},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			if s.config != "" {
				if err := os.WriteFile(config, []byte(s.config), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			assertOutput(t, fx.mustRun(t, cmdShow), []string{s.want}, nil)
		})
	}
	fx.save(t, fx.repo, stats.Passed, 90*day, 5)
	assertOutput(t, fx.mustRun(t, cmdShow), []string{"--days 0 to see all 1"}, nil)
}

func TestShowClear(t *testing.T) {
	fx := newFixture(t)
	fx.save(t, fx.repo, stats.Passed, time.Hour, 5)
	fx.save(t, otherRepo, stats.Passed, time.Hour, 5)
	assertOutput(t, fx.mustRun(t, cmdShow, "--clear"), []string{fx.repo}, nil)
	assertOutput(t, fx.mustRun(t, cmdShow, "--all"), []string{"acme/other"}, []string{fx.repo})
	assertOutput(t, fx.mustRun(t, cmdShow, "--clear", "--all"), []string{"all repositories"}, nil)
	assertOutput(t, fx.mustRun(t, cmdShow, "--all"), []string{"No runs saved yet"}, nil)
}

// --config after `stats` does not reach GOLEM_CONFIG_DIR, so ignoring it would
// read, or clear, the wrong files.
func TestConfigFlagSelectsTheFiles(t *testing.T) {
	fx := newFixture(t)
	fx.save(t, fx.repo, stats.Passed, time.Hour, 5)
	other := t.TempDir()
	assertOutput(t, fx.mustRun(t, cmdShow, "--config", other), []string{"No runs saved yet"}, nil)
	fx.mustRun(t, cmdShow, "--config", other, "--clear", "--all")
	assertOutput(t, fx.mustRun(t, cmdShow), []string{"100%"}, nil)
}

func TestShowErrors(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		setup func(t *testing.T, fx *fixture)
		usage bool
		want  string
	}{
		{name: "negative days", args: []string{"--days", "-1"}, usage: true, want: "negative"},
		{name: "argument", args: []string{"extra"}, usage: true, want: "extra"},
		{name: "unknown flag", args: []string{"--al"}, usage: true, want: "unknown flag"},
		{
			name: "no config directory", want: ident.EnvConfigDir,
			setup: func(_ *testing.T, fx *fixture) { fx.app.getenv = func(string) string { return "" } },
		},
		{name: "stats is a file", want: "stats files", setup: statsIsAFile},
		{name: "clear when stats is a file", args: []string{"--clear"}, want: "stats files", setup: statsIsAFile},
		{name: "clear all when stats is a file", args: []string{"--clear", "--all"}, want: "stats files", setup: statsIsAFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t)
			if tt.setup != nil {
				tt.setup(t, fx)
			}
			_, err := fx.run(append([]string{cmdShow}, tt.args...)...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want one with %q", err, tt.want)
			}
			if errors.Is(err, errUsage) != tt.usage {
				t.Errorf("usage error = %v, want %v", !tt.usage, tt.usage)
			}
		})
	}
}

func statsIsAFile(t *testing.T, fx *fixture) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(fx.configDir, stats.DirName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestViewFitsTheTerminal(t *testing.T) {
	fx := newFixture(t)
	runs := slices.Repeat([]stats.Run{{
		Repo: "/home/me/a/very/long/path/to/some/repository/that/goes/on", At: testNow, Command: "build", Result: stats.Failed, Seconds: 5,
		Steps: []stats.Step{{Name: "Step with quite a long name for a list", Result: stats.Failed}},
	}}, 60)
	for _, width := range []int{20, 60, 80, 200} {
		fx.app.terminal = func() (int, bool) { return width, false }
		v := fx.app.newView()
		v.home = "/home/me"
		scans := []stats.Scan{{
			Repo: runs[0].Repo, At: testNow.Add(-day),
			Targets: []stats.Target{{Name: "web", Kind: stats.KindImage, Fixable: 123456, Counts: stats.Counts{
				Critical: 123456, High: 123456, Medium: 123456, Low: 123456, Negligible: 123456, Unknown: 123456,
			}}},
		}}
		r := report{runs: runs, history: runs, scans: scans, period: "all time"}
		v.repo(r)
		v.all(r)
		for _, l := range strings.Split(v.String(), "\n") {
			if ansi.StringWidth(l) >= width {
				t.Errorf("width %d: line is %d wide: %q", width, ansi.StringWidth(l), ansi.Strip(l))
			}
		}
	}
}

func TestAgo(t *testing.T) {
	v := &view{now: testNow}
	tests := map[time.Duration]string{
		time.Second: "just now", 5 * time.Minute: "5m ago", 3 * time.Hour: "3h ago", 50 * time.Hour: "2d ago",
	}
	for ago, want := range tests {
		if got := v.ago(testNow.Add(-ago)); got != want {
			t.Errorf("ago(%v) = %q, want %q", ago, got, want)
		}
	}
}
