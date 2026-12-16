package main

import (
	"errors"
	"testing"

	"udit.ca/golem-semver/cmd"
)

func TestRun(t *testing.T) {
	orig := execute
	t.Cleanup(func() { execute = orig })

	cases := []struct {
		name string
		err  error
		want int
	}{
		{"success", nil, cmd.ExitOK},
		{"exit error carries code", &cmd.ExitError{Code: cmd.ExitManifest, Err: errors.New("bad")}, cmd.ExitManifest},
		{"conflict exit code", &cmd.ExitError{Code: cmd.ExitConflict, Err: errors.New("conflict")}, cmd.ExitConflict},
		{"plain error maps to 1", errors.New("boom"), 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			execute = func() error { return tc.err }
			if got := run(); got != tc.want {
				t.Fatalf("run() = %d, want %d", got, tc.want)
			}
		})
	}
}
