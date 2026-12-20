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
	_ "embed"
	"errors"
	"fmt"
	"os"

	"udit.ca/golem-semver/cmd"
)

// execute is a seam so tests can substitute the command tree runner.
var execute = cmd.Execute

// manifestYAML is the plugin's plugin.yaml, which the describe call reports the
// name and version from. It can only be embedded here, beside the file.
//
//go:embed plugin.yaml
var manifestYAML []byte

func main() {
	os.Exit(run(os.Args[1:]))
}

// run answers the describe call when args is exactly it, before any command
// parsing; otherwise it executes the command tree and maps any failure to a
// stable exit code. fang renders the error itself, so run only translates it
// to an exit code.
func run(args []string) int {
	if code, ok := cmd.Describe(args, manifestYAML, os.Stdout, os.Stderr); ok {
		return code
	}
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
