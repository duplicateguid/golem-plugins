package cmd

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"charm.land/fang/v2"
	"gopkg.in/yaml.v3"
)

func TestExitCodes(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want int
		msg  string
	}{
		{name: "success", args: []string{cmdShow}, want: exitOK, msg: "No runs saved yet"},
		{name: "bare invocation", want: exitOK, msg: cmdShow},
		{name: "failure", args: []string{cmdShow, "--config", os.DevNull}, want: exitFailed, msg: "stats files"},
		{name: "unknown flag", args: []string{cmdShow, "--dayz"}, want: exitUsage, msg: "unknown flag"},
		{name: "mistyped subcommand", args: []string{"shwo"}, want: exitUnknownSubcommand, msg: cmdShow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := newRootCmd(newFixture(t).app)
			var out bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&out)
			root.SetArgs(append([]string{}, tt.args...))
			if got := execute(root, "1.2.3"); got != tt.want {
				t.Errorf("exit = %d, want %d\n%s", got, tt.want, out.String())
			}
			if !strings.Contains(strings.ToLower(out.String()), strings.ToLower(tt.msg)) {
				t.Errorf("output does not mention %q:\n%s", tt.msg, out.String())
			}
		})
	}
}

func TestExecuteUsesProcessArguments(t *testing.T) {
	args, stdout := os.Args, os.Stdout
	t.Cleanup(func() { os.Args, os.Stdout = args, stdout })
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = devNull.Close() })
	os.Args, os.Stdout = []string{"golem-stats", "--version"}, devNull
	if got := Execute("1.2.3"); got != exitOK {
		t.Errorf("exit = %d", got)
	}
	if width, dark := stdoutTerminal(); width != 0 || !dark {
		t.Errorf("stdoutTerminal() = %d, %v for a file", width, dark)
	}
}

func TestParseVersionYAML(t *testing.T) {
	tests := map[string]string{
		"major: 0\nminor: 1\npatch: 0\n": "0.1.0",
		"major: 1\n":                     devVersion,
		"[":                              devVersion,
	}
	for in, want := range tests {
		if got := ParseVersionYAML([]byte(in)); got != want {
			t.Errorf("ParseVersionYAML(%q) = %q, want %q", in, got, want)
		}
	}
}

// The manifest stands in for the describe call where that has not run yet.
func TestManifestMatchesCommands(t *testing.T) {
	raw, _ := readManifest(t)
	var m struct {
		Version     string
		Subcommands []struct {
			Name    string
			Default bool
		}
	}
	if err := yaml.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if want := ParseVersionYAML(readVersionYAML(t)); m.Version != want {
		t.Errorf("plugin.yaml has version %s, version.yaml %s", m.Version, want)
	}
	described := describeChildren(newRootCmd(&app{}), 1)
	if len(m.Subcommands) != len(described) {
		t.Fatalf("plugin.yaml has %d subcommands, want %d", len(m.Subcommands), len(described))
	}
	for i, c := range described {
		if s := m.Subcommands[i]; s.Name != c.Name || s.Default != c.Default {
			t.Errorf("subcommand %+v, want %s with default %v", s, c.Name, c.Default)
		}
	}
}

func TestErrorsAreRenderedVerbatim(t *testing.T) {
	const message = "github.com/acme/shop is broken:\n\n    run `gol stats --clear`"
	tests := []struct {
		name string
		err  error
		hint bool
	}{
		{name: "failure", err: errors.New(message)},
		{name: "usage", err: exitError{errors.New(message), errUsage}, hint: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			renderError(&out, fang.Styles{}, tt.err)
			// Lipgloss pads each line of a block to a common width.
			lines := strings.Split(out.String(), "\n")
			for i := range lines {
				lines[i] = strings.TrimRight(lines[i], " ")
			}
			got := strings.Join(lines, "\n")
			if !strings.Contains(got, message+"\n") || strings.Contains(got, "for usage.") != tt.hint {
				t.Errorf("rendered as:\n%q", got)
			}
		})
	}
}
