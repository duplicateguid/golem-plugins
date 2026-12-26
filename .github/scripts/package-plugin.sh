#!/usr/bin/env bash
# Build one plugin's release assets, cross-compiling with plain go: gol can only
# package for the platform it runs on. Per platform:
#   golem-plugin-<name>-<os>-<arch>.tar.gz, what `gol plugin install <name>`
#   downloads, laid out as `gol build plugin <name>` lays it out, with
#   plugin.yaml (`prebuilt: true`) at the root, the executable it names under
#   bin/, and the plugin's ATTRIBUTIONS.md if it has one.
# Plus golem-plugins.yaml, the release descriptor holding this plugin's entry.
# The semver plugin also gets what `golem-semver update` downloads:
# golem-semver_<version>_<os>_<arch>.tar.gz (.zip on windows) and checksums.txt,
# the SHA-256 of every archive above. The release workflow signs checksums.txt.
#
# Usage: package-plugin.sh <name> [TAG]
#   <name> is a plugin with a projects/golem-<name>/ directory.
#   TAG, when given, must be projects/golem-<name>/v<version> or
#   projects/golem-<name>/v<version>-<prerelease>, where <version> is the
#   plugin's version.yaml. A TAG means a release, which is always every platform
#   into the default directory.
# Environment (refused with a TAG):
#   PLUGIN_PLATFORMS  space-separated os/arch list (default: every platform)
#   PLUGIN_OUT_DIR    output directory (default: artifacts/release)
# The output directory's earlier assets of this plugin are removed first.
# Needs go, git, GNU tar and, for a windows build of semver, zip.
set -euo pipefail

readonly manifest=plugin.yaml
readonly checksums=checksums.txt
readonly descriptor=golem-plugins.yaml
# The licences of what a plugin copied from others, which must ship with it.
readonly attributions=ATTRIBUTIONS.md
# The plugin that also ships a standalone binary with its own updater.
readonly standalone_plugin=semver
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
readonly root

platforms="${PLUGIN_PLATFORMS:-linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64}"
out="${PLUGIN_OUT_DIR:-$root/artifacts/release}"
plugin="${1:-}"
tag="${2:-}"

die() {
	echo "package-plugin: $*" >&2
	exit 1
}

[[ "$plugin" =~ ^[a-z0-9][a-z0-9-]*$ ]] || die "usage: package-plugin.sh <name> [TAG]"
readonly name="golem-$plugin"
readonly path="projects/$name"
readonly project="$root/$path"
[[ -f "$project/$manifest" ]] || die "no plugin $plugin: $path/$manifest does not exist"

# manifest_value <key> prints the single-line value plugin.yaml gives a key, as
# written, quotes included.
manifest_value() {
	sed -n "s/^$1: //p" "$project/$manifest"
}

mkdir -p "$out"
out="$(cd "$out" && pwd)"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT

# semver computes every plugin's version, its own included.
version="$(go -C "$root/projects/golem-semver" run . repo-version --file "$project/version.yaml")"
grep -qxF "version: $version" "$project/$manifest" ||
	die "$manifest does not carry version $version from version.yaml"
readonly tag_prefix="$path/v"
if [[ -n "$tag" && "$tag" != "$tag_prefix$version" && ! "$tag" =~ ^"$tag_prefix$version"-[0-9A-Za-z.-]+$ ]]; then
	die "tag $tag does not match version.yaml: it must be $tag_prefix$version or $tag_prefix$version-<prerelease>"
fi
if [[ -n "$tag" && -n "${PLUGIN_PLATFORMS:-}${PLUGIN_OUT_DIR:-}" ]]; then
	die "PLUGIN_PLATFORMS and PLUGIN_OUT_DIR cannot be set for the release of $tag; unset them"
fi

description="$(manifest_value shortDescription)"
[[ -n "$description" && "$description" != [\|\>]* ]] ||
	die "$manifest needs a single-line shortDescription"
golem_range="$(manifest_value golemVersion)"
if [[ -z "$golem_range" ]]; then
	major="$(manifest_value golemMajor)"
	[[ "$major" =~ ^[1-9][0-9]*$ ]] || die "$manifest needs golemVersion or a golemMajor"
	golem_range="\">=$major.0.0-0 <$((major + 1)).0.0-0\""
fi

# An earlier run's assets must not pass for this one's.
rm -f "$out/golem-plugin-$plugin"-*.tar.gz "$out/$descriptor"
if [[ "$plugin" == "$standalone_plugin" ]]; then
	rm -f "$out/$name"_*.tar.gz "$out/$name"_*.zip "$out/$checksums"*
fi

stamp="${tag:+${tag#"$tag_prefix"}}"
stamp="${stamp:-$version}"
module="$(go -C "$project" list -m)"
commit="$(git -C "$root" rev-parse --short HEAD)"
epoch="$(git -C "$root" log -1 --format=%ct)"
built="$(TZ=UTC git -C "$root" log -1 --date=format-local:%Y-%m-%dT%H:%M:%SZ --format=%cd)"
ldflags="-s -w -X $module/cmd.Version=$stamp -X $module/cmd.GitCommit=$commit -X $module/cmd.BuildDate=$built"
archives=()
built_platforms=()

# archive_tar <dir> <asset> <entry>... writes a reproducible tar.gz of the
# entries. They are named without "./": gol rejects the archive root as an entry.
archive_tar() {
	local dir="$1" asset="$2"
	shift 2
	tar -C "$dir" --sort=name --mtime="@$epoch" --owner=0 --group=0 --numeric-owner \
		--mode='u+rwX,go+rX,go-w' -cf - "$@" |
		gzip -n >"$stage/$asset"
}

# publish <asset> moves a finished archive into the output directory.
publish() {
	mv "$stage/$1" "$out/$1"
	archives+=("$1")
	echo "$out/$1"
}

# package_standalone <os> <arch> <binary> writes the archive the updater reads:
# the binary and the README at its root.
package_standalone() {
	local goos="$1" goarch="$2" binary="$3" dir="$stage/standalone-$1-$2" asset
	asset="${name}_${stamp}_${goos}_${goarch}"
	mkdir -p "$dir"
	cp "$binary" "$project/README.md" "$dir/"
	if [[ "$goos" == windows ]]; then
		asset+=.zip
		chmod 0755 "$dir/$name.exe"
		chmod 0644 "$dir/README.md"
		touch -d "@$epoch" "$dir/$name.exe" "$dir/README.md"
		(cd "$dir" && TZ=UTC zip -q -X "$stage/$asset" README.md "$name.exe")
	else
		asset+=.tar.gz
		archive_tar "$dir" "$asset" README.md "$name"
	fi
	publish "$asset"
}

# package_platform <os> <arch> writes the archives for one platform.
package_platform() {
	local goos="$1" goarch="$2" exe="" dir asset
	local entries=(README.md Taskfile.yml bin "$manifest")
	[[ "$goos" != windows ]] || exe=.exe
	dir="$stage/$goos-$goarch"
	asset="golem-plugin-$plugin-$goos-$goarch.tar.gz"

	mkdir -p "$dir/bin"
	CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go -C "$project" build -trimpath -buildvcs=false \
		-ldflags "$ldflags" -o "$dir/bin/$name$exe" .
	cp "$project/README.md" "$project/Taskfile.yml" "$dir/"
	if [[ -f "$project/$attributions" ]]; then
		cp "$project/$attributions" "$dir/"
		entries+=("$attributions")
	fi
	# The package ships its command, so installing it must not run the build
	# hooks. The project's own manifest stays unmarked for source installs.
	sed "s|^command: \./bin/$name\$|&$exe|" "$project/$manifest" >"$dir/$manifest"
	echo "prebuilt: true" >>"$dir/$manifest"
	grep -qxF "command: ./bin/$name$exe" "$dir/$manifest" ||
		die "$manifest does not name ./bin/$name$exe as its command"

	archive_tar "$dir" "$asset" "${entries[@]}"
	publish "$asset"
	if [[ "$plugin" == "$standalone_plugin" ]]; then
		package_standalone "$goos" "$goarch" "$dir/bin/$name$exe"
	fi
	built_platforms+=("$goos/$goarch")
}

# write_descriptor writes the release descriptor: this plugin's entry alone.
write_descriptor() {
	local list
	list="$(printf '%s, ' "${built_platforms[@]}")"
	cat >"$out/$descriptor" <<-YAML
		apiVersion: golem.udit.ca/v1
		kind: PluginRepo
		plugins:
		  - name: $plugin
		    path: $path
		    tagPattern: "projects/golem-{name}/v{version}"
		    shortDescription: $description
		    version: "$stamp"
		    golemVersion: $golem_range
		    platforms: [${list%, }]
	YAML
	echo "$out/$descriptor"
}

for platform in $platforms; do
	package_platform "${platform%/*}" "${platform#*/}"
done
write_descriptor
if [[ "$plugin" == "$standalone_plugin" ]]; then
	(cd "$out" && sha256sum "${archives[@]}") >"$out/$checksums"
	echo "$out/$checksums"
fi
