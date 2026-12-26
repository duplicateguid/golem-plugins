package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/golem-stats/internal/stats"
)

const (
	cmdCI    = "ci"
	oneCIRun = `{"id":42,"attempt":3,"event":"push","commit":"0123456789","jobs":[{"name":"build","conclusion":"success",` +
		`"started_at":"2026-01-01T10:00:00Z","completed_at":"2026-01-01T10:01:04Z"}]}`
)

// runCI runs `ci` with in as its input. env holds the variables of GitHub Actions.
func runCI(env map[string]string, in string, args ...string) (string, error) {
	a := newApp()
	a.getenv = func(name string) string { return env[name] }
	root := newRootCmd(a)
	var out bytes.Buffer
	root.SetIn(strings.NewReader(in))
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{cmdCI}, args...))
	err := root.Execute()
	return out.String(), err
}

func TestCI(t *testing.T) {
	dir := t.TempDir()
	env := map[string]string{envRepository: "Acme/Shop", envServerURL: "https://git.acme.io"}

	out, err := runCI(env, "", "--dir", dir, "--list")
	if err != nil || out != "" {
		t.Fatalf("list of nothing = %q, %v", out, err)
	}
	for range 2 {
		if out, err := runCI(env, oneCIRun, "--dir", dir); err != nil || out != "Runs saved: 1.\n" {
			t.Fatalf("save = %q, %v", out, err)
		}
	}
	if out, err := runCI(nil, "", "--dir", dir, "--list"); err != nil || out != "42\t3\n" {
		t.Errorf("list = %q, %v", out, err)
	}
	runs, err := stats.LoadCI(dir)
	if err != nil || len(runs) != 1 || runs[0].Repo != "git.acme.io/acme/shop" {
		t.Errorf("runs = %+v, %v", runs, err)
	}
	card, err := os.ReadFile(filepath.Join(dir, stats.CICardFile))
	if err != nil || !strings.Contains(string(card), "git.acme.io/acme/shop") {
		t.Errorf("card = %s, %v", card, err)
	}
}

func TestActionsRepo(t *testing.T) {
	const repository = "Acme/Shop"
	const onHost = "git.acme.io/acme/shop"
	const onGitHub = "github.com/acme/shop"
	tests := []struct {
		name   string
		server string
		want   string
	}{
		{name: "host", server: "https://Git.Acme.io", want: onHost},
		{name: "host with a port", server: "https://git.acme.io:8443", want: onHost},
		{name: "no server", server: "", want: onGitHub},
		{name: "port without a host", server: "https://:8443", want: onGitHub},
		{name: "not a URL", server: "://", want: onGitHub},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := map[string]string{envRepository: repository, envServerURL: tt.server}
			a := newApp()
			a.getenv = func(name string) string { return env[name] }
			got, err := a.actionsRepo()
			if err != nil || got != tt.want {
				t.Errorf("actionsRepo() = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestCIErrors(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	broken := t.TempDir()
	if err := os.Mkdir(filepath.Join(broken, stats.CIRunsFile), 0o700); err != nil {
		t.Fatal(err)
	}
	inActions := map[string]string{envRepository: "acme/shop"}
	tests := []struct {
		name  string
		env   map[string]string
		in    string
		args  []string
		want  string
		usage bool
	}{
		{name: "no directory given", env: inActions, want: "--dir", usage: true},
		{name: "outside GitHub Actions", args: []string{"--dir", dir}, in: oneCIRun, want: "GitHub Actions"},
		{name: "input that is not JSON", env: inActions, args: []string{"--dir", dir}, in: "<html>", want: "read the runs"},
		{name: "directory that does not exist", env: inActions, args: []string{"--dir", missing}, in: oneCIRun, want: missing},
		{name: "list that cannot be read", args: []string{"--dir", broken, "--list"}, want: stats.CIRunsFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := runCI(tt.env, tt.in, tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want one with %q", err, tt.want)
			}
			if errors.Is(err, errUsage) != tt.usage {
				t.Errorf("usage error = %v, want %v", !tt.usage, tt.usage)
			}
		})
	}
}

// The file is in a branch that others can write to.
func TestCIListDropsUnprintableCharacters(t *testing.T) {
	dir := t.TempDir()
	line, err := json.Marshal(stats.Run{
		Schema: stats.Schema, Repo: "r", Source: stats.SourceCI, ID: "42\x1b[2J", Attempt: 1,
		At: testNow, Command: "ci", Result: stats.Passed,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, stats.CIRunsFile), append(line, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := runCI(nil, "", "--dir", dir, "--list"); err != nil || out != "42[2J\t1\n" {
		t.Errorf("list = %q, %v", out, err)
	}
}
