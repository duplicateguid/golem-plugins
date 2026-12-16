package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
)

func TestBumpTable(t *testing.T) {
	cases := []struct {
		name  string
		start string
		opts  bumpOptions
		want  string
	}{
		{"major resets lower", "major: 1\nminor: 2\npatch: 3\n",
			bumpOptions{component: "major"}, "major: 2\nminor: 0\npatch: 0\n"},
		{"minor resets patch", "major: 1\nminor: 2\npatch: 3\n",
			bumpOptions{component: "minor"}, "major: 1\nminor: 3\npatch: 0\n"},
		{"patch increments", "major: 1\nminor: 2\npatch: 3\n",
			bumpOptions{component: "patch"}, "major: 1\nminor: 2\npatch: 4\n"},
		{"patch from zero", "major: 0\nminor: 0\npatch: 0\n",
			bumpOptions{component: "patch"}, "major: 0\nminor: 0\npatch: 1\n"},
		{"major from zero", "major: 0\nminor: 0\npatch: 0\n",
			bumpOptions{component: "major"}, "major: 1\nminor: 0\npatch: 0\n"},
		{"numeric bump preserves prerelease label", "major: 1\nminor: 2\npatch: 3\nname: alpha\n",
			bumpOptions{component: "patch"}, "major: 1\nminor: 2\npatch: 4\nname: alpha\n"},
		{"bump with --release cuts release", "major: 1\nminor: 2\npatch: 3\nname: alpha\n",
			bumpOptions{component: "patch", release: true}, "major: 1\nminor: 2\npatch: 4\n"},
		{"bump with --pre sets label", "major: 1\nminor: 2\npatch: 3\n",
			bumpOptions{component: "minor", pre: "beta", preSet: true}, "major: 1\nminor: 3\npatch: 0\nname: beta\n"},
		{"label-only --pre no bump", "major: 1\nminor: 2\npatch: 3\n",
			bumpOptions{pre: "rc", preSet: true}, "major: 1\nminor: 2\npatch: 3\nname: rc\n"},
		{"label-only --release clears", "major: 1\nminor: 2\npatch: 3\nname: alpha\n",
			bumpOptions{release: true}, "major: 1\nminor: 2\npatch: 3\n"},
		{"--pre relabels existing prerelease", "major: 1\nminor: 2\npatch: 3\nname: alpha\n",
			bumpOptions{pre: "beta", preSet: true}, "major: 1\nminor: 2\npatch: 3\nname: beta\n"},
		{"tagPrefix and build preserved across bump",
			"major: 1\nminor: 2\npatch: 3\ntagPrefix: mytool/v\nbuild: ci.42\n",
			bumpOptions{component: "patch"},
			"major: 1\nminor: 2\npatch: 4\ntagPrefix: mytool/v\nbuild: ci.42\n"},
		{"non-canonical input is rewritten in canonical order",
			"patch: 3\nname: alpha\nmajor: 1\nminor: 2\n",
			bumpOptions{component: "patch", release: true},
			"major: 1\nminor: 2\npatch: 4\n"},
		{"--release=false preserves label across bump", "major: 1\nminor: 2\npatch: 3\nname: alpha\n",
			bumpOptions{component: "patch", release: false}, "major: 1\nminor: 2\npatch: 4\nname: alpha\n"},
		{"--pre with --release=false sets label", "major: 1\nminor: 2\npatch: 3\n",
			bumpOptions{pre: "beta", preSet: true, release: false}, "major: 1\nminor: 2\npatch: 3\nname: beta\n"},
		{"--pre multi-identifier label", "major: 1\nminor: 2\npatch: 3\n",
			bumpOptions{pre: "rc.1", preSet: true}, "major: 1\nminor: 2\npatch: 3\nname: rc.1\n"},
		{"--pre hyphenated numeric label", "major: 1\nminor: 2\npatch: 3\n",
			bumpOptions{pre: "0.3.7-alpha", preSet: true}, "major: 1\nminor: 2\npatch: 3\nname: 0.3.7-alpha\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			f := filepath.Join(dir, "version.yaml")
			writeFile(t, f, tc.start)
			opts := tc.opts
			opts.path = f
			c, out, _ := newTestCmd()
			if err := runBump(c, &opts); err != nil {
				t.Fatalf("runBump: %v", err)
			}
			got, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Errorf("file = %q, want %q", got, tc.want)
			}
			if out.String() != "" {
				t.Errorf("write mode should not print, got %q", out.String())
			}
		})
	}
}

func TestBumpDryRun(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 1\nminor: 2\npatch: 3\n")

	c, out, _ := newTestCmd()
	if err := runBump(c, &bumpOptions{component: "minor", path: f, dryRun: true}); err != nil {
		t.Fatal(err)
	}
	if out.String() != "major: 1\nminor: 3\npatch: 0\n" {
		t.Errorf("dry-run stdout = %q", out.String())
	}
	// The file must be left untouched by a dry run.
	if got, _ := os.ReadFile(f); string(got) != "major: 1\nminor: 2\npatch: 3\n" {
		t.Errorf("dry-run must not write; file = %q", got)
	}
}

func TestBumpErrors(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 1\nminor: 2\npatch: 3\n")
	bad := filepath.Join(dir, "bad.yaml")
	writeFile(t, bad, "not-a-version\n")

	cases := []struct {
		name string
		opts bumpOptions
		want int
	}{
		{"unknown component", bumpOptions{component: "huge", path: f}, ExitUsage},
		{"nothing to do", bumpOptions{path: f}, ExitUsage},
		{"release false alone is nothing to do", bumpOptions{path: f, release: false}, ExitUsage},
		{"pre and release conflict", bumpOptions{component: "patch", path: f, preSet: true, release: true}, ExitUsage},
		{"empty pre label", bumpOptions{component: "patch", path: f, pre: "", preSet: true}, ExitUsage},
		{"pre leading zero", bumpOptions{component: "patch", path: f, pre: "01", preSet: true}, ExitUsage},
		{"pre with hash", bumpOptions{component: "patch", path: f, pre: "alpha#1", preSet: true}, ExitUsage},
		{"pre leading space", bumpOptions{component: "patch", path: f, pre: " alpha", preSet: true}, ExitUsage},
		{"pre trailing space", bumpOptions{component: "patch", path: f, pre: "alpha ", preSet: true}, ExitUsage},
		{"pre with newline injection", bumpOptions{component: "patch", path: f, pre: "alpha\npatch: 999", preSet: true}, ExitUsage},
		{"read error", bumpOptions{component: "patch", path: filepath.Join(dir, "nope.yaml")}, ExitRuntime},
		{"parse error", bumpOptions{component: "patch", path: bad}, ExitRuntime},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := tc.opts
			c, _, _ := newTestCmd()
			if code := exitCode(t, runBump(c, &opts)); code != tc.want {
				t.Errorf("code = %d, want %d", code, tc.want)
			}
		})
	}
}

func TestBumpInjectionLeavesFileUntouched(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	const original = "major: 1\nminor: 2\npatch: 3\n"
	writeFile(t, f, original)

	// A newline-bearing --pre would inject a second field if written; validation
	// must reject it (exit 2) and leave version.yaml byte-for-byte untouched.
	c, _, _ := newTestCmd()
	err := runBump(c, &bumpOptions{component: "patch", path: f, pre: "alpha\npatch: 999", preSet: true})
	if code := exitCode(t, err); code != ExitUsage {
		t.Fatalf("injection code = %d, want %d", code, ExitUsage)
	}
	if got, _ := os.ReadFile(f); string(got) != original {
		t.Errorf("rejected injection must not write; file = %q", got)
	}
}

func TestBumpReleaseFalseThroughRoot(t *testing.T) {
	// The real bug: pflag reports Changed("release")==true for --release=false,
	// so keying the release action on "was the flag mentioned" would wrongly cut
	// the release. --release=false must preserve the prerelease label.
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 4\nminor: 1\npatch: 0\nname: alpha\n")

	root := NewRootCmd()
	root.PersistentPreRunE = nil
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{cmdBump, "patch", "--release=false", "--path", f})
	if err := root.Execute(); err != nil {
		t.Fatalf("bump --release=false via root: %v", err)
	}
	if got, _ := os.ReadFile(f); string(got) != "major: 4\nminor: 1\npatch: 1\nname: alpha\n" {
		t.Errorf("--release=false root bump = %q, want label preserved", got)
	}
}

func TestBumpWriteErrors(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 1\nminor: 2\npatch: 3\n")

	// A dry-run whose stdout writer fails surfaces a runtime error.
	c := &cobra.Command{}
	c.SetOut(failWriter{})
	c.SetErr(&bytes.Buffer{})
	if code := exitCode(t, runBump(c, &bumpOptions{component: "patch", path: f, dryRun: true})); code != ExitRuntime {
		t.Errorf("dry-run write error code = %d, want %d", code, ExitRuntime)
	}

	// The target file is readable but the rewrite fails.
	stubWriteFileErr(t)
	c2, _, _ := newTestCmd()
	if code := exitCode(t, runBump(c2, &bumpOptions{component: "patch", path: f})); code != ExitRuntime {
		t.Errorf("file write error code = %d, want %d", code, ExitRuntime)
	}
}

func TestBumpThroughRoot(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "version.yaml")
	writeFile(t, f, "major: 4\nminor: 1\npatch: 0\nname: alpha\n")

	// Exercises the args + flags.Changed("release") wiring end to end.
	root := NewRootCmd()
	root.PersistentPreRunE = nil
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{cmdBump, "patch", "--release", "--path", f})
	if err := root.Execute(); err != nil {
		t.Fatalf("bump via root: %v", err)
	}
	if got, _ := os.ReadFile(f); string(got) != "major: 4\nminor: 1\npatch: 1\n" {
		t.Errorf("root bump = %q", got)
	}
}

func TestBumpFlagError(t *testing.T) {
	root := NewRootCmd()
	root.PersistentPreRunE = nil
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{cmdBump, "--not-a-flag"})
	if code := exitCode(t, root.Execute()); code != ExitUsage {
		t.Errorf("flag error code = %d, want %d", code, ExitUsage)
	}
}

// Cobra's own positional-argument validators return a plain error, so without
// exitArgs a malformed invocation would escape the documented exit contract.
func TestBumpArgCountExitCodes(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"two components", []string{cmdBump, "major", "minor"}},
		{"component plus stray value", []string{cmdBump, "patch", "extra"}},
		{"three components", []string{cmdBump, "major", "minor", "patch"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := NewRootCmd()
			root.PersistentPreRunE = nil
			root.SetOut(&bytes.Buffer{})
			root.SetErr(&bytes.Buffer{})
			root.SetArgs(tc.args)
			if code := exitCode(t, root.Execute()); code != ExitUsage {
				t.Errorf("arg count code = %d, want %d", code, ExitUsage)
			}
		})
	}
}
