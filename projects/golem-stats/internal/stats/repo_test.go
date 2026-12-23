package stats

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRemoteID(t *testing.T) {
	tests := []struct{ name, remote, want string }{
		{"https", "https://github.com/acme/shop.git", "github.com/acme/shop"},
		{"credentials are dropped", "https://me:s3cret@github.com/acme/shop", "github.com/acme/shop"},
		{"ssh url with port", "ssh://git@git.acme.io:2222/team/shop.git", "git.acme.io/team/shop"},
		{"short ssh", "git@github.com:Acme/Shop.git", "github.com/acme/shop"},
		{"short ssh without user", "github.com:acme/shop", "github.com/acme/shop"},
		{"nested groups", "https://gitlab.com/a/b/c.git", "gitlab.com/a/b/c"},
		{"local directory", "/srv/git/shop.git", ""},
		{"file url", "file:///srv/git/shop.git", ""},
		{"windows directory", `C:\git\shop`, ""},
		{"none", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := remoteID(tt.remote); got != tt.want {
				t.Errorf("remoteID(%q) = %q, want %q", tt.remote, got, tt.want)
			}
		})
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestRepoID(t *testing.T) {
	ctx := context.Background()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := RepoID(ctx, sub); got != sub {
		t.Errorf("outside git: %q, want %q", got, sub)
	}
	runGit(t, dir, "init", "-q")
	if got := RepoID(ctx, sub); got != dir {
		t.Errorf("without a remote: %q, want the top directory %q", got, dir)
	}
	runGit(t, dir, "remote", "add", "origin", "git@github.com:acme/shop.git")
	if got := RepoID(ctx, sub); got != "github.com/acme/shop" {
		t.Errorf("with a remote: %q", got)
	}
}
