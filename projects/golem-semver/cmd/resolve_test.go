package cmd

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"udit.ca/golem-semver/internal/contract"
)

const resolveTestManifest = `
schemaVersion: 1
docsPaths: ["**.md"]
components:
  - id: app
    kind: component
    paths: ["app/**"]
    versionSource: "app/version.yaml"
    publishable: true
  - id: lib
    kind: component
    paths: ["lib/**"]
edges: []
`

func writeResolveManifest(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "components.yaml")
	if err := os.WriteFile(path, []byte(resolveTestManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// resolveRun executes `golem-semver resolve <args...>` through the root command with
// the given stdin, returning stdout and the error.
func resolveRun(t *testing.T, in string, args ...string) (string, error) {
	t.Helper()
	root := NewRootCmd()
	root.PersistentPreRunE = nil // skip config side effects
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetIn(strings.NewReader(in))
	root.SetArgs(append([]string{"resolve", "release"}, args...))
	err := root.Execute()
	return out.String(), err
}

func TestResolveSuccessFileMode(t *testing.T) {
	m := writeResolveManifest(t)
	out, err := resolveRun(t, "app/main.go\n", "--manifest", m, "--changed-paths-file", "-")
	if err != nil {
		t.Fatalf("resolve: %v\n%s", err, out)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if _, ok := doc["build"]; !ok {
		t.Errorf("contract missing build key: %s", out)
	}
}

func TestResolveManifestError(t *testing.T) {
	out, err := resolveRun(t, "", "--manifest", filepath.Join(t.TempDir(), "missing.yaml"), "--changed-paths-file", "-")
	if code := exitCode(t, err); code != ExitManifest {
		t.Errorf("code = %d, want %d\n%s", code, ExitManifest, out)
	}
}

func TestResolveEvidenceParseError(t *testing.T) {
	m := writeResolveManifest(t)
	_, err := resolveRun(t, "", "--manifest", m, "--changed-paths-file", "-", "--evidence", "not-a-pair")
	if code := exitCode(t, err); code != ExitUsage {
		t.Errorf("code = %d, want %d", code, ExitUsage)
	}
}

func TestResolveVersionEvidenceWithoutFile(t *testing.T) {
	m := writeResolveManifest(t)
	_, err := resolveRun(t, "", "--manifest", m, "--base", "a", "--head", "b", "--version-evidence", "app=1.0.0,1.1.0")
	if code := exitCode(t, err); code != ExitUsage {
		t.Errorf("code = %d, want %d", code, ExitUsage)
	}
}

func TestResolveMissingRange(t *testing.T) {
	m := writeResolveManifest(t)
	_, err := resolveRun(t, "", "--manifest", m)
	if code := exitCode(t, err); code != ExitUsage {
		t.Errorf("code = %d, want %d", code, ExitUsage)
	}
}

func TestResolveChangedPathsReadError(t *testing.T) {
	m := writeResolveManifest(t)
	_, err := resolveRun(t, "", "--manifest", m, "--changed-paths-file", filepath.Join(t.TempDir(), "nope"))
	if code := exitCode(t, err); code != ExitRuntime {
		t.Errorf("code = %d, want %d", code, ExitRuntime)
	}
}

func TestResolveVersionEvidenceUsageError(t *testing.T) {
	m := writeResolveManifest(t)
	// Malformed shape (no comma-separated old,new) is a usage error.
	_, err := resolveRun(t, "app/version.yaml\n", "--manifest", m, "--changed-paths-file", "-", "--version-evidence", "app")
	if code := exitCode(t, err); code != ExitUsage {
		t.Errorf("code = %d, want %d", code, ExitUsage)
	}
}

func TestResolveVersionEvidenceRuntimeError(t *testing.T) {
	m := writeResolveManifest(t)
	// A version decrease is a runtime validation failure that blocks release.
	_, err := resolveRun(t, "app/version.yaml\n", "--manifest", m, "--changed-paths-file", "-", "--version-evidence", "app=1.1.0,1.0.0")
	if code := exitCode(t, err); code != ExitRuntime {
		t.Errorf("code = %d, want %d", code, ExitRuntime)
	}
}

func TestResolveVersionEvidenceRelease(t *testing.T) {
	m := writeResolveManifest(t)
	out, err := resolveRun(t, "app/version.yaml\n", "--manifest", m, "--changed-paths-file", "-", "--version-evidence", "app=1.0.0,1.1.0")
	if err != nil {
		t.Fatalf("resolve: %v\n%s", err, out)
	}
	if !strings.Contains(out, "\"release\"") {
		t.Errorf("expected release key in contract: %s", out)
	}
}

// versionsManifest declares a publishable component with a tagPrefix and a
// non-publishable versionable component, to exercise the emitted versions map.
const versionsManifest = `
schemaVersion: 1
components:
  - id: mytool
    kind: component
    paths: ["mytool/**"]
    versionSource: "mytool/version.yaml"
    tagPrefix: "mytool/v"
    publishable: true
  - id: lib
    kind: component
    paths: ["lib/**"]
    versionSource: "lib/version.yaml"
    publishable: false
edges: []
`

// TestResolveVersionsInjectedMode asserts the versions map end-to-end in
// injected changed-path mode: previous/current come from --version-evidence, the
// tag honours the manifest tagPrefix, and isRelease is true only for the
// publishable component.
func TestResolveVersionsInjectedMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "components.yaml")
	if err := os.WriteFile(path, []byte(versionsManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := resolveRun(t, "mytool/version.yaml\nlib/version.yaml\n",
		"--manifest", path, "--changed-paths-file", "-",
		"--version-evidence", "mytool=0.3.1,0.3.2",
		"--version-evidence", "lib=1.0.0,1.1.0")
	if err != nil {
		t.Fatalf("resolve: %v\n%s", err, out)
	}
	var res contract.Result
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	wantMytool := contract.ComponentVersion{Version: "0.3.2", PreviousVersion: "0.3.1", Tag: "mytool/v0.3.2", IsRelease: true}
	if res.Versions["mytool"] != wantMytool {
		t.Errorf("versions[mytool] = %#v, want %#v", res.Versions["mytool"], wantMytool)
	}
	wantLib := contract.ComponentVersion{Version: "1.1.0", PreviousVersion: "1.0.0", Tag: "1.1.0", IsRelease: false}
	if res.Versions["lib"] != wantLib {
		t.Errorf("versions[lib] = %#v, want %#v", res.Versions["lib"], wantLib)
	}
}

// TestResolveVersionsGitMode asserts the versions map end-to-end in git mode and
// confirms the scope decision: only components whose version advanced appear
// (the unchanged lib is absent), and the tag is byte-identical to what
// repo-version would emit for the same clean release.
func TestResolveVersionsGitMode(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	writeInto(t, dir, "components.yaml", versionsManifest)
	writeInto(t, dir, "mytool/version.yaml", "version: 0.3.1\n")
	writeInto(t, dir, "lib/version.yaml", "version: 1.0.0\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "base")
	base := runGit(t, dir, "rev-parse", "HEAD")
	writeInto(t, dir, "mytool/version.yaml", "version: 0.3.2\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "bump mytool")
	head := runGit(t, dir, "rev-parse", "HEAD")

	chdir(t, dir)
	out, err := resolveRun(t, "", "--manifest", "components.yaml", "--base", base, "--head", head)
	if err != nil {
		t.Fatalf("resolve: %v\n%s", err, out)
	}
	var res contract.Result
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	want := contract.ComponentVersion{Version: "0.3.2", PreviousVersion: "0.3.1", Tag: "mytool/v0.3.2", IsRelease: true}
	if res.Versions["mytool"] != want {
		t.Errorf("versions[mytool] = %#v, want %#v", res.Versions["mytool"], want)
	}
	if _, ok := res.Versions["lib"]; ok {
		t.Errorf("unchanged lib must not appear in versions: %#v", res.Versions)
	}
}

// invalidTagPrefixManifest declares a publishable, versionable component whose
// tag prefix composes an illegal git ref (a space is forbidden in a tag name).
const invalidTagPrefixManifest = `
schemaVersion: 1
components:
  - id: mytool
    kind: component
    paths: ["mytool/**"]
    versionSource: "mytool/version.yaml"
    tagPrefix: "bad prefix/"
    publishable: true
edges: []
`

// TestResolveVersionsInvalidTagFailsClosed asserts the command-level contract of
// the shared compose+validate seam: an invalid tag prefix (a components.yaml
// content defect) makes resolve release exit non-zero (ExitManifest) and emit
// no JSON, rather than printing a half-valid contract with an unusable tag.
func TestResolveVersionsInvalidTagFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "components.yaml")
	if err := os.WriteFile(path, []byte(invalidTagPrefixManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := resolveRun(t, "mytool/version.yaml\n",
		"--manifest", path, "--changed-paths-file", "-",
		"--version-evidence", "mytool=0.3.1,0.3.2")
	if err == nil {
		t.Fatalf("resolve release accepted an invalid tag prefix; want fail closed. stdout:\n%s", out)
	}
	if code := exitCode(t, err); code != ExitManifest {
		t.Errorf("exit code = %d, want %d (ExitManifest)", code, ExitManifest)
	}
	if strings.TrimSpace(out) != "" {
		t.Errorf("fail-closed path emitted output; want none:\n%s", out)
	}
}

func TestResolveWriteError(t *testing.T) {
	m := writeResolveManifest(t)
	c, _, _ := newTestCmd()
	c.SetOut(failWriter{})
	c.SetIn(strings.NewReader("app/main.go\n"))
	opts := &releaseOptions{manifestPath: m, changedPathsFile: "-"}
	if code := exitCode(t, runResolveRelease(c, opts)); code != ExitRuntime {
		t.Errorf("code = %d, want %d", code, ExitRuntime)
	}
}

// --- git mode ---

const gitModeManifest = `
schemaVersion: 1
components:
  - id: app
    kind: component
    paths: ["app/**"]
    versionSource: "app/version.yaml"
    publishable: true
  - id: lib
    kind: component
    paths: ["lib/**"]
edges: []
`

func writeInto(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, full, content)
}

func TestResolveGitModeVersionAdvance(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	writeInto(t, dir, "components.yaml", gitModeManifest)
	writeInto(t, dir, "app/version.yaml", "version: 1.0.0\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "base")
	base := runGit(t, dir, "rev-parse", "HEAD")
	writeInto(t, dir, "app/version.yaml", "version: 1.1.0\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "bump")
	head := runGit(t, dir, "rev-parse", "HEAD")

	chdir(t, dir)
	out, err := resolveRun(t, "", "--manifest", "components.yaml", "--base", base, "--head", head)
	if err != nil {
		t.Fatalf("resolve: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"app"`) {
		t.Errorf("expected app in contract: %s", out)
	}
}

func TestResolveGitModeError(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	writeInto(t, dir, "components.yaml", gitModeManifest)
	writeInto(t, dir, "app/version.yaml", "version: 1.0.0\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "base")
	chdir(t, dir)
	// Non-existent revisions -> git diff failure -> runtime.
	_, err := resolveRun(t, "", "--manifest", "components.yaml", "--base", "0000000", "--head", "1111111")
	if code := exitCode(t, err); code != ExitRuntime {
		t.Errorf("code = %d, want %d", code, ExitRuntime)
	}
}

// --- resolve validate ---

func TestResolveValidateSuccess(t *testing.T) {
	m := writeResolveManifest(t)
	out, err := resolveRun(t, "", "validate", "--manifest", m)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if !strings.Contains(out, "is valid") {
		t.Errorf("unexpected validate output: %s", out)
	}
}

func TestResolveValidateManifestError(t *testing.T) {
	_, err := resolveRun(t, "", "validate", "--manifest", filepath.Join(t.TempDir(), "nope.yaml"))
	if code := exitCode(t, err); code != ExitManifest {
		t.Errorf("code = %d, want %d", code, ExitManifest)
	}
}

func TestResolveValidateWriteError(t *testing.T) {
	m := writeResolveManifest(t)
	c, _, _ := newTestCmd()
	c.SetOut(failWriter{})
	validate := newResolveReleaseValidateCmd()
	if err := validate.Flags().Set("manifest", m); err != nil {
		t.Fatal(err)
	}
	validate.SetOut(failWriter{})
	validate.SetErr(&bytes.Buffer{})
	if code := exitCode(t, validate.RunE(validate, nil)); code != ExitRuntime {
		t.Errorf("code = %d, want %d", code, ExitRuntime)
	}
}

func TestResolveUnknownFlag(t *testing.T) {
	m := writeResolveManifest(t)
	_, err := resolveRun(t, "", "--manifest", m, "--bogus")
	if code := exitCode(t, err); code != ExitUsage {
		t.Errorf("unknown flag code = %d, want %d", code, ExitUsage)
	}
}

// treeSnapshot captures, for every regular file under root, its permission
// bits, size and content hash, keyed by path relative to root. Comparing two
// snapshots detects any write to the tree — including one a DAC read-only bit
// would not actually have blocked (e.g. tests running as root, where
// permission bits are not enforced) — so it proves the absence of writes
// directly from observed effects rather than from whether the OS happened to
// deny them.
func treeSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return infoErr
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		sum := sha256.Sum256(data)
		snap[rel] = fmt.Sprintf("mode=%v size=%d sha256=%x", info.Mode().Perm(), info.Size(), sum)
		return nil
	})
	if err != nil {
		t.Fatalf("snapshotting tree %s: %v", root, err)
	}
	return snap
}

// TestResolveReleaseReadOnlyRepoTree proves `resolve release` never writes into
// the manifest/component tree it inspects: a before/after content-hash
// snapshot of the whole tree must be byte-for-byte identical, and the
// changed-path set is supplied over stdin so no filesystem read outside that
// tree is required either. Snapshot-diffing (rather than relying on a DAC
// read-only permission bit, which root or a permissive CI runner would not
// actually enforce) proves the guarantee directly from observed effects: a
// regression that adds even a single write — permitted or not — fails this
// test, whereas a permission-based test only fails when the OS happens to
// deny that specific write.
func TestResolveReleaseReadOnlyRepoTree(t *testing.T) {
	dir := t.TempDir()
	writeInto(t, dir, "components.yaml", gitModeManifest)
	writeInto(t, dir, "app/version.yaml", "version: 1.0.0\n")
	before := treeSnapshot(t, dir)

	manifest := filepath.Join(dir, "components.yaml")
	out, err := resolveRun(t, "app/main.go\n", "--manifest", manifest, "--changed-paths-file", "-")
	if err != nil {
		t.Fatalf("resolve against the tree: %v\n%s", err, out)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	build, _ := doc["build"].([]any)
	if len(build) != 1 || build[0] != "app" {
		t.Errorf("build = %v, want [app]", doc["build"])
	}

	after := treeSnapshot(t, dir)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("resolve release wrote to the manifest/component tree it inspected:\nbefore=%v\nafter=%v", before, after)
	}
}

func TestResolveGitModeVersionDecrease(t *testing.T) {
	dir := t.TempDir()
	initGitRepo(t, dir)
	writeInto(t, dir, "components.yaml", gitModeManifest)
	writeInto(t, dir, "app/version.yaml", "version: 1.1.0\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "base")
	base := runGit(t, dir, "rev-parse", "HEAD")
	writeInto(t, dir, "app/version.yaml", "version: 1.0.0\n") // decrease
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "down")
	head := runGit(t, dir, "rev-parse", "HEAD")

	chdir(t, dir)
	_, err := resolveRun(t, "", "--manifest", "components.yaml", "--base", base, "--head", head)
	if code := exitCode(t, err); code != ExitRuntime {
		t.Errorf("version decrease code = %d, want %d", code, ExitRuntime)
	}
}
