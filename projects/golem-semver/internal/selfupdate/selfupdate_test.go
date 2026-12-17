package selfupdate

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type archiveEntry struct {
	name string
	body string
	dir  bool
}

func tarGz(t *testing.T, entries []archiveEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		hdr := &tar.Header{Name: e.name, Mode: 0o755, Size: int64(len(e.body)), Typeflag: tar.TypeReg}
		if e.dir {
			hdr = &tar.Header{Name: e.name, Mode: 0o755, Typeflag: tar.TypeDir}
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipBytes(t *testing.T, entries []archiveEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		name := e.name
		if e.dir {
			name = strings.TrimSuffix(name, "/") + "/"
		}
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// releaseTag is this plugin's tag for version.
func releaseTag(version string) string { return tagPrefix + version }

// fakeGH serves the tag listing, `gh api .../releases/tags/<tag>` and
// `gh release download` from memory, writing the requested assets into --dir.
type fakeGH struct {
	// tags are the repository's tags that match the listed prefix.
	tags []string
	// absent tags have no release; hidden ones are drafts or prereleases.
	absent     map[string]bool
	hidden     map[string]bool
	assets     map[string][]byte
	apiErr     error
	releaseErr error
	dlErr      error
	// asked records the tags a release was requested for, in order.
	asked      []string
	downloaded string
	downloads  int
}

func (f *fakeGH) run(name string, args ...string) (string, error) {
	if name != "gh" || len(args) < 2 {
		return "", fmt.Errorf("unexpected command %s %v", name, args)
	}
	switch args[0] {
	case "api":
		return f.api(args[1])
	case "release":
		f.downloads++
		f.downloaded = args[2]
		if f.dlErr != nil {
			return "", f.dlErr
		}
		return "", f.download(args)
	default:
		return "", fmt.Errorf("unexpected gh %v", args)
	}
}

func (f *fakeGH) api(endpoint string) (string, error) {
	const listing, byTag = "repos/o/r/git/matching-refs/tags/" + tagPrefix, "repos/o/r/releases/tags/"
	if endpoint == listing {
		refs := make([]string, 0, len(f.tags))
		for _, tag := range f.tags {
			refs = append(refs, refPrefix+tag)
		}
		return strings.Join(refs, "\n"), f.apiErr
	}
	escaped, ok := strings.CutPrefix(endpoint, byTag)
	if !ok || strings.Contains(escaped, "/") {
		return "", fmt.Errorf("unexpected endpoint %q", endpoint)
	}
	tag, err := url.PathUnescape(escaped)
	if err != nil {
		return "", err
	}
	f.asked = append(f.asked, tag)
	switch {
	case f.releaseErr != nil:
		return "", f.releaseErr
	case f.absent[tag]:
		return "", errors.New("gh: Not Found (HTTP 404)")
	case f.hidden[tag]:
		return "true", nil
	default:
		return "false", nil
	}
}

func (f *fakeGH) download(args []string) error {
	var dir string
	var patterns []string
	for i := 0; i+1 < len(args); i++ {
		switch args[i] {
		case "--dir":
			dir = args[i+1]
		case "--pattern":
			patterns = append(patterns, args[i+1])
		}
	}
	for _, p := range patterns {
		body, ok := f.assets[p]
		if !ok {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, p), body, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func newTestUpdater(t *testing.T, goos string, gh *fakeGH) *Updater {
	t.Helper()
	return &Updater{
		Repo: "o/r", Binary: "golem-semver", GOOS: goos, GOARCH: "amd64",
		Run:      gh.run,
		LookPath: func(string) (string, error) { return "/usr/bin/gh", nil },
		TempDir:  t.TempDir(),
	}
}

// release builds the asset set for a release whose binary prints body.
func release(t *testing.T, goos, version, body string) map[string][]byte {
	t.Helper()
	asset := AssetName("golem-semver", version, goos, "amd64")
	bin := BinaryName("golem-semver", goos)
	entries := []archiveEntry{{name: "README.md", body: "readme"}, {name: bin, body: body}}
	archive := tarGz(t, entries)
	if goos == "windows" {
		archive = zipBytes(t, entries)
	}
	return map[string][]byte{
		asset:         archive,
		checksumsName: []byte(sum(archive) + "  " + asset + "\n"),
	}
}

func writeExe(t *testing.T, body string) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "golem-semver")
	if err := os.WriteFile(exe, []byte(body), 0o750); err != nil {
		t.Fatal(err)
	}
	return exe
}

func TestUpdateInstallsNewerRelease(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			gh := &fakeGH{tags: []string{releaseTag("1.3.0")}, assets: release(t, goos, "1.3.0", "new binary")}
			exe := writeExe(t, "old binary")

			res, err := newTestUpdater(t, goos, gh).Update("1.2.0", exe)
			if err != nil {
				t.Fatalf("Update: %v", err)
			}
			want := Result{From: "1.2.0", To: "1.3.0", Tag: releaseTag("1.3.0"), Updated: true}
			if res != want {
				t.Errorf("result = %+v, want %+v", res, want)
			}
			if gh.downloaded != releaseTag("1.3.0") {
				t.Errorf("downloaded from %q, want the listed tag", gh.downloaded)
			}
			got, err := os.ReadFile(exe)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != "new binary" {
				t.Errorf("exe = %q, want the new binary", got)
			}
			info, err := os.Stat(exe)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o750 {
				t.Errorf("mode = %v, want the original 0750", info.Mode().Perm())
			}
		})
	}
}

func TestUpdateUpToDate(t *testing.T) {
	tests := []struct{ name, current string }{
		{name: "same version", current: "1.3.0"},
		{name: "newer local", current: "1.4.0"},
		{name: "v-prefixed local", current: "v1.3.0"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gh := &fakeGH{tags: []string{releaseTag("1.3.0")}}
			exe := writeExe(t, "old")
			res, err := newTestUpdater(t, "linux", gh).Update(tc.current, exe)
			if err != nil {
				t.Fatalf("Update: %v", err)
			}
			if res.Updated || gh.downloads != 0 || len(gh.asked) != 0 {
				t.Errorf("must ask for no release when up to date: %+v, downloads=%d, asked %v", res, gh.downloads, gh.asked)
			}
		})
	}
}

// Which release an update takes from the tags a shared repository lists.
func TestUpdateChoosesTheNewestPublishedRelease(t *testing.T) {
	tags := func(versions ...string) []string {
		out := make([]string, 0, len(versions))
		for _, v := range versions {
			out = append(out, releaseTag(v))
		}
		return out
	}
	set := func(versions ...string) map[string]bool {
		out := map[string]bool{}
		for _, tag := range tags(versions...) {
			out[tag] = true
		}
		return out
	}
	tests := []struct {
		name      string
		gh        fakeGH
		wantTo    string
		wantAsked []string
		wantErr   string
	}{
		{
			name:      "by version, not by listing order",
			gh:        fakeGH{tags: tags("1.9.0", "1.10.0", "1.3.0")},
			wantTo:    "1.10.0",
			wantAsked: tags("1.10.0"),
		},
		{
			name:      "prerelease and unparseable tags are not candidates",
			gh:        fakeGH{tags: append(tags("2.0.0-rc.1", "next", "1.3.0"), "projects/golem-other/v9.0.0")},
			wantTo:    "1.3.0",
			wantAsked: tags("1.3.0"),
		},
		{
			name:      "a tag without a release and a draft are passed over",
			gh:        fakeGH{tags: tags("1.3.0", "1.4.0", "1.5.0"), absent: set("1.5.0"), hidden: set("1.4.0")},
			wantTo:    "1.3.0",
			wantAsked: tags("1.5.0", "1.4.0", "1.3.0"),
		},
		{
			name:      "nothing newer is published",
			gh:        fakeGH{tags: tags("1.2.0", "1.3.0"), absent: set("1.3.0")},
			wantTo:    "1.2.0",
			wantAsked: tags("1.3.0"),
		},
		{
			name: "only the newest five are asked for",
			gh: fakeGH{
				tags:   tags("1.3.0", "1.4.0", "1.5.0", "1.6.0", "1.7.0", "1.8.0"),
				absent: set("1.4.0", "1.5.0", "1.6.0", "1.7.0", "1.8.0"),
			},
			wantAsked: tags("1.8.0", "1.7.0", "1.6.0", "1.5.0", "1.4.0"),
			wantErr:   "up to " + releaseTag("1.8.0"),
		},
		{
			name:    "no tag at all",
			gh:      fakeGH{},
			wantErr: "o/r has no " + tagPrefix + "X.Y.Z tag",
		},
		{
			name:      "a release query that fails is not an absent release",
			gh:        fakeGH{tags: tags("1.3.0"), releaseErr: errors.New("gh: rate limited (HTTP 403)")},
			wantAsked: tags("1.3.0"),
			wantErr:   "querying release " + releaseTag("1.3.0"),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gh := tc.gh
			if tc.wantTo != "" {
				gh.assets = release(t, "linux", tc.wantTo, "new")
			}
			res, err := newTestUpdater(t, "linux", &gh).Update("1.2.0", writeExe(t, "old"))
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("err = %v, want it to contain %q", err, tc.wantErr)
				}
			} else if err != nil || res.To != tc.wantTo {
				t.Errorf("Update() = %+v, %v; want %s", res, err, tc.wantTo)
			}
			if !slices.Equal(gh.asked, tc.wantAsked) {
				t.Errorf("releases asked for = %v, want %v", gh.asked, tc.wantAsked)
			}
		})
	}
}

func TestInstallTempDirFailure(t *testing.T) {
	gh := &fakeGH{tags: []string{releaseTag("1.3.0")}}
	u := newTestUpdater(t, "linux", gh)
	u.TempDir = filepath.Join(t.TempDir(), "missing")
	exe := writeExe(t, "old")
	if _, err := u.Update("1.2.0", exe); err == nil || !strings.Contains(err.Error(), "creating a download directory") {
		t.Fatalf("err = %v", err)
	}
	if gh.downloads != 0 {
		t.Error("must not download without a directory")
	}
}

func TestUpdateErrors(t *testing.T) {
	good := release(t, "linux", "1.3.0", "new")
	asset := AssetName("golem-semver", "1.3.0", "linux", "amd64")
	withChecksums := func(content string) map[string][]byte {
		return map[string][]byte{asset: good[asset], checksumsName: []byte(content)}
	}
	published := func(assets map[string][]byte) *fakeGH {
		return &fakeGH{tags: []string{releaseTag("1.3.0")}, assets: assets}
	}
	failingDownload := published(nil)
	failingDownload.dlErr = errors.New("404")
	tests := []struct {
		name    string
		current string
		gh      *fakeGH
		noGH    bool
		wantErr string
	}{
		{name: "dev build", current: "dev", gh: &fakeGH{}, wantErr: "development build"},
		{name: "gh missing", current: "1.2.0", gh: &fakeGH{}, noGH: true, wantErr: "gh) is required"},
		{name: "listing failure", current: "1.2.0", gh: &fakeGH{apiErr: errors.New("boom")}, wantErr: "listing release tags"},
		{name: "no release tag", current: "1.2.0", gh: &fakeGH{tags: []string{releaseTag("next")}}, wantErr: "has no " + tagPrefix},
		{name: "download failure", current: "1.2.0", gh: failingDownload, wantErr: "downloading " + asset},
		{name: "asset missing", current: "1.2.0", gh: published(map[string][]byte{checksumsName: good[checksumsName]}), wantErr: "reading " + asset},
		{name: "checksums missing", current: "1.2.0", gh: published(map[string][]byte{asset: good[asset]}), wantErr: "reading checksums.txt"},
		{name: "no checksum entry", current: "1.2.0", gh: published(withChecksums(sum(nil) + "  other.tar.gz\n")), wantErr: "has no entry for " + asset},
		{name: "checksum mismatch", current: "1.2.0", gh: published(withChecksums(sum(nil) + "  " + asset + "\n")), wantErr: "checksum mismatch"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := newTestUpdater(t, "linux", tc.gh)
			if tc.noGH {
				u.LookPath = func(string) (string, error) { return "", errors.New("not found") }
			}
			exe := writeExe(t, "old")
			_, err := u.Update(tc.current, exe)
			if err == nil {
				t.Fatalf("expected error containing %q", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %q, want it to contain %q", err, tc.wantErr)
			}
			if got, _ := os.ReadFile(exe); string(got) != "old" {
				t.Errorf("a failed update must leave the binary untouched, got %q", got)
			}
		})
	}
}

func TestExpectedChecksumFormats(t *testing.T) {
	tests := []struct{ name, line, want string }{
		{name: "text mode", line: "ABCDEF  a.tar.gz", want: "abcdef"},
		{name: "binary mode", line: "abcdef *a.tar.gz", want: "abcdef"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), checksumsName)
			if err := os.WriteFile(p, []byte("junk line here\n"+tc.line+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := expectedChecksum(p, "a.tar.gz")
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestExtractBinary(t *testing.T) {
	tests := []struct {
		name    string
		zip     bool
		entries []archiveEntry
		want    string
		wantErr error
	}{
		{name: "tar nested path", entries: []archiveEntry{{name: "dist/golem-semver", body: "bin"}}, want: "bin"},
		{name: "zip", zip: true, entries: []archiveEntry{{name: "golem-semver", body: "bin"}}, want: "bin"},
		{name: "tar missing", entries: []archiveEntry{{name: "README.md", body: "x"}}, wantErr: errNotFound},
		{name: "zip missing", zip: true, entries: []archiveEntry{{name: "README.md", body: "x"}}, wantErr: errNotFound},
		{name: "tar directory is not a binary", entries: []archiveEntry{{name: "golem-semver", dir: true}}, wantErr: errNotFound},
		{name: "zip directory is not a binary", zip: true, entries: []archiveEntry{{name: "golem-semver", dir: true}}, wantErr: errNotFound},
		{name: "tar duplicate", entries: []archiveEntry{{name: "a/golem-semver", body: "1"}, {name: "b/golem-semver", body: "2"}}, wantErr: errDuplicate},
		{name: "zip duplicate", zip: true, entries: []archiveEntry{{name: "a/golem-semver", body: "1"}, {name: "b/golem-semver", body: "2"}}, wantErr: errDuplicate},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			archive, body := filepath.Join(dir, "a.tar.gz"), tarGz(t, tc.entries)
			if tc.zip {
				archive, body = filepath.Join(dir, "a.zip"), zipBytes(t, tc.entries)
			}
			if err := os.WriteFile(archive, body, 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := extractBinary(archive, dir, "golem-semver")
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if b, _ := os.ReadFile(got); string(b) != tc.want {
				t.Errorf("extracted %q, want %q", b, tc.want)
			}
		})
	}
}

func TestExtractBinaryCorruptArchive(t *testing.T) {
	for _, name := range []string{"a.tar.gz", "a.zip"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			archive := filepath.Join(dir, name)
			if err := os.WriteFile(archive, []byte("not an archive"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := extractBinary(archive, dir, "golem-semver"); err == nil {
				t.Fatal("expected an error for a corrupt archive")
			}
		})
	}
}

func TestWriteLimitedRejectsOversize(t *testing.T) {
	out := filepath.Join(t.TempDir(), "bin")
	err := writeLimited(out, bytes.NewReader(make([]byte, 0)))
	if err != nil {
		t.Fatalf("empty input: %v", err)
	}
	big := filepath.Join(t.TempDir(), "big")
	r := &repeatReader{n: maxBinarySize + 1}
	if err := writeLimited(big, r); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("err = %v, want size limit error", err)
	}
}

// repeatReader yields n zero bytes without allocating them up front.
type repeatReader struct{ n int64 }

func (r *repeatReader) Read(p []byte) (int, error) {
	if r.n <= 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > r.n {
		p = p[:r.n]
	}
	clear(p)
	r.n -= int64(len(p))
	return len(p), nil
}

func TestReplaceExecutable(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		t.Run(goos, func(t *testing.T) {
			exe := writeExe(t, "old")
			newBin := filepath.Join(t.TempDir(), "new")
			if err := os.WriteFile(newBin, []byte("new"), 0o600); err != nil {
				t.Fatal(err)
			}
			// A stale .old from a previous Windows update must not block this one.
			if err := os.WriteFile(exe+oldSuffix, []byte("stale"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := replaceExecutable(exe, newBin, goos); err != nil {
				t.Fatal(err)
			}
			if b, _ := os.ReadFile(exe); string(b) != "new" {
				t.Errorf("exe = %q", b)
			}
			entries, err := os.ReadDir(filepath.Dir(exe))
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), ".golem-semver-update-") {
					t.Errorf("staged file %s left behind", e.Name())
				}
			}
		})
	}
}

func TestReplaceExecutableErrors(t *testing.T) {
	dir := t.TempDir()
	newBin := filepath.Join(dir, "new")
	if err := os.WriteFile(newBin, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := replaceExecutable(filepath.Join(dir, "missing"), newBin, "linux"); err == nil ||
		!strings.Contains(err.Error(), "inspecting") {
		t.Errorf("missing exe: err = %v", err)
	}
	exe := writeExe(t, "old")
	if err := replaceExecutable(exe, filepath.Join(dir, "absent"), "linux"); err == nil ||
		!strings.Contains(err.Error(), "opening the downloaded binary") {
		t.Errorf("missing new binary: err = %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Errorf("exe must be untouched, got %q", b)
	}
}

func TestSwapWindowsRestoresOnFailure(t *testing.T) {
	exe := writeExe(t, "old")
	err := swapWindows(exe, filepath.Join(t.TempDir(), "missing-staged"))
	if err == nil {
		t.Fatal("expected an error when the staged binary is missing")
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Errorf("the original binary must be restored, got %q", b)
	}
}

func TestNamesAndNew(t *testing.T) {
	tests := []struct{ goos, wantAsset, wantBin string }{
		{goos: "linux", wantAsset: "golem-semver_1.2.0_linux_amd64.tar.gz", wantBin: "golem-semver"},
		{goos: "darwin", wantAsset: "golem-semver_1.2.0_darwin_amd64.tar.gz", wantBin: "golem-semver"},
		{goos: "windows", wantAsset: "golem-semver_1.2.0_windows_amd64.zip", wantBin: "golem-semver.exe"},
	}
	for _, tc := range tests {
		if got := AssetName("golem-semver", "1.2.0", tc.goos, "amd64"); got != tc.wantAsset {
			t.Errorf("AssetName(%s) = %q, want %q", tc.goos, got, tc.wantAsset)
		}
		if got := BinaryName("golem-semver", tc.goos); got != tc.wantBin {
			t.Errorf("BinaryName(%s) = %q, want %q", tc.goos, got, tc.wantBin)
		}
	}
	u := New("o/r", "golem-semver", "linux", "arm64")
	if u.Run == nil || u.LookPath == nil || u.GOARCH != "arm64" {
		t.Errorf("New did not wire defaults: %+v", u)
	}
}

func TestRunCommand(t *testing.T) {
	out, err := runCommand("go", "env", "GOOS")
	if err != nil {
		t.Fatalf("runCommand: %v", err)
	}
	if out == "" {
		t.Error("expected trimmed output")
	}
	if _, err := runCommand("go", "definitely-not-a-subcommand"); err == nil {
		t.Error("expected an error from a failing command")
	}
	if _, err := runCommand(filepath.Join(t.TempDir(), "missing-binary")); err == nil {
		t.Error("expected an error for a missing binary")
	}
}

func TestSwapWindowsStaleOldCannotBeRemoved(t *testing.T) {
	exe := writeExe(t, "old")
	// A non-empty directory where the .old file goes cannot be removed.
	if err := os.MkdirAll(filepath.Join(exe+oldSuffix, "child"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := swapWindows(exe, exe); err == nil || !strings.Contains(err.Error(), "removing the previous") {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Errorf("exe must be untouched, got %q", b)
	}
}

func TestReplaceExecutableReportsSwapFailure(t *testing.T) {
	exe := writeExe(t, "old")
	newBin := filepath.Join(t.TempDir(), "new")
	if err := os.WriteFile(newBin, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(exe+oldSuffix, "child"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := replaceExecutable(exe, newBin, "windows"); err == nil || !strings.Contains(err.Error(), "replacing") {
		t.Fatalf("err = %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(exe))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".golem-semver-update-") {
			t.Errorf("staged file %s left behind after a failed swap", e.Name())
		}
	}
}

func TestWriteLimitedRefusesExistingFile(t *testing.T) {
	out := filepath.Join(t.TempDir(), "bin")
	if err := os.WriteFile(out, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if writeLimited(out, strings.NewReader("y")) == nil {
		t.Fatal("writeLimited must not overwrite an existing file")
	}
}
