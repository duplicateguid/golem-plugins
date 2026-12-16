package selfupdate

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// readingFmt wraps a read failure with the name of the file being read.
const readingFmt = "reading %s: %w"

// maxBinarySize bounds extraction so a corrupt or hostile archive cannot fill
// the disk. Released binaries are ~11 MiB.
const maxBinarySize = 256 << 20

// verifyChecksum checks dir/asset against its entry in dir/checksums.txt.
// A missing file, missing entry or mismatch all fail closed.
func verifyChecksum(dir, asset string) error {
	want, err := expectedChecksum(filepath.Join(dir, checksumsName), asset)
	if err != nil {
		return err
	}
	got, err := fileSHA256(filepath.Join(dir, asset))
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("checksum mismatch for %s: got %s, want %s", asset, got, want)
	}
	return nil
}

// expectedChecksum returns the lower-case hex digest recorded for asset.
func expectedChecksum(checksumsPath, asset string) (string, error) {
	f, err := os.Open(checksumsPath)
	if err != nil {
		return "", fmt.Errorf(readingFmt, checksumsName, err)
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == asset {
			return strings.ToLower(fields[0]), nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf(readingFmt, checksumsName, err)
	}
	return "", fmt.Errorf("%s has no entry for %s", checksumsName, asset)
}

// fileSHA256 returns the lower-case hex SHA-256 of the file at p.
func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", fmt.Errorf(readingFmt, filepath.Base(p), err)
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("hashing %s: %w", filepath.Base(p), err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// extractBinary writes the single regular file named name from archivePath into
// dir and returns its path. The output path never derives from entry names.
func extractBinary(archivePath, dir, name string) (string, error) {
	out := filepath.Join(dir, "extracted-"+name)
	var err error
	if strings.HasSuffix(archivePath, ".zip") {
		err = extractFromZip(archivePath, name, out)
	} else {
		err = extractFromTarGz(archivePath, name, out)
	}
	if err != nil {
		return "", fmt.Errorf("extracting %s from %s: %w", name, filepath.Base(archivePath), err)
	}
	return out, nil
}

// errNotFound and errDuplicate classify an archive that does not contain
// exactly one matching binary.
var (
	errNotFound  = errors.New("binary not found in archive")
	errDuplicate = errors.New("archive contains more than one matching binary")
)

// extractFromTarGz copies the single regular entry whose base name is name.
func extractFromTarGz(archivePath, name, out string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()

	found := false
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg || path.Base(hdr.Name) != name {
			continue
		}
		if found {
			return errDuplicate
		}
		found = true
		if err := writeLimited(out, tr); err != nil {
			return err
		}
	}
	if !found {
		return errNotFound
	}
	return nil
}

// extractFromZip copies the single regular entry whose base name is name.
func extractFromZip(archivePath, name, out string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = zr.Close() }()

	var match *zip.File
	for _, f := range zr.File {
		if !f.Mode().IsRegular() || path.Base(f.Name) != name {
			continue
		}
		if match != nil {
			return errDuplicate
		}
		match = f
	}
	if match == nil {
		return errNotFound
	}
	rc, err := match.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	return writeLimited(out, rc)
}

// writeLimited copies at most maxBinarySize bytes from r into a new file at
// out, failing when r holds more.
func writeLimited(out string, r io.Reader) error {
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(f, io.LimitReader(r, maxBinarySize+1))
	closeErr := f.Close()
	if copyErr != nil {
		return copyErr
	}
	if n > maxBinarySize {
		return fmt.Errorf("binary exceeds %d bytes", maxBinarySize)
	}
	return closeErr
}
