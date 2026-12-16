package selfupdate

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// oldSuffix names the previous binary moved aside on Windows, where a running
// executable can be renamed but not overwritten or deleted.
const oldSuffix = ".old"

// stagePattern names the temporary file the new binary is staged in.
const stagePattern = ".golem-semver-update-*"

// replaceExecutable atomically swaps newBin in for exe, keeping exe's
// permissions. The new file is staged in exe's directory so the final rename
// never crosses filesystems.
func replaceExecutable(exe, newBin, goos string) error {
	info, err := os.Stat(exe)
	if err != nil {
		return fmt.Errorf("inspecting %s: %w", exe, err)
	}
	staged, err := stageBinary(newBin, filepath.Dir(exe), info.Mode().Perm())
	if err != nil {
		return err
	}
	if goos == goosWindows {
		err = swapWindows(exe, staged)
	} else {
		err = os.Rename(staged, exe)
	}
	if err != nil {
		_ = os.Remove(staged)
		return fmt.Errorf("replacing %s: %w", exe, err)
	}
	return nil
}

// stageBinary copies src into a new temporary file in dir with mode perm.
func stageBinary(src, dir string, perm fs.FileMode) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", fmt.Errorf("opening the downloaded binary: %w", err)
	}
	defer func() { _ = in.Close() }()

	out, err := os.CreateTemp(dir, stagePattern)
	if err != nil {
		return "", fmt.Errorf("cannot write to %s (re-run with permission to modify it): %w", dir, err)
	}
	staged := out.Name()
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if err := errors.Join(copyErr, closeErr, os.Chmod(staged, perm)); err != nil {
		_ = os.Remove(staged)
		return "", fmt.Errorf("staging the new binary: %w", err)
	}
	return staged, nil
}

// swapWindows moves the running exe aside, then moves staged into place,
// restoring the original if the second step fails. A leftover .old from a
// previous update is removed first when possible.
func swapWindows(exe, staged string) error {
	old := exe + oldSuffix
	if err := os.Remove(old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing the previous %s: %w", filepath.Base(old), err)
	}
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(staged, exe); err != nil {
		return errors.Join(err, os.Rename(old, exe))
	}
	return nil
}
