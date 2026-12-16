package cmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func TestExitError(t *testing.T) {
	base := errors.New("boom")
	e := &ExitError{Code: ExitRuntime, Err: base}
	if e.Error() != "boom" {
		t.Errorf("Error() = %q", e.Error())
	}
	if !errors.Is(e, base) {
		t.Error("Unwrap should expose the cause")
	}
}

func TestVersionCommand(t *testing.T) {
	c, out, _ := newTestCmd()
	cmd := newVersionCmd()
	cmd.SetOut(out)
	if err := cmd.RunE(cmd, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "golem-semver version:") {
		t.Errorf("output = %q", out.String())
	}
	_ = c

	// Write failure surfaces as an error.
	failing := newVersionCmd()
	failing.SetOut(failWriter{})
	if failing.RunE(failing, nil) == nil {
		t.Error("expected write error")
	}
}

func TestNewRootCmdFlagError(t *testing.T) {
	root := NewRootCmd()
	root.PersistentPreRunE = nil
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{"--not-a-flag"})
	err := root.Execute()
	if code := exitCode(t, err); code != ExitUsage {
		t.Errorf("flag error code = %d, want %d", code, ExitUsage)
	}
}

func TestInitConfigDefaultsMissing(t *testing.T) {
	viper.Reset()
	prev := configFile
	configFile = ""
	t.Cleanup(func() { configFile = prev })
	// Run in an empty dir with a temp HOME so no golem-semver.yaml is found.
	chdir(t, t.TempDir())
	t.Setenv("HOME", t.TempDir())
	if err := initConfig(); err != nil {
		t.Errorf("missing config should not error: %v", err)
	}
}

func TestInitConfigExplicitFile(t *testing.T) {
	viper.Reset()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "golem-semver.yaml")
	if err := os.WriteFile(cfg, []byte("some-key: some-value\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	prev := configFile
	configFile = cfg
	t.Cleanup(func() { configFile = prev; viper.Reset() })
	if err := initConfig(); err != nil {
		t.Fatalf("explicit config: %v", err)
	}
	if viper.GetString("some-key") != "some-value" {
		t.Errorf("config not loaded: %q", viper.GetString("some-key"))
	}
}

func TestInitConfigExplicitMissingErrors(t *testing.T) {
	viper.Reset()
	prev := configFile
	configFile = filepath.Join(t.TempDir(), "nope.yaml")
	t.Cleanup(func() { configFile = prev; viper.Reset() })
	if initConfig() == nil {
		t.Error("explicit missing config should error")
	}
}

// childNamed returns the top-level command with the given name from a fresh root.
func childNamed(t *testing.T, name string) *cobra.Command {
	t.Helper()
	root := NewRootCmd()
	for _, c := range root.Commands() {
		if c.Name() == name {
			return c
		}
	}
	t.Fatalf("no child command %q", name)
	return nil
}

func TestRootPreRun(t *testing.T) {
	viper.Reset()
	prev := configFile
	configFile = ""
	t.Cleanup(func() { configFile = prev; viper.Reset() })
	chdir(t, t.TempDir())
	t.Setenv("HOME", t.TempDir())

	cmd := childNamed(t, "version")
	cmd.SetErr(&bytes.Buffer{})
	if err := rootPreRun(cmd, nil); err != nil {
		t.Errorf("rootPreRun: %v", err)
	}
}

func TestRootPreRunConfigError(t *testing.T) {
	viper.Reset()
	prev := configFile
	t.Cleanup(func() { configFile = prev; viper.Reset() })

	// childNamed builds a root command whose --config flag resets configFile, so
	// set the missing path only after the command exists.
	cmd := childNamed(t, "version")
	cmd.SetErr(&bytes.Buffer{})
	configFile = filepath.Join(t.TempDir(), "missing.yaml")
	if code := exitCode(t, rootPreRun(cmd, nil)); code != ExitUsage {
		t.Errorf("config error code = %d, want %d", code, ExitUsage)
	}
}

func TestExecute(t *testing.T) {
	viper.Reset()
	prev := configFile
	configFile = ""
	t.Cleanup(func() { configFile = prev; viper.Reset() })
	chdir(t, t.TempDir())
	t.Setenv("HOME", t.TempDir())

	oldArgs := os.Args
	os.Args = []string{progName, "version"}
	t.Cleanup(func() { os.Args = oldArgs })
	if err := Execute(); err != nil {
		t.Errorf("Execute: %v", err)
	}
}

var _ = cobra.Command{}

func TestInitConfigMalformedDefault(t *testing.T) {
	viper.Reset()
	prev := configFile
	configFile = ""
	t.Cleanup(func() { configFile = prev; viper.Reset() })
	dir := t.TempDir()
	// A malformed golem-semver.yaml in the search path yields a parse error, which is
	// not viper's "not found" sentinel, so initConfig must surface it.
	if err := os.WriteFile(filepath.Join(dir, "golem-semver.yaml"), []byte("::: not yaml :::\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	chdir(t, dir)
	t.Setenv("HOME", t.TempDir())
	if initConfig() == nil {
		t.Error("malformed default config should error")
	}
}
