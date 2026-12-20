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
			if got := run(nil); got != tc.want {
				t.Fatalf("run() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestRunDescribeSkipsExecute(t *testing.T) {
	orig := execute
	t.Cleanup(func() { execute = orig })
	execute = func() error {
		t.Fatal("describe must not execute the command tree")
		return nil
	}
	if got := run([]string{cmd.DescribeArg}); got != cmd.ExitOK {
		t.Fatalf("run(describe) = %d, want %d", got, cmd.ExitOK)
	}
}

func TestRunExtraArgsAfterDescribeExecute(t *testing.T) {
	orig := execute
	t.Cleanup(func() { execute = orig })
	called := false
	execute = func() error { called = true; return nil }
	if got := run([]string{cmd.DescribeArg, "extra"}); got != cmd.ExitOK || !called {
		t.Fatalf("run = %d, executed = %v; extra args must fall through to the command tree", got, called)
	}
}
