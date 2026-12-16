package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// guardScript is the workspace guard, two levels above this module.
const guardScript = "../../.github/scripts/assert-no-banned-terms.sh"

// planted builds each retired term from two halves so this file stays clean.
var planted = []string{
	"j" + "si", "4si" + "ght", "four" + "sight", "ba" + "rc", "deploy" + "ctl",
	"j" + "sitelecom", "no" + "va.", "d" + "vm", "sir" + "ius", "mint" + "aka",
	"ori" + "on", "rig" + "el", "tr" + "ctl", "pki" + "-stack", "cli" + "-hub",
	"laughing" + "-couscous",
}

// guardRepo creates a throwaway git repository isolated from user git config.
func guardRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, role := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+role+"_NAME", "tester")
		t.Setenv("GIT_"+role+"_EMAIL", "tester@example.invalid")
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	return dir
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = dir
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func plant(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// runGuard runs the guard against dir and returns its exit status and output.
func runGuard(t *testing.T, dir string, args ...string) (int, string) {
	t.Helper()
	command := exec.Command("bash", append([]string{guardScript, "--repo", dir}, args...)...)
	out, err := command.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), string(out)
	}
	if err != nil {
		t.Fatalf("running the guard: %v", err)
	}
	return 0, string(out)
}

func assertGuard(t *testing.T, dir string, want int, args ...string) {
	t.Helper()
	if code, out := runGuard(t, dir, args...); code != want {
		t.Errorf("guard %v exit = %d, want %d\n%s", args, code, want, out)
	}
}

func TestGuardPassesCleanRepo(t *testing.T) {
	dir := guardRepo(t)
	plant(t, dir, "notes.txt", "nothing to see\n")
	assertGuard(t, dir, 0)
}

func TestGuardCatchesEveryTermInContentAndNames(t *testing.T) {
	for _, term := range planted {
		dir := guardRepo(t)
		plant(t, dir, "notes.txt", "a line naming "+strings.ToUpper(term)+" here\n")
		assertGuard(t, dir, 1)

		dir = guardRepo(t)
		plant(t, dir, term+"-file.txt", "clean\n")
		assertGuard(t, dir, 1)
	}
}

func TestGuardChecksIndexAndCommitRange(t *testing.T) {
	dir := guardRepo(t)
	plant(t, dir, "notes.txt", "clean\n")
	gitIn(t, dir, "add", "-A")
	assertGuard(t, dir, 0, "--staged")
	gitIn(t, dir, "commit", "-q", "-m", "chore: clean")
	assertGuard(t, dir, 0, "HEAD")

	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "chore: drop "+planted[0])
	assertGuard(t, dir, 1, "HEAD")
}

func TestGuardIgnoresChecksumHashesOnly(t *testing.T) {
	dir := guardRepo(t)
	plant(t, dir, "go.sum", "example.com/mod v1.0.0 h1:ab"+planted[7]+"cd=\n")
	assertGuard(t, dir, 0)

	plant(t, dir, "go.sum", "example.com/"+planted[7]+" v1.0.0 h1:abcd=\n")
	assertGuard(t, dir, 1)
}

func TestGuardFailsClosedOutsideARepository(t *testing.T) {
	t.Setenv("GIT_CEILING_DIRECTORIES", os.TempDir())
	assertGuard(t, t.TempDir(), 2)
}
