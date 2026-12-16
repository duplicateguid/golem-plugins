package repoversion

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGit is a scriptable Git for exercising Calculate deterministically.
type fakeGit struct {
	height       int
	heightErr    error
	sha          string
	shaErr       error
	existing     map[string]bool
	tagExistsErr error
	createErr    error
	created      []string
}

func (f *fakeGit) Height() (int, error)      { return f.height, f.heightErr }
func (f *fakeGit) ShortSHA() (string, error) { return f.sha, f.shaErr }
func (f *fakeGit) TagExists(tag string) (bool, error) {
	return f.existing[tag], f.tagExistsErr
}
func (f *fakeGit) CreateTag(tag string) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.created = append(f.created, tag)
	return nil
}

const releaseYAML = "major: 1\nminor: 2\npatch: 3\n"
const prereleaseYAML = "major: 1\nminor: 2\npatch: 3\nname: alpha\n"
const releaseBuildYAML = "major: 1\nminor: 2\npatch: 3\nbuild: ci.42\n"
const prereleaseBuildYAML = "major: 1\nminor: 2\npatch: 3\nname: alpha\nbuild: ci.42\n"

func TestCalculateRelease(t *testing.T) {
	got, err := Calculate(releaseYAML, &fakeGit{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := Result{VersionTag: "1.2.3", BaseVersion: "1.2.3", IsRelease: true, Major: 1, Minor: 2, Patch: 3}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestCalculatePrerelease(t *testing.T) {
	git := &fakeGit{height: 5, sha: "3b51683d"}
	got, err := Calculate(prereleaseYAML, git, Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := Result{VersionTag: "1.2.3-alpha.5.h3b51683d", BaseVersion: "1.2.3", IsRelease: false, Major: 1, Minor: 2, Patch: 3, Name: "alpha"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestCalculatePrereleaseNameOverride(t *testing.T) {
	git := &fakeGit{height: 7, sha: "deadbeef"}
	// Release version.yaml, but a flag forces a prerelease.
	got, err := Calculate(releaseYAML, git, Options{PrereleaseName: "rc"})
	if err != nil {
		t.Fatal(err)
	}
	if got.VersionTag != "1.2.3-rc.7.hdeadbeef" || got.IsRelease {
		t.Errorf("override result = %+v", got)
	}

	// Override also wins over an existing name in version.yaml.
	got, err = Calculate(prereleaseYAML, git, Options{PrereleaseName: "rc"})
	if err != nil {
		t.Fatal(err)
	}
	if got.VersionTag != "1.2.3-rc.7.hdeadbeef" {
		t.Errorf("override over name result = %+v", got)
	}
}

func TestCalculateGitFailuresDefault(t *testing.T) {
	git := &fakeGit{heightErr: errors.New("no head"), shaErr: errors.New("no head")}
	got, err := Calculate(prereleaseYAML, git, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got.VersionTag != "1.2.3-alpha.0.hunknown" {
		t.Errorf("degraded result = %+v", got)
	}
}

func TestCalculateParseError(t *testing.T) {
	if _, err := Calculate("not-a-version\n", &fakeGit{}, Options{}); err == nil {
		t.Error("expected parse error")
	}
}

func TestCalculateCreateTag(t *testing.T) {
	git := &fakeGit{existing: map[string]bool{}}
	if _, err := Calculate(releaseYAML, git, Options{CreateTag: true}); err != nil {
		t.Fatal(err)
	}
	if len(git.created) != 1 || git.created[0] != "1.2.3" {
		t.Errorf("created tags = %v, want [1.2.3]", git.created)
	}

	// Already exists -> no creation.
	git = &fakeGit{existing: map[string]bool{"1.2.3": true}}
	if _, err := Calculate(releaseYAML, git, Options{CreateTag: true}); err != nil {
		t.Fatal(err)
	}
	if len(git.created) != 0 {
		t.Errorf("expected no creation, got %v", git.created)
	}
}

func TestCalculateCreateTagErrors(t *testing.T) {
	// TagExists error.
	git := &fakeGit{tagExistsErr: errors.New("git down")}
	if _, err := Calculate(releaseYAML, git, Options{CreateTag: true}); err == nil {
		t.Error("expected TagExists error")
	}
	// CreateTag error.
	git = &fakeGit{existing: map[string]bool{}, createErr: errors.New("cannot tag")}
	if _, err := Calculate(releaseYAML, git, Options{CreateTag: true}); err == nil {
		t.Error("expected CreateTag error")
	}
}

func TestCalculateBuildRelease(t *testing.T) {
	got, err := Calculate(releaseBuildYAML, &fakeGit{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := Result{VersionTag: "1.2.3+ci.42", BaseVersion: "1.2.3", IsRelease: true, Major: 1, Minor: 2, Patch: 3, Build: "ci.42"}
	if got != want {
		t.Errorf("release+build: got %+v, want %+v", got, want)
	}
}

func TestCalculateBuildPrerelease(t *testing.T) {
	git := &fakeGit{height: 5, sha: "3b51683d"}
	got, err := Calculate(prereleaseBuildYAML, git, Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := Result{VersionTag: "1.2.3-alpha.5.h3b51683d+ci.42", BaseVersion: "1.2.3", IsRelease: false, Major: 1, Minor: 2, Patch: 3, Name: "alpha", Build: "ci.42"}
	if got != want {
		t.Errorf("prerelease+build: got %+v, want %+v", got, want)
	}
}

func TestCalculateBuildOnlyIsRelease(t *testing.T) {
	// A version with only build set (no name) must still be IsRelease = true.
	got, err := Calculate(releaseBuildYAML, &fakeGit{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !got.IsRelease {
		t.Errorf("build-only version IsRelease = false, want true; got %+v", got)
	}
	if got.BaseVersion != "1.2.3" {
		t.Errorf("BaseVersion = %q, want 1.2.3", got.BaseVersion)
	}
}

func TestComposeTag(t *testing.T) {
	cases := []struct {
		name       string
		tagPrefix  string
		versionTag string
		want       string
		wantErr    bool
	}{
		// Valid compositions return the concatenated, validated tag.
		{"empty prefix is bare", "", "0.3.1", "0.3.1", false},
		{"release prefix", "mytool/v", "0.3.1", "mytool/v0.3.1", false},
		{"prerelease composes", "mytool/v", "0.3.1-alpha.2.h58992ac", "mytool/v0.3.1-alpha.2.h58992ac", false},
		{"prerelease and build compose", "mytool/v", "0.3.1-alpha.2.h58992ac+ci.1", "mytool/v0.3.1-alpha.2.h58992ac+ci.1", false},
		// Invalid composed tags fail closed rather than returning a tag.
		{"invalid prefix names prefix", "mytool v/", "0.3.1", "", true},
		{"invalid without prefix", "", "0.3.1 bad", "", true},
	}
	for _, c := range cases {
		got, err := ComposeTag(c.tagPrefix, c.versionTag)
		if c.wantErr {
			if err == nil {
				t.Errorf("%s: ComposeTag(%q, %q) = %q, want error", c.name, c.tagPrefix, c.versionTag, got)
				continue
			}
			if got != "" {
				t.Errorf("%s: ComposeTag returned %q on error, want empty", c.name, got)
			}
			if c.tagPrefix != "" && !strings.Contains(err.Error(), c.tagPrefix) {
				t.Errorf("%s: error %q does not name the offending prefix", c.name, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: unexpected error: %v", c.name, err)
		}
		if got != c.want {
			t.Errorf("%s: ComposeTag(%q, %q) = %q, want %q", c.name, c.tagPrefix, c.versionTag, got, c.want)
		}
	}
}

func TestCalculateTagPrefix(t *testing.T) {
	const releasePrefixYAML = "major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\n"
	const prereleasePrefixBuildYAML = "major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\nname: alpha\nbuild: ci.1\n"
	cases := []struct {
		name          string
		yaml          string
		opts          Options
		wantTag       string
		wantPrefix    string
		wantIsRelease bool
	}{
		{"version.yaml prefix on release", releasePrefixYAML, Options{}, "mytool/v0.3.1", "mytool/v", true},
		{"flag overrides version.yaml prefix", releasePrefixYAML, Options{TagPrefix: "cli/v", TagPrefixSet: true}, "cli/v0.3.1", "cli/v", true},
		{"explicit empty flag forces bare", releasePrefixYAML, Options{TagPrefix: "", TagPrefixSet: true}, "0.3.1", "", true},
		{"flag prefix with no version.yaml prefix", releaseYAML, Options{TagPrefix: "mytool/v", TagPrefixSet: true}, "mytool/v1.2.3", "mytool/v", true},
		{"unset flag falls back to version.yaml prefix", releasePrefixYAML, Options{TagPrefix: "ignored", TagPrefixSet: false}, "mytool/v0.3.1", "mytool/v", true},
		{"prefix composes with prerelease and build", prereleasePrefixBuildYAML, Options{}, "mytool/v0.3.1-alpha.2.h58992ac+ci.1", "mytool/v", false},
	}
	for _, c := range cases {
		git := &fakeGit{height: 2, sha: "58992ac"}
		got, err := Calculate(c.yaml, git, c.opts)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", c.name, err)
		}
		if got.VersionTag != c.wantTag {
			t.Errorf("%s: VersionTag = %q, want %q", c.name, got.VersionTag, c.wantTag)
		}
		if got.TagPrefix != c.wantPrefix {
			t.Errorf("%s: TagPrefix = %q, want %q", c.name, got.TagPrefix, c.wantPrefix)
		}
		if got.IsRelease != c.wantIsRelease {
			t.Errorf("%s: IsRelease = %v, want %v", c.name, got.IsRelease, c.wantIsRelease)
		}
	}
}

func TestCalculateCreateTagPrefixed(t *testing.T) {
	// --tag must create the prefixed tag, not the bare one.
	git := &fakeGit{existing: map[string]bool{}}
	if _, err := Calculate("major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\n", git, Options{CreateTag: true}); err != nil {
		t.Fatal(err)
	}
	if len(git.created) != 1 || git.created[0] != "mytool/v0.3.1" {
		t.Errorf("created tags = %v, want [mytool/v0.3.1]", git.created)
	}
}

func TestCalculateCreateTagPrefixedIdempotent(t *testing.T) {
	// --tag on a prefixed component must be idempotent: create the prefixed tag
	// when absent, and never recreate it when the component is already released
	// at that prefixed tag.
	cases := []struct {
		name     string
		existing map[string]bool
		wantNew  bool
	}{
		{"absent prefixed tag is created", map[string]bool{}, true},
		{"existing prefixed tag is not recreated", map[string]bool{"mytool/v0.3.1": true}, false},
	}
	for _, c := range cases {
		git := &fakeGit{existing: c.existing}
		if _, err := Calculate("major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\n", git, Options{CreateTag: true}); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		switch {
		case c.wantNew && (len(git.created) != 1 || git.created[0] != "mytool/v0.3.1"):
			t.Errorf("%s: created = %v, want [mytool/v0.3.1]", c.name, git.created)
		case !c.wantNew && len(git.created) != 0:
			t.Errorf("%s: created = %v, want none (idempotent)", c.name, git.created)
		}
	}
}

func TestCalculateTagPrefixMatrix(t *testing.T) {
	// Systematic {prefix source: flag-nonempty, flag-empty-set, unset} x {file
	// prefix present/absent} x {release, prerelease, name-override} x {build
	// present/absent}, with a valid and an invalid prefix in each source so both
	// the composed VersionTag and its fail-closed validation are exercised across
	// the whole matrix rather than in isolation. An explicit flag (set) always
	// wins over the file prefix; when unset the file prefix applies.
	const height = 2
	const sha = "58992ac"

	sources := []struct {
		name      string
		optPrefix string
		optSet    bool
		invalid   bool
	}{
		{"flag-nonempty-valid", "cli/v", true, false},
		{"flag-nonempty-invalid", "cli v/", true, true},
		{"flag-empty-set", "", true, false},
		{"unset", "", false, false},
	}
	files := []struct {
		name    string
		val     string
		invalid bool
	}{
		{"file-absent", "", false},
		{"file-present-valid", "mytool/v", false},
		{"file-present-invalid", "svc x/", true},
	}
	paths := []struct {
		name         string
		yamlName     string
		overrideName string
	}{
		{"release", "", ""},
		{"prerelease", "alpha", ""},
		{"name-override", "alpha", "beta"},
	}
	builds := []struct{ name, val string }{
		{"no-build", ""},
		{"build", "ci.1"},
	}

	for _, src := range sources {
		for _, f := range files {
			for _, p := range paths {
				for _, b := range builds {
					// An explicit flag wins over the file prefix; otherwise the
					// file prefix applies. Validity follows the effective source.
					effPrefix, effInvalid := f.val, f.invalid
					if src.optSet {
						effPrefix, effInvalid = src.optPrefix, src.invalid
					}

					yaml := "major: 0\nminor: 3\npatch: 1\n"
					if f.val != "" {
						yaml += "tagPrefix: " + f.val + "\n"
					}
					if p.yamlName != "" {
						yaml += "name: " + p.yamlName + "\n"
					}
					if b.val != "" {
						yaml += "build: " + b.val + "\n"
					}

					effName := p.overrideName
					if effName == "" {
						effName = p.yamlName
					}
					core := "0.3.1"
					if effName != "" {
						core = fmt.Sprintf("0.3.1-%s.%d.h%s", effName, height, sha)
					}
					if b.val != "" {
						core += "+" + b.val
					}
					wantTag := effPrefix + core

					opts := Options{
						PrereleaseName: p.overrideName,
						TagPrefix:      src.optPrefix,
						TagPrefixSet:   src.optSet,
					}
					git := &fakeGit{height: height, sha: sha}
					got, err := Calculate(yaml, git, opts)
					label := fmt.Sprintf("%s/%s/%s/%s", src.name, f.name, p.name, b.name)

					if effInvalid {
						if err == nil {
							t.Errorf("%s: want fail-closed error for prefix %q, got tag %q", label, effPrefix, got.VersionTag)
						}
						continue
					}
					if err != nil {
						t.Errorf("%s: unexpected error: %v", label, err)
						continue
					}
					if got.VersionTag != wantTag {
						t.Errorf("%s: VersionTag = %q, want %q", label, got.VersionTag, wantTag)
					}
					if got.TagPrefix != effPrefix {
						t.Errorf("%s: TagPrefix = %q, want %q", label, got.TagPrefix, effPrefix)
					}
					if wantRelease := effName == ""; got.IsRelease != wantRelease {
						t.Errorf("%s: IsRelease = %v, want %v", label, got.IsRelease, wantRelease)
					}
				}
			}
		}
	}
}

func TestValidateTag(t *testing.T) {
	cases := []struct {
		name    string
		tag     string
		wantErr bool
	}{
		// Valid.
		{"bare release", "0.3.1", false},
		{"v prefix", "v0.3.1", false},
		{"component prefix", "mytool/v0.3.1", false},
		{"prerelease and build compose", "mytool/v0.3.1-alpha.2.h58992ac+ci.1", false},
		{"multibyte rune allowed", "café/v1.0.0", false},
		// Invalid.
		{"empty", "", true},
		{"single at", "@", true},
		{"double dot", "mytool/v0..3.1", true},
		{"double slash", "mytool//v0.3.1", true},
		{"at brace", "mytool@{/v0.3.1", true},
		{"leading slash", "/mytool/v0.3.1", true},
		{"trailing slash", "mytool/v0.3.1/", true},
		{"leading dash", "-mytool/v0.3.1", true},
		{"trailing dot", "mytool/v0.3.1.", true},
		{"component leading dot", "mytool/.v0.3.1", true},
		{"leading dot", ".mytool/v0.3.1", true},
		{"component trailing lock", "mytool.lock/v0.3.1", true},
		{"trailing lock", "mytool/v0.3.1.lock", true},
		{"space", "mytool v/0.3.1", true},
		{"tilde", "mytool~/0.3.1", true},
		{"caret", "mytool^/0.3.1", true},
		{"colon", "mytool:/0.3.1", true},
		{"question", "mytool?/0.3.1", true},
		{"star", "mytool*/0.3.1", true},
		{"open bracket", "mytool[/0.3.1", true},
		{"backslash", "mytool\\/0.3.1", true},
		{"control char", "mytool\x01/0.3.1", true},
		{"del char", "mytool\x7f/0.3.1", true},
	}
	for _, c := range cases {
		err := ValidateTag(c.tag)
		if c.wantErr && err == nil {
			t.Errorf("%s: ValidateTag(%q) = nil, want error", c.name, c.tag)
		}
		if !c.wantErr && err != nil {
			t.Errorf("%s: ValidateTag(%q) = %v, want nil", c.name, c.tag, err)
		}
	}
}

func TestCalculateInvalidPrefixFailsClosed(t *testing.T) {
	// Even without --tag, an invalid prefix must error rather than emitting a
	// version_tag that git can never create. The message names the prefix.
	git := &fakeGit{}
	_, err := Calculate("major: 0\nminor: 3\npatch: 1\n", git,
		Options{TagPrefix: "mytool v/", TagPrefixSet: true})
	if err == nil {
		t.Fatal("Calculate with an invalid prefix and no --tag = nil error, want fail closed")
	}
	if !strings.Contains(err.Error(), "mytool v/") {
		t.Errorf("error %q does not name the offending prefix", err)
	}
	if len(git.created) != 0 {
		t.Errorf("no tag should be created on validation failure, got %v", git.created)
	}
}

// --- ExecGit integration against a throwaway repo ---

func initRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "t@example.com"},
		{"config", "user.name", "t"},
		{"commit", "--allow-empty", "-q", "-m", "one"},
		{"commit", "--allow-empty", "-q", "-m", "two"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

func TestExecGit(t *testing.T) {
	dir := initRepo(t)
	g := ExecGit{WorkDir: dir}

	if h, err := g.Height(); err != nil || h != 2 {
		t.Errorf("Height = (%d, %v), want (2, nil)", h, err)
	}
	sha, err := g.ShortSHA()
	if err != nil || sha == "" {
		t.Errorf("ShortSHA = (%q, %v)", sha, err)
	}

	if exists, err := g.TagExists("v9.9.9"); err != nil || exists {
		t.Errorf("TagExists(absent) = (%v, %v)", exists, err)
	}
	if err := g.CreateTag("v9.9.9"); err != nil {
		t.Fatal(err)
	}
	if exists, err := g.TagExists("v9.9.9"); err != nil || !exists {
		t.Errorf("TagExists(present) = (%v, %v)", exists, err)
	}
}

func TestExecGitErrors(t *testing.T) {
	// Not a git repository -> commands fail.
	g := ExecGit{WorkDir: t.TempDir()}
	if _, err := g.Height(); err == nil {
		t.Error("expected Height error outside a repo")
	}
	if _, err := g.ShortSHA(); err == nil {
		t.Error("expected ShortSHA error outside a repo")
	}
	if _, err := g.TagExists("x"); err == nil {
		t.Error("expected TagExists error outside a repo")
	}
}

func TestExecGitRunExecError(t *testing.T) {
	// git not on PATH -> non-ExitError branch of run.
	oldPath := os.Getenv("PATH")
	t.Setenv("PATH", "")
	defer os.Setenv("PATH", oldPath)
	g := ExecGit{WorkDir: filepath.Clean(".")}
	if _, err := g.ShortSHA(); err == nil {
		t.Error("expected exec error when git is not on PATH")
	}
}
