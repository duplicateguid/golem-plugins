package stats

import (
	"context"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// RepoID names the repository dir is in, as gol does in the repo field: the
// host and path of its origin remote, such as "github.com/acme/shop", or its
// directory when it has no remote.
func RepoID(ctx context.Context, dir string) string {
	if remote, err := git(ctx, dir, "remote", "get-url", "origin"); err == nil {
		if id := remoteID(remote); id != "" {
			return id
		}
	}
	if top, err := git(ctx, dir, "rev-parse", "--show-toplevel"); err == nil {
		return top
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// scpRemote matches the short SSH form, git@github.com:acme/shop.git.
var scpRemote = regexp.MustCompile(`^(?:[^@/]+@)?([^/:]{2,}):([^/].*|/.*)$`)

// remoteID reduces the URL of a remote to host and path. It returns "" for a
// remote that is a local directory.
func remoteID(remote string) string {
	host, path := "", ""
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		if err != nil {
			return ""
		}
		host, path = u.Hostname(), u.Path
	} else if m := scpRemote.FindStringSubmatch(remote); m != nil {
		host, path = m[1], m[2]
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	if host == "" || path == "" {
		return ""
	}
	return strings.ToLower(host + "/" + path)
}
