package conflict

import (
	"strings"
	"testing"

	"udit.ca/golem-semver/internal/version"
)

func v(major, minor, patch int, name ...string) version.Version {
	out := version.Version{Major: major, Minor: minor, Patch: patch}
	if len(name) > 0 {
		out.Name = name[0]
	}
	return out
}

func vb(major, minor, patch int, name, build string) version.Version {
	return version.Version{Major: major, Minor: minor, Patch: patch, Name: name, Build: build}
}

func TestResolveVersion(t *testing.T) {
	cases := []struct {
		name       string
		master, pr version.Version
		want       version.Version
	}{
		{"PR drops alpha at master number -> release that number", v(0, 18, 2, "alpha"), v(0, 18, 2), v(0, 18, 2)},
		{"feature-and-release: PR drops alpha, honour PR number", v(0, 18, 2, "alpha"), v(0, 19, 0), v(0, 19, 0)},
		{"breaking release: honour PR number, no auto major bump", v(0, 18, 2, "alpha"), v(0, 18, 3), v(0, 18, 3)},
		{"normal alpha PR keeps alpha: master authoritative", v(0, 18, 2, "alpha"), v(0, 18, 3, "alpha"), v(0, 18, 2, "alpha")},
		{"stale alpha PR below master alpha: keep master", v(0, 19, 0, "alpha"), v(0, 18, 2, "alpha"), v(0, 19, 0, "alpha")},
		{"higher alpha PR number still stale: keep master", v(0, 18, 2, "alpha"), v(0, 20, 0, "alpha"), v(0, 18, 2, "alpha")},
		{"master release, PR introduces alpha: alpha of next patch", v(0, 18, 2), v(0, 18, 2, "alpha"), v(0, 18, 3, "alpha")},
		{"both releases, PR number higher: honour PR number", v(0, 18, 2), v(0, 18, 3), v(0, 18, 3)},
		{"PR releases a regressing number: next patch", v(0, 18, 1), v(0, 18, 0), v(0, 18, 2)},
		{"PR releases lower number than master alpha: release master number", v(0, 18, 2, "alpha"), v(0, 17, 0), v(0, 18, 2)},
		{"identical releases: next patch", v(1, 2, 3), v(1, 2, 3), v(1, 2, 4)},
	}
	for _, c := range cases {
		got := ResolveVersion(c.master, c.pr)
		if got != c.want {
			t.Errorf("%s: ResolveVersion(%+v, %+v) = %+v, want %+v", c.name, c.master, c.pr, got, c.want)
		}
		if version.Compare(got, c.master) < 0 {
			t.Errorf("%s: regression: %+v < master %+v", c.name, got, c.master)
		}
	}
}

func TestBreakingChangeAdvisory(t *testing.T) {
	// Breaking title, resolved stays on master's major -> advisory mentioning version.
	adv := BreakingChangeAdvisory(v(0, 18, 2, "alpha"), v(0, 18, 3), "feat!: drop field")
	if !strings.Contains(adv, "breaking change") || !strings.Contains(adv, "major version bump") || !strings.Contains(adv, "0.18.3") {
		t.Errorf("expected advisory mentioning breaking change and 0.18.3, got %q", adv)
	}
	// Breaking title but a major bump happened -> no advisory.
	if got := BreakingChangeAdvisory(v(0, 18, 2), v(1, 0, 0), "feat!: drop field"); got != "" {
		t.Errorf("expected no advisory after major bump, got %q", got)
	}
	// Non-breaking titles -> no advisory.
	if got := BreakingChangeAdvisory(v(0, 18, 2, "alpha"), v(0, 18, 3), "feat: add"); got != "" {
		t.Errorf("expected no advisory for feat, got %q", got)
	}
	if got := BreakingChangeAdvisory(v(0, 18, 2, "alpha"), v(0, 18, 3), "fix: patch"); got != "" {
		t.Errorf("expected no advisory for fix, got %q", got)
	}
}

func TestResolveFiles(t *testing.T) {
	// Conflict where the PR drops alpha at master number.
	content, advisory, err := ResolveFiles(
		"major: 0\nminor: 18\npatch: 2\nname: alpha\n",
		"major: 0\nminor: 18\npatch: 2\n",
		"fix: token",
	)
	if err != nil {
		t.Fatal(err)
	}
	if content != "major: 0\nminor: 18\npatch: 2\n" {
		t.Errorf("content = %q", content)
	}
	if advisory != "" {
		t.Errorf("advisory = %q, want empty", advisory)
	}

	// Breaking-change release surfaces an advisory.
	content, advisory, err = ResolveFiles(
		"major: 0\nminor: 18\npatch: 2\nname: alpha\n",
		"major: 0\nminor: 18\npatch: 3\n",
		"feat!: remove api",
	)
	if err != nil {
		t.Fatal(err)
	}
	if content != "major: 0\nminor: 18\npatch: 3\n" {
		t.Errorf("content = %q", content)
	}
	if !strings.Contains(advisory, "breaking change") {
		t.Errorf("expected advisory, got %q", advisory)
	}
}

func TestResolveFilesParseError(t *testing.T) {
	if _, _, err := ResolveFiles("not-valid\n", "major: 0\nminor: 1\npatch: 0\n", "fix: x"); err == nil {
		t.Error("expected error on malformed ours")
	}
	if _, _, err := ResolveFiles("major: 0\nminor: 1\npatch: 0\n", "bad\n", "fix: x"); err == nil {
		t.Error("expected error on malformed theirs")
	}
}

func TestResolveVersionBuild(t *testing.T) {
	cases := []struct {
		name       string
		master, pr version.Version
		wantBuild  string
	}{
		// PR build wins when both sides have differing build metadata.
		{"pr-build-wins", vb(0, 18, 2, "alpha", "master-build"), vb(0, 18, 3, "alpha", "pr-build"), "pr-build"},
		// PR has build, master has none: PR's build carried.
		{"pr-build-only", v(0, 18, 2, "alpha"), vb(0, 18, 3, "alpha", "pr-build"), "pr-build"},
		// Master has build, PR has none: master's build preserved.
		{"master-build-only", vb(0, 18, 2, "alpha", "master-build"), v(0, 18, 3, "alpha"), "master-build"},
		// Neither has build: no build in result.
		{"no-build", v(0, 18, 2, "alpha"), v(0, 18, 3, "alpha"), ""},
		// Same build on both sides: that build carried (PR wins = same value).
		{"same-build", vb(0, 18, 2, "alpha", "same"), vb(0, 18, 3, "alpha", "same"), "same"},
		// Release path: PR's build wins.
		{"release-pr-build", vb(1, 0, 0, "alpha", "master-b"), vb(1, 0, 0, "", "pr-b"), "pr-b"},
		// Release path: master build preserved when PR has none.
		{"release-master-build", vb(1, 0, 0, "alpha", "master-b"), v(1, 0, 0), "master-b"},
	}
	for _, c := range cases {
		got := ResolveVersion(c.master, c.pr)
		if got.Build != c.wantBuild {
			t.Errorf("%s: Build = %q, want %q (full result: %+v)", c.name, got.Build, c.wantBuild, got)
		}
	}
}

func TestResolveFilesBuild(t *testing.T) {
	// Build metadata round-trips through ResolveFiles when PR carries it.
	content, _, err := ResolveFiles(
		"major: 1\nminor: 0\npatch: 0\nname: alpha\n",
		"major: 1\nminor: 0\npatch: 0\nbuild: ci.42\n",
		"fix: release",
	)
	if err != nil {
		t.Fatal(err)
	}
	if content != "major: 1\nminor: 0\npatch: 0\nbuild: ci.42\n" {
		t.Errorf("release with PR build = %q", content)
	}

	// Master's build preserved when PR has none.
	content, _, err = ResolveFiles(
		"major: 1\nminor: 0\npatch: 0\nname: alpha\nbuild: master-b\n",
		"major: 1\nminor: 0\npatch: 0\n",
		"fix: release",
	)
	if err != nil {
		t.Fatal(err)
	}
	if content != "major: 1\nminor: 0\npatch: 0\nbuild: master-b\n" {
		t.Errorf("release preserving master build = %q", content)
	}
}

func TestResolveVersionTagPrefix(t *testing.T) {
	// Systematic matrix: {master prefix set/unset} x {pr prefix set/unset} x
	// {master.Name empty/non-empty} x {release path, prerelease path}. The
	// resolved prefix must always be the PR's when set, else master's, on every
	// branch of ResolveVersion (including the prerelease/master.Name=="" branch,
	// the first-bump-after-release flow, which is the most common real case).
	masterPrefixes := []string{"", "master/v"}
	prPrefixes := []string{"", "pr/v"}
	masterNames := []string{"", "alpha"}
	// prName drives the path: "" is the release path (Rule 2), non-empty is the
	// prerelease path (Rule 1).
	prNames := []string{"", "beta"}
	for _, mp := range masterPrefixes {
		for _, pp := range prPrefixes {
			for _, mn := range masterNames {
				for _, pn := range prNames {
					master := version.Version{Major: 0, Minor: 3, Patch: 1, Name: mn, TagPrefix: mp}
					pr := version.Version{Major: 0, Minor: 3, Patch: 2, Name: pn, TagPrefix: pp}
					want := mp
					if pp != "" {
						want = pp
					}
					got := ResolveVersion(master, pr)
					if got.TagPrefix != want {
						t.Errorf("master(name=%q,prefix=%q) pr(name=%q,prefix=%q): TagPrefix=%q, want %q (full: %+v)",
							mn, mp, pn, pp, got.TagPrefix, want, got)
					}
				}
			}
		}
	}
}

func TestResolveFilesTagPrefix(t *testing.T) {
	// tagPrefix round-trips through ResolveFiles (the merge driver end-to-end) so
	// a component's tag namespace is never silently dropped on conflict
	// resolution, proven where it actually matters.
	cases := []struct {
		name        string
		ours        string // master / base side
		theirs      string // PR side
		wantContent string
	}{
		{
			// Release PR: master's prefix preserved.
			"release-preserves-master-prefix",
			"major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\nname: alpha\n",
			"major: 0\nminor: 3\npatch: 1\n",
			"major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\n",
		},
		{
			// PR sets its own prefix on a release: PR's prefix wins.
			"release-pr-prefix-wins",
			"major: 0\nminor: 3\npatch: 1\ntagPrefix: master/v\nname: alpha\n",
			"major: 0\nminor: 3\npatch: 2\ntagPrefix: pr/v\n",
			"major: 0\nminor: 3\npatch: 2\ntagPrefix: pr/v\n",
		},
		{
			// Clean release master, PR introduces a prerelease (first bump after a
			// release): master's prefix survives the ApplyBump(else) branch.
			"release-master-prerelease-pr-preserves-prefix",
			"major: 0\nminor: 3\npatch: 1\ntagPrefix: mytool/v\n",
			"major: 0\nminor: 3\npatch: 1\nname: alpha\n",
			"major: 0\nminor: 3\npatch: 2\ntagPrefix: mytool/v\nname: alpha\n",
		},
	}
	for _, c := range cases {
		content, _, err := ResolveFiles(c.ours, c.theirs, "fix: release")
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if content != c.wantContent {
			t.Errorf("%s: content = %q, want %q", c.name, content, c.wantContent)
		}
	}
}
