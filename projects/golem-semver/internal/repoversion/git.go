package repoversion

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// ExecGit implements Git by shelling out to the git binary in a working
// directory.
type ExecGit struct {
	// WorkDir is the directory git commands run in.
	WorkDir string
}

// run executes a git command and returns its trimmed stdout.
func (g ExecGit) run(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = g.WorkDir
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return "", fmt.Errorf("git %s failed: %s", strings.Join(args, " "), strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", fmt.Errorf("git %s failed: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

// Height returns the first-parent commit count from HEAD.
func (g ExecGit) Height() (int, error) {
	out, err := g.run("rev-list", "--first-parent", "--count", "HEAD")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(out)
}

// ShortSHA returns HEAD's abbreviated commit hash.
func (g ExecGit) ShortSHA() (string, error) {
	return g.run("rev-parse", "--short", "HEAD")
}

// TagExists reports whether the given tag already exists.
func (g ExecGit) TagExists(tag string) (bool, error) {
	out, err := g.run("tag", "--list", tag)
	if err != nil {
		return false, err
	}
	return out != "", nil
}

// CreateTag creates a lightweight tag at HEAD, disabling GPG signing so it can
// never block on a passphrase prompt.
func (g ExecGit) CreateTag(tag string) error {
	_, err := g.run("-c", "tag.gpgSign=false", "tag", tag)
	return err
}
