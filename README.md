# golem-semver

A deterministic versioning CLI, packaged as the [Golem](https://github.com/duplicateguid/golem)
plugin `semver` and run as `gol semver <command>`. It computes repository and
component versions from `version.yaml`, bumps them, resolves their merge
conflicts and works out what a change must build, test, version and release.

Commands, flags, file formats and exit codes are in the
[plugin guide](projects/golem-semver/README.md). Domain vocabulary and design
decisions are in [CONTEXT.md](CONTEXT.md).

## Layout

This is a Golem workspace with one project.

```
taskfile.yml                  workspace tasks
version.yaml                  workspace version
.goreleaser.yaml              release archives
.github/scripts/              plugin packaging, retired-name guard
projects/golem-semver/        the Go module (udit.ca/golem-semver) and plugin
  plugin.yaml                 plugin manifest
  Taskfile.yml                build (the plugin's install hook), test, lint
  version.yaml                plugin version
  cmd/  internal/  main.go
```

## Install from a local checkout

You need Golem 1.x, `git`, [Task](https://taskfile.dev) and Go. From the
repository root:

```sh
gol plugin install "$PWD/projects/golem-semver"   # add --force to reinstall
gol semver version
```

The module path `udit.ca/golem-semver` does not resolve with `go get` or
`go install`; build from source.

## Build

From the repository root:

```sh
task build               # plain go build, into projects/golem-semver/bin/
gol build plugin semver  # packaged plugin, into artifacts/projects/golem-semver/
```

`task` (or `task build-projects`) runs the second. It needs no container image.
Golem's preflight warns if a tool it resolves versions with is missing; this
build reads `version.yaml` itself and does not use it.

Neither goes through `gol build go`: Golem needs this plugin to compute
versions, so building it that way would be circular.

## Development

| Task | What it does |
| --- | --- |
| `task test` | unit tests |
| `task cover` | tests, failing below 85% total coverage |
| `task lint` | golangci-lint |
| `task fmt` / `task fmt:check` | apply or verify gofmt and goimports |
| `task package` | plugin release archives, into `artifacts/release/` |
| `task guard` | check for retired names |
| `task check` | `fmt:check`, `lint`, `cover`, `guard` |

Some `gol` commands report that golem-managed files "have not been generated".
Those are CI workflows, a docs site and scanner settings, which this repository
deliberately does not carry.

## Releases

A release is made with [GoReleaser](https://goreleaser.com) from a `vX.Y.Z` tag
matching the plugin's `version.yaml`. There is no CI workflow that runs it; run
`goreleaser release --clean` on linux (it needs Go, git, GNU tar, `cosign` and a
GitHub token). `.goreleaser.yaml` publishes, for linux, darwin and windows on
amd64 and arm64:

| Asset | Used by |
| --- | --- |
| `golem-plugin-semver-<os>-<arch>.tar.gz` | `gol plugin install semver` and `gol plugin update semver` |
| `golem-semver_<version>_<os>_<arch>.tar.gz` (`.zip` on windows) | `golem-semver update` (standalone binary) |
| `checksums.txt`, `.sig`, `.pem` | SHA-256 of every archive above, with a keyless cosign signature |

The plugin archive holds `plugin.yaml` (marked `prebuilt: true`, so installing it
runs no build and needs neither Go nor Task), `bin/golem-semver` (`.exe` on
windows), `README.md` and `Taskfile.yml`. `gol` checks it against the digest
GitHub publishes for the asset. `task package` builds these archives alone, into
`artifacts/release/`.

A prerelease tag (`vX.Y.Z-<prerelease>`) publishes a GitHub prerelease, which
`gol plugin install`, `gol plugin update` and `golem-semver update` all skip:
they take the latest full release.

`gol plugin install semver` takes them from the latest release of
`duplicateguid/golem-semver`, so it works only once such a release is published
and `gol` can read the repository. Until then, install from a local checkout.
