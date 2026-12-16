// Command golem-semver is a deterministic versioning CLI, shipped as the Golem
// plugin `semver` and run as `gol semver <command>`.
//
// It keeps version work in one place: deterministic repo/component version
// calculation from version.yaml, deterministic version.yaml merge-conflict
// resolution, and selective build/component-release resolution from a
// repository-owned component manifest.
//
// The command tree is repository-agnostic: repository-specific policy lives in
// data (version.yaml, components.yaml), never in this binary.
package main

import (
	"errors"
	"fmt"
	"os"

	"udit.ca/golem-semver/cmd"
)

// execute is a seam so tests can substitute the command tree runner.
var execute = cmd.Execute

func main() {
	os.Exit(run())
}

// run executes the command tree and maps any failure to a stable exit code.
// fang renders the error itself, so run only translates it to an exit code.
func run() int {
	err := execute()
	if err == nil {
		return cmd.ExitOK
	}
	var exit *cmd.ExitError
	if errors.As(err, &exit) {
		return exit.Code
	}
	_, _ = fmt.Fprintln(os.Stderr, "error:", err)
	return 1
}
