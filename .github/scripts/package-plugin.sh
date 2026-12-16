#!/usr/bin/env bash
# Build the release packages `gol plugin install semver` downloads, one per
# platform: golem-plugin-semver-<os>-<arch>.tar.gz, laid out as
# `gol build plugin semver` lays it out, with plugin.yaml (`prebuilt: true`) at
# the root and the executable it names under bin/. gol can only package for the
# platform it runs on, so this cross-compiles with plain go.
#
# Usage: package-plugin.sh [TAG]
#   TAG, when given, must be v<version> or v<version>-<prerelease>, where
#   <version> is the plugin's version.yaml. A TAG means a release, which is
#   always every platform into the default directory.
# Environment (refused with a TAG):
#   PLUGIN_PLATFORMS  space-separated os/arch list (default: every platform)
#   PLUGIN_OUT_DIR    output directory (default: artifacts/release)
# The output directory's earlier golem-plugin-semver-*.tar.gz are removed first.
# Needs go, git and GNU tar.
set -euo pipefail

readonly name=golem-semver
readonly manifest=plugin.yaml
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
readonly root
readonly project="$root/projects/$name"

platforms="${PLUGIN_PLATFORMS:-linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64}"
out="${PLUGIN_OUT_DIR:-$root/artifacts/release}"
tag="${1:-}"

die() {
	echo "package-plugin: $*" >&2
	exit 1
}

mkdir -p "$out"
out="$(cd "$out" && pwd)"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT

version="$(go -C "$project" run . repo-version --file version.yaml)"
grep -qxF "version: $version" "$project/$manifest" ||
	die "$manifest does not carry version $version from version.yaml"
case "$tag" in
"" | "v$version" | "v$version-"*) ;;
*) die "tag $tag does not match version.yaml: it must be v$version or v$version-<prerelease>" ;;
esac
if [[ -n "$tag" && -n "${PLUGIN_PLATFORMS:-}${PLUGIN_OUT_DIR:-}" ]]; then
	die "PLUGIN_PLATFORMS and PLUGIN_OUT_DIR cannot be set for the release of $tag; unset them"
fi

# An earlier run's archives must not pass for this one's.
rm -f "$out"/golem-plugin-semver-*.tar.gz

stamp="${tag:-v$version}"
module="$(go -C "$project" list -m)"
commit="$(git -C "$root" rev-parse --short HEAD)"
epoch="$(git -C "$root" log -1 --format=%ct)"
built="$(TZ=UTC git -C "$root" log -1 --date=format-local:%Y-%m-%dT%H:%M:%SZ --format=%cd)"
ldflags="-s -w -X $module/cmd.Version=${stamp#v} -X $module/cmd.GitCommit=$commit -X $module/cmd.BuildDate=$built"

# package_platform <os> <arch> writes the archive for one platform.
package_platform() {
	local goos="$1" goarch="$2" exe="" dir asset
	[[ "$goos" != windows ]] || exe=.exe
	dir="$stage/$goos-$goarch"
	asset="golem-plugin-semver-$goos-$goarch.tar.gz"

	mkdir -p "$dir/bin"
	CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go -C "$project" build -trimpath -buildvcs=false \
		-ldflags "$ldflags" -o "$dir/bin/$name$exe" .
	cp "$project/README.md" "$project/Taskfile.yml" "$dir/"
	# The package ships its command, so installing it must not run the build
	# hooks. The project's own manifest stays unmarked for source installs.
	sed "s|^command: \./bin/$name\$|&$exe|" "$project/$manifest" >"$dir/$manifest"
	echo "prebuilt: true" >>"$dir/$manifest"
	grep -qxF "command: ./bin/$name$exe" "$dir/$manifest" ||
		die "$manifest does not name ./bin/$name$exe as its command"

	# Entries are named without "./": gol rejects the archive root as an entry.
	tar -C "$dir" --sort=name --mtime="@$epoch" --owner=0 --group=0 --numeric-owner \
		--mode='u+rwX,go+rX,go-w' -cf - README.md Taskfile.yml bin "$manifest" |
		gzip -n >"$stage/$asset"
	mv "$stage/$asset" "$out/$asset"
	echo "$out/$asset"
}

for platform in $platforms; do
	package_platform "${platform%/*}" "${platform#*/}"
done
