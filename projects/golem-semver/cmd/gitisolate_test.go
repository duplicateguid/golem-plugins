package cmd

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
)

const (
	envHome         = "HOME"
	envGitGlobal    = "GIT_CONFIG_GLOBAL"
	envGitSystem    = "GIT_CONFIG_SYSTEM"
	envXDGConfig    = "XDG_CONFIG_HOME"
	gitGlobalName   = ".gitconfig"
	isolationPrefix = "golem-semver-test-home-"
)

// isolateGitGlobal points every global git setting at dir for the test: HOME,
// XDG_CONFIG_HOME, and an explicit GIT_CONFIG_GLOBAL file (which overrides
// HOME, so a caller that exported it cannot redirect a --global write at the
// real user config). The system config is switched off.
func isolateGitGlobal(t *testing.T, dir string) {
	t.Helper()
	t.Setenv(envHome, dir)
	t.Setenv(envXDGConfig, filepath.Join(dir, ".config"))
	t.Setenv(envGitGlobal, filepath.Join(dir, gitGlobalName))
	t.Setenv(envGitSystem, os.DevNull)
}

// globalGitConfigPath is where `git config --global` would write given env.
func globalGitConfigPath(getenv func(string) string) string {
	if p := getenv(envGitGlobal); p != "" {
		return p
	}
	if h := getenv(envHome); h != "" {
		return filepath.Join(h, gitGlobalName)
	}
	return ""
}

// insideDir reports whether path is dir or below it.
func insideDir(path, dir string) bool {
	if path == "" || dir == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// guardGlobalGitConfig returns an error when the global git config path
// resolves inside realHome, where a test would corrupt the user's own file.
func guardGlobalGitConfig(getenv func(string) string, realHome string) error {
	p := globalGitConfigPath(getenv)
	if insideDir(p, realHome) {
		return fmt.Errorf("global git config %q is inside the real home %q: run the tests with an isolated HOME and GIT_CONFIG_GLOBAL", p, realHome)
	}
	return nil
}

// realHomeDir is the invoking user's home directory from the account database,
// independent of the HOME variable a caller may have overridden.
func realHomeDir() string {
	if u, err := user.Current(); err == nil {
		return u.HomeDir
	}
	return ""
}

// isolateProcessGitEnv gives the whole test process a private global git
// config, after verifying it does not land in the real home. It returns a
// cleanup function.
func isolateProcessGitEnv() (func(), error) {
	dir, err := os.MkdirTemp("", isolationPrefix)
	if err != nil {
		return nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	set := map[string]string{
		envHome:      dir,
		envXDGConfig: filepath.Join(dir, ".config"),
		envGitGlobal: filepath.Join(dir, gitGlobalName),
		envGitSystem: os.DevNull,
	}
	for k, v := range set {
		if err := os.Setenv(k, v); err != nil {
			cleanup()
			return nil, err
		}
	}
	if err := guardGlobalGitConfig(os.Getenv, realHomeDir()); err != nil {
		cleanup()
		return nil, err
	}
	return cleanup, nil
}

func TestGuardGlobalGitConfig(t *testing.T) {
	const real = "/home/someone"
	cases := []struct {
		name    string
		env     map[string]string
		wantErr bool
	}{
		{"explicit file inside real home", map[string]string{envGitGlobal: real + "/.gitconfig"}, true},
		{"explicit file in subdir of real home", map[string]string{envGitGlobal: real + "/x/y"}, true},
		{"home only, real home", map[string]string{envHome: real}, true},
		{"explicit file outside wins over real HOME", map[string]string{envGitGlobal: "/tmp/x/.gitconfig", envHome: real}, false},
		{"home elsewhere", map[string]string{envHome: "/tmp/h"}, false},
		{"sibling with shared prefix", map[string]string{envGitGlobal: real + "2/.gitconfig"}, false},
		{"nothing set", map[string]string{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := guardGlobalGitConfig(func(k string) string { return tc.env[k] }, real)
			if (err != nil) != tc.wantErr {
				t.Errorf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
	if err := guardGlobalGitConfig(func(string) string { return real + "/.gitconfig" }, ""); err != nil {
		t.Errorf("unknown real home must not fail: %v", err)
	}
}

func TestIsolateGitGlobalSetsEveryGitConfigVariable(t *testing.T) {
	dir := t.TempDir()
	isolateGitGlobal(t, dir)
	if got := os.Getenv(envGitGlobal); got != filepath.Join(dir, gitGlobalName) {
		t.Errorf("%s = %q", envGitGlobal, got)
	}
	if os.Getenv(envHome) != dir || os.Getenv(envGitSystem) != os.DevNull {
		t.Errorf("HOME=%q system=%q", os.Getenv(envHome), os.Getenv(envGitSystem))
	}
}

func TestProcessGitEnvIsPrivate(t *testing.T) {
	// TestMain has already isolated the process: the guard must hold now.
	if err := guardGlobalGitConfig(os.Getenv, realHomeDir()); err != nil {
		t.Fatal(err)
	}
}
