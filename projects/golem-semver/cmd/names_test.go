package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

// The names below are read by git, CI scripts and users, so they are spelled out
// literally: a change to any constant must be made here deliberately.

func TestMergeDriverRegisteredNames(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	chdir(t, dir)
	t.Setenv("HOME", t.TempDir())
	stubExecutable(t, "/opt/my plugins/it's 100%/golem-semver", nil)

	c, out, _ := newTestCmd()
	if err := installMergeDriver(c, false); err != nil {
		t.Fatalf("install: %v", err)
	}
	config := map[string]string{
		"merge.golem-semver-version.name": "golem-semver deterministic version.yaml resolver",
		"merge.golem-semver-version.driver": `sh -c 'case $("$0" version 2>/dev/null) in "golem-semver version: "*) ` +
			`exec "$0" resolve version-conflicts merge-driver -- "$@";; esac; ` +
			`exec git merge-file -L ours -L base -L theirs "$2" "$1" "$3"' ` +
			`'/opt/my plugins/it'\''s 100%%/golem-semver' %O %A %B %P`,
	}
	for key, want := range config {
		if got := strings.TrimSpace(runGit(t, dir, "config", "--local", "--get", key)); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, ".git", "info", "attributes"))
	if err != nil {
		t.Fatal(err)
	}
	want := "version.yaml merge=golem-semver-version\nhelm-charts/*/Chart.yaml merge=golem-semver-version\n"
	if string(data) != want {
		t.Errorf("attributes = %q, want %q", data, want)
	}
	if !strings.Contains(out.String(), "merge driver: golem-semver-version\n") {
		t.Errorf("install output = %q", out.String())
	}
}

func TestConfigNames(t *testing.T) {
	cases := map[string][2]string{
		"env prefix":      {envPrefix, "GOLEM_SEMVER"},
		"config file":     {configFileName, "golem-semver.yaml"},
		"user config dir": {userConfigDir, "$HOME/.config/golem-semver"},
		"release repo":    {releaseRepo, "duplicateguid/golem-plugins"},
	}
	for name, tc := range cases {
		if tc[0] != tc[1] {
			t.Errorf("%s = %q, want %q", name, tc[0], tc[1])
		}
	}
}

func TestInitConfigReadsUserConfigDirAndEnv(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	orig := configFile
	t.Cleanup(func() { configFile = orig })
	configFile = ""
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GOLEM_SEMVER_SOME_KEY", "from-env")
	chdir(t, t.TempDir())
	dir := filepath.Join(home, ".config", "golem-semver")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "golem-semver.yaml"), "file-key: from-file\n")

	if err := initConfig(); err != nil {
		t.Fatalf("initConfig: %v", err)
	}
	if got := viper.GetString("file-key"); got != "from-file" {
		t.Errorf("file-key = %q, want from-file", got)
	}
	if got := viper.GetString("some-key"); got != "from-env" {
		t.Errorf("some-key = %q, want from-env", got)
	}
}
