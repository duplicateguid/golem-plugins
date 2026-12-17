package cmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/golem-semver/internal/selfupdate"
)

// swapUpdateSeams saves and restores the update seams around a test and
// defaults them to an unmanaged linux/amd64 install.
func swapUpdateSeams(t *testing.T) {
	t.Helper()
	e, p, s := resolveExecFn, platformFn, selfUpdateFn
	t.Cleanup(func() { resolveExecFn, platformFn, selfUpdateFn = e, p, s })
	t.Setenv(envAquaRootDir, "")
	t.Setenv(envGolemPluginDir, "")
	platformFn = func() (string, string) { return "linux", "amd64" }
	resolveExecFn = func() (string, error) { return "/usr/local/bin/golem-semver", nil }
}

func TestRunUpdate(t *testing.T) {
	sep := string(filepath.Separator)
	aquaExe := filepath.Join(sep+"home", "u", ".local", "share", "aquaproj-aqua", "pkgs", "golem-semver")
	customRoot := filepath.Join(sep+"opt", "aqua")

	tests := []struct {
		name       string
		exe        string
		exeErr     error
		aquaRoot   string
		goos       string
		result     selfupdate.Result
		updateErr  error
		wantCalled bool
		wantOut    string
		wantErr    []string
	}{
		{
			name: "updated", exe: "/usr/local/bin/golem-semver", goos: "linux", wantCalled: true,
			result: selfupdate.Result{From: "1.2.0", To: "1.3.0", Tag: "projects/golem-semver/v1.3.0", Updated: true},
			wantOut: "Updated golem-semver 1.2.0 -> 1.3.0.\nRelease notes: " +
				"https://github.com/duplicateguid/golem-plugins/releases/tag/projects%2Fgolem-semver%2Fv1.3.0\n",
		},
		{
			name: "up to date", exe: "/usr/local/bin/golem-semver", goos: "linux", wantCalled: true,
			result:  selfupdate.Result{From: "1.3.0", To: "1.3.0", Tag: "v1.3.0"},
			wantOut: "Already up to date (1.3.0).\n",
		},
		{
			name: "update error carries linux instructions", exe: "/usr/local/bin/golem-semver", goos: "linux", wantCalled: true,
			updateErr: errors.New("checksum mismatch"),
			wantErr: []string{"checksum mismatch", `--pattern "golem-semver_*_linux_amd64.tar.gz"`, "replace /usr/local/bin/golem-semver",
				"gh release download <tag> --repo duplicateguid/golem-plugins"},
		},
		{
			name: "update error carries windows instructions", exe: `C:\tools\golem-semver.exe`, goos: "windows", wantCalled: true,
			updateErr: errors.New("boom"),
			wantErr:   []string{`--pattern "golem-semver_*_windows_amd64.zip"`},
		},
		{
			name: "unresolvable executable", exeErr: errors.New("no exe"), goos: "linux",
			wantErr: []string{"resolving the golem-semver executable", "replace golem-semver with"},
		},
		{
			name: "default aqua root refused", exe: aquaExe, goos: "linux",
			wantErr: []string{aquaExe + " is managed by aqua", "aqua install"},
		},
		{
			name: "custom aqua root refused", exe: filepath.Join(customRoot, "pkgs", "golem-semver"), aquaRoot: customRoot, goos: "linux",
			wantErr: []string{"is managed by aqua"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			swapUpdateSeams(t)
			t.Setenv(envAquaRootDir, tc.aquaRoot)
			platformFn = func() (string, string) { return tc.goos, "amd64" }
			resolveExecFn = func() (string, error) { return tc.exe, tc.exeErr }
			called := false
			selfUpdateFn = func(goos, goarch, current, exe string) (selfupdate.Result, error) {
				called = true
				if goos != tc.goos || goarch != "amd64" || current != Version || exe != tc.exe {
					t.Errorf("selfUpdateFn(%q, %q, %q, %q)", goos, goarch, current, exe)
				}
				return tc.result, tc.updateErr
			}

			c, out, _ := newTestCmd()
			err := runUpdate(c)
			if called != tc.wantCalled {
				t.Errorf("updater called = %v, want %v", called, tc.wantCalled)
			}
			if len(tc.wantErr) == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if out.String() != tc.wantOut {
					t.Errorf("stdout = %q, want %q", out.String(), tc.wantOut)
				}
				return
			}
			if code := exitCode(t, err); code != ExitRuntime {
				t.Errorf("code = %d, want %d", code, ExitRuntime)
			}
			for _, w := range tc.wantErr {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not contain %q", err, w)
				}
			}
		})
	}
}

func TestIsAquaManaged(t *testing.T) {
	sep := string(filepath.Separator)
	root := filepath.Join(sep+"opt", "aqua")
	tests := []struct {
		name     string
		exe      string
		aquaRoot string
		want     bool
	}{
		{name: "aqua dir segment", exe: filepath.Join(sep+"x", "aquaproj-aqua", "bin", "golem-semver"), want: true},
		{name: "similar segment is not aqua", exe: filepath.Join(sep+"x", "aquaproj-aqua-old", "golem-semver")},
		{name: "plain path", exe: filepath.Join(sep+"usr", "bin", "golem-semver")},
		{name: "under explicit root", exe: filepath.Join(root, "pkgs", "golem-semver"), aquaRoot: root, want: true},
		{name: "explicit root itself", exe: root, aquaRoot: root, want: true},
		{name: "sibling of explicit root", exe: filepath.Join(sep+"opt", "aqua2", "golem-semver"), aquaRoot: root},
		{name: "parent of explicit root", exe: filepath.Join(sep+"opt", "golem-semver"), aquaRoot: root},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isAquaManaged(tc.exe, tc.aquaRoot); got != tc.want {
				t.Errorf("isAquaManaged(%q, %q) = %v, want %v", tc.exe, tc.aquaRoot, got, tc.want)
			}
		})
	}
}

func TestIsWithinFollowsSymlinkedRoot(t *testing.T) {
	realRoot := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(realRoot); err == nil {
		realRoot = resolved
	}
	link := filepath.Join(t.TempDir(), "aqua-link")
	if err := os.Symlink(realRoot, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if !isWithin(filepath.Join(realRoot, "pkgs", "golem-semver"), link) {
		t.Error("a path under the symlink target should be within the symlinked root")
	}
}

func TestResolveExecutable(t *testing.T) {
	exe, err := resolveExecutable()
	if err != nil {
		t.Fatalf("resolveExecutable: %v", err)
	}
	if !filepath.IsAbs(exe) {
		t.Errorf("resolved executable %q is not absolute", exe)
	}
}

func TestDefaultSelfUpdateRefusesDevBuild(t *testing.T) {
	_, err := selfUpdateFn("linux", "amd64", "dev", "/nonexistent/golem-semver")
	if err == nil || !strings.Contains(err.Error(), "development build") {
		t.Fatalf("err = %v, want a development-build refusal", err)
	}
}

func TestUpdateCommandThroughRoot(t *testing.T) {
	swapUpdateSeams(t)
	selfUpdateFn = func(_, _, _, _ string) (selfupdate.Result, error) {
		return selfupdate.Result{From: "1.2.0", To: "1.2.0", Tag: "v1.2.0"}, nil
	}

	root := NewRootCmd()
	root.PersistentPreRunE = nil
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{"update"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Already up to date") {
		t.Errorf("output = %q", out.String())
	}
}

// pluginDirExe lays out an installed plugin whose manifest holds manifest, and
// returns the path of the binary inside it.
func pluginDirExe(t *testing.T, manifest string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, golemManifestName), manifest)
	return filepath.Join(dir, "bin", progName)
}

func TestRunUpdateRefusesGolemManaged(t *testing.T) {
	tests := map[string]struct {
		manifest  string
		pluginDir string
		want      bool
	}{
		"run by golem":         {manifest: "name: other\n", pluginDir: "/anywhere", want: true},
		"under the plugin dir": {manifest: "name: semver\n", want: true},
		"unparseable manifest": {manifest: ": [\n", want: true},
		"another plugin":       {manifest: "name: other\n"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			swapUpdateSeams(t)
			t.Setenv(envGolemPluginDir, tc.pluginDir)
			exe := pluginDirExe(t, tc.manifest)
			resolveExecFn = func() (string, error) { return exe, nil }
			called := false
			selfUpdateFn = func(_, _, _, _ string) (selfupdate.Result, error) {
				called = true
				return selfupdate.Result{From: "1.0.0"}, nil
			}

			c, _, _ := newTestCmd()
			err := runUpdate(c)
			if called == tc.want {
				t.Errorf("updater called = %v, want %v", called, !tc.want)
			}
			if !tc.want {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if code := exitCode(t, err); code != ExitRuntime {
				t.Errorf("code = %d, want %d", code, ExitRuntime)
			}
			if !strings.Contains(err.Error(), "`gol plugin update semver`") {
				t.Errorf("error %q does not name the golem command", err)
			}
		})
	}
}

func TestIsPluginDirUnreadableManifestCounts(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, golemManifestName), 0o755); err != nil {
		t.Fatal(err)
	}
	if !isPluginDir(dir) {
		t.Error("an unreadable manifest must fail closed")
	}
}
