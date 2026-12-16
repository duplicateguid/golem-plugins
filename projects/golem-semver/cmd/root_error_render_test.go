package cmd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// captureStderr swaps os.Stderr for a pipe, runs fn, and returns everything
// written to stderr. fang renders errors to root.ErrOrStderr() (os.Stderr by
// default), so this lets us assert on the exact bytes a user/consumer sees.
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	done := make(chan string, 1)
	go func() {
		var b bytes.Buffer
		_, _ = io.Copy(&b, r)
		done <- b.String()
	}()
	fn()
	_ = w.Close()
	os.Stderr = old
	return <-done
}

const errRenderManifest = `schemaVersion: 1
components:
  - id: app
    kind: component
    paths: ["projects/app/**"]
    versionSource: projects/app/version.yaml
    publishable: true
`

// TestErrorRenderingPreservesFlagTokens is a regression guard for the fang
// "title-case the first word" transform mangling a leading command-line flag
// token (e.g. "--version-evidence" -> "--Version-Evidence"). golem-semver's
// diagnostics are a consumer-tested contract, so every "--..." token must
// survive rendering byte-for-byte across usage errors.
func TestErrorRenderingPreservesFlagTokens(t *testing.T) {
	// NO_COLOR keeps colorprofile from emitting ANSI escapes without disabling
	// lipgloss text transforms, so the mangling path is still exercised.
	t.Setenv("NO_COLOR", "1")

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "components.yaml"), errRenderManifest)
	chdir(t, dir)

	cases := []struct {
		name    string
		args    []string
		want    []string // tokens that must appear verbatim
		notWant []string // mangled variants that must NOT appear
	}{
		{
			name:    "version-evidence rejected in git mode",
			args:    []string{"resolve", "release", "--manifest", "components.yaml", "--base", "HEAD", "--head", "HEAD", "--version-evidence", "app=1.0.0,1.1.0"},
			want:    []string{"--version-evidence", "--changed-paths-file"},
			notWant: []string{"--Version-Evidence", "--Changed-Paths-File"},
		},
		{
			name:    "unknown lowercase hyphenated flag",
			args:    []string{"resolve", "release", "--manifest", "components.yaml", "--changed-paths-file", "-", "--no-such-flag"},
			want:    []string{"--no-such-flag"},
			notWant: []string{"--No-Such-Flag"},
		},
	}

	origArgs := os.Args
	t.Cleanup(func() { os.Args = origArgs })

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStderr(t, func() {
				os.Args = append([]string{progName}, tc.args...)
				_ = Execute()
			})
			for _, tok := range tc.want {
				if !strings.Contains(out, tok) {
					t.Errorf("stderr missing exact flag token %q\n--- stderr ---\n%s", tok, out)
				}
			}
			for _, tok := range tc.notWant {
				if strings.Contains(out, tok) {
					t.Errorf("stderr contains mangled flag token %q (fang title-case leaked)\n--- stderr ---\n%s", tok, out)
				}
			}
		})
	}
}
