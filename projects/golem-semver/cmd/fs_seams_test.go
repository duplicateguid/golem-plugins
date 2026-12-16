package cmd

import (
	"errors"
	"io/fs"
	"os"
	"testing"
)

// errInjectedWrite and errInjectedMkdir are the sentinel failures injected into
// the filesystem seams, so a test can assert the failure it caused rather than
// an incidental one.
var (
	errInjectedWrite = errors.New("injected write failure")
	errInjectedMkdir = errors.New("injected mkdir failure")
)

// stubWriteFileErr makes every [writeFileFn] call fail for the duration of the
// test. Injection replaces chmod-based tests, which root silently defeats.
func stubWriteFileErr(t *testing.T) {
	t.Helper()
	restore := writeFileFn
	writeFileFn = func(string, []byte, fs.FileMode) error { return errInjectedWrite }
	t.Cleanup(func() { writeFileFn = restore })
}

// stubMkdirAllErr makes every [mkdirAllFn] call fail for the duration of the
// test, leaving [writeFileFn] intact so the mkdir branch is what is exercised.
func stubMkdirAllErr(t *testing.T) {
	t.Helper()
	restore := mkdirAllFn
	mkdirAllFn = func(string, fs.FileMode) error { return errInjectedMkdir }
	t.Cleanup(func() { mkdirAllFn = restore })
}

func TestFilesystemSeamsDefaultToOSImplementations(t *testing.T) {
	dir := t.TempDir()
	if err := mkdirAllFn(dir+"/sub", 0o755); err != nil {
		t.Fatalf("mkdirAllFn: %v", err)
	}
	if err := writeFileFn(dir+"/sub/f", []byte("x"), 0o644); err != nil {
		t.Fatalf("writeFileFn: %v", err)
	}
	got, err := os.ReadFile(dir + "/sub/f")
	if err != nil || string(got) != "x" {
		t.Errorf("readback = (%q, %v), want (\"x\", nil)", got, err)
	}
}

func TestFilesystemSeamStubsRestoreAfterTest(t *testing.T) {
	t.Run("stubbed", func(t *testing.T) {
		stubWriteFileErr(t)
		stubMkdirAllErr(t)
		if err := writeFileFn("ignored", nil, 0o644); !errors.Is(err, errInjectedWrite) {
			t.Errorf("writeFileFn = %v, want %v", err, errInjectedWrite)
		}
		if err := mkdirAllFn("ignored", 0o755); !errors.Is(err, errInjectedMkdir) {
			t.Errorf("mkdirAllFn = %v, want %v", err, errInjectedMkdir)
		}
	})
	dir := t.TempDir()
	if err := mkdirAllFn(dir+"/sub", 0o755); err != nil {
		t.Errorf("mkdirAllFn not restored: %v", err)
	}
	if err := writeFileFn(dir+"/sub/f", []byte("x"), 0o644); err != nil {
		t.Errorf("writeFileFn not restored: %v", err)
	}
}
