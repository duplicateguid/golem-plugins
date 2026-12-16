package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"udit.ca/golem-semver/cmd"
	"udit.ca/golem-semver/internal/version"
)

// pluginName and hostHelp are read by the Golem host: the plugin is registered
// as `gol semver`, and `help` must be declared because the host answers --help
// itself, leaving `help` as the only route to the binary's flag help.
const (
	pluginName = "semver"
	hostHelp   = "help"
)

type pluginManifest struct {
	APIVersion       string            `yaml:"apiVersion"`
	Name             string            `yaml:"name"`
	Version          string            `yaml:"version"`
	ShortDescription string            `yaml:"shortDescription"`
	Command          string            `yaml:"command"`
	Homepage         string            `yaml:"homepage"`
	GolemMajor       int               `yaml:"golemMajor"`
	Examples         []string          `yaml:"examples"`
	Hooks            map[string]string `yaml:"hooks"`
	Subcommands      []struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	} `yaml:"subcommands"`
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func loadManifest(t *testing.T) pluginManifest {
	t.Helper()
	var m pluginManifest
	if err := yaml.Unmarshal(readFile(t, "plugin.yaml"), &m); err != nil {
		t.Fatalf("parsing plugin.yaml: %v", err)
	}
	return m
}

func TestPluginManifestIdentity(t *testing.T) {
	m := loadManifest(t)
	cases := map[string][2]string{
		"apiVersion": {m.APIVersion, "golem.udit.ca/v2"},
		"name":       {m.Name, pluginName},
		"command":    {m.Command, "./bin/" + cmd.NewRootCmd().Name()},
		"homepage":   {m.Homepage, "https://github.com/duplicateguid/golem-semver"},
		"golemMajor": {fmt.Sprint(m.GolemMajor), "1"},
		"install":    {m.Hooks["install"], "task build"},
		"update":     {m.Hooks["update"], "task build"},
	}
	for field, tc := range cases {
		if tc[0] != tc[1] {
			t.Errorf("%s = %q, want %q", field, tc[0], tc[1])
		}
	}
	if m.ShortDescription == "" {
		t.Error("shortDescription is empty")
	}
}

func TestPluginManifestVersionMatchesVersionFile(t *testing.T) {
	v, err := version.ParseYAML(string(readFile(t, "version.yaml")))
	if err != nil {
		t.Fatalf("parsing version.yaml: %v", err)
	}
	want := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if got := loadManifest(t).Version; got != want {
		t.Errorf("plugin.yaml version = %q, version.yaml = %q", got, want)
	}
}

// workspaceVersionFile versions the repository; it is released in step with the
// plugin, so the two files must not drift.
const workspaceVersionFile = "../../version.yaml"

func TestWorkspaceVersionMatchesPluginVersion(t *testing.T) {
	workspace := string(readFile(t, workspaceVersionFile))
	if plugin := string(readFile(t, "version.yaml")); workspace != plugin {
		t.Errorf("%s = %q, plugin version.yaml = %q", workspaceVersionFile, workspace, plugin)
	}
}

func TestPluginManifestSubcommandsMatchCommandTree(t *testing.T) {
	commands := cmd.NewRootCmd().Commands()
	want := make([]string, 0, len(commands)+1)
	want = append(want, hostHelp)
	for _, c := range commands {
		want = append(want, c.Name())
	}
	subcommands := loadManifest(t).Subcommands
	got := make([]string, 0, len(subcommands))
	for _, sub := range subcommands {
		got = append(got, sub.Name)
		if sub.Description == "" {
			t.Errorf("subcommand %q has no description", sub.Name)
		}
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("subcommands = %v, want %v", got, want)
	}
}

func TestPluginManifestExamplesAreRunnable(t *testing.T) {
	examples := loadManifest(t).Examples
	if len(examples) == 0 {
		t.Fatal("plugin.yaml needs at least one example")
	}
	for _, example := range examples {
		rest, ok := strings.CutPrefix(example, "gol "+pluginName+" ")
		if !ok {
			t.Errorf("example %q does not start with the plugin invocation", example)
			continue
		}
		args := strings.Fields(rest)
		if args[0] == hostHelp {
			args = args[1:]
		}
		assertParses(t, example, args)
	}
}

// assertParses fails unless args name a command of the tree and use only flags
// that command defines.
func assertParses(t *testing.T, example string, args []string) {
	t.Helper()
	root := cmd.NewRootCmd()
	command, rest, err := root.Find(args)
	if err != nil || command == root {
		t.Errorf("example %q names no command: %v", example, err)
		return
	}
	if err := command.ParseFlags(rest); err != nil {
		t.Errorf("example %q: %v", example, err)
	}
}
