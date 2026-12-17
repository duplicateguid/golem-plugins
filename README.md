# golem-plugins

Plugins for [Golem](https://github.com/duplicateguid/golem), each with its own
version and releases.

| Plugin | What it does | Guide |
| --- | --- | --- |
| `semver` (`gol semver`) | Deterministic versioning from `version.yaml`, merge conflicts and release resolution | [golem-semver](projects/golem-semver/README.md) |

Domain vocabulary and design decisions of `semver` are in
[CONTEXT.md](CONTEXT.md).

## Layout

This is a Golem workspace with one project per plugin.

```
taskfile.yml                  workspace tasks
golem-plugins.yaml            the plugins listed for gol, and their tag pattern
.github/workflows/            per-plugin CI and releases
.github/scripts/              plugin packaging, retired-name guard
projects/golem-<name>/        one plugin and its Go module
  plugin.yaml                 plugin manifest
  Taskfile.yml                build (the plugin's install hook), test, lint
  version.yaml                the plugin's version, the only version file for it
```

`golem-plugins.yaml` holds each plugin's name, path, description and tag
pattern, never a version. A test keeps it in step with the plugin directories.
`gol build plugin <name>` updates the plugin's entry.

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
task build               # plain go build, into projects/golem-<name>/bin/
gol build plugin semver  # packaged plugin, into artifacts/projects/golem-semver/
```

`task` (or `task build-projects`) runs the second. It needs no container image.
Golem's preflight warns if a tool it resolves versions with is missing; this
build reads `version.yaml` itself and does not use it.

Neither goes through `gol build go`: Golem needs `semver` to compute versions, so
building it that way would be circular.

## Development

`build`, `test`, `lint`, `cover`, `fmt` and `package` run for every plugin, or
for one with `PLUGIN=<name>`.

| Task | What it does |
| --- | --- |
| `task test` | unit tests |
| `task cover` | tests, failing below 85% total coverage |
| `task lint` | golangci-lint |
| `task fmt` / `task fmt:check` | apply or verify gofmt and goimports |
| `task package` | plugin release assets, into `artifacts/release/` |
| `task guard` | check for retired names |
| `task check` | `fmt:check`, `lint`, `cover`, `guard` |

CI runs `test`, `lint` and a linux/amd64 `package` for each plugin whose
directory changed, and for all of them when another file changed.

Some `gol` commands report that golem-managed files "have not been generated".
Those are Golem's workflows, a docs site and scanner settings, which this
repository deliberately does not carry.

## Releases

Each plugin is released on its own, as one GitHub release tagged
`projects/golem-<name>/v<version>`. The tag prefix is the one Go needs for a
module in a subdirectory.

`.github/workflows/release.yaml` releases a plugin when its `version.yaml`
changes on `main`, or when run by hand on `main` with the plugin's name; it
refuses any other ref. A version whose tag exists is left alone. The release
notes start at that plugin's previous tag. To release, raise `version.yaml` (and the `version` in
`plugin.yaml`, which the packager checks) and merge. A release holds, for linux,
darwin and windows on amd64 and arm64:

| Asset | Used by |
| --- | --- |
| `golem-plugin-<name>-<os>-<arch>.tar.gz` | `gol plugin install` and `gol plugin update` |
| `golem-plugins.yaml` | `gol`, for the release's version and supported Golem versions |

and, for `semver` only:

| Asset | Used by |
| --- | --- |
| `golem-semver_<version>_<os>_<arch>.tar.gz` (`.zip` on windows) | `golem-semver update` (standalone binary) |
| `checksums.txt`, `.sig`, `.pem` | SHA-256 of every archive above, with a keyless cosign signature |

The plugin archive holds `plugin.yaml` (marked `prebuilt: true`, so installing it
runs no build and needs neither Go nor Task), the binary under `bin/`,
`README.md` and `Taskfile.yml`. `gol` checks it against the digest GitHub
publishes for the asset. `task package` builds the same assets locally.

`gol plugin install semver` takes the newest `projects/golem-semver/v*` release
of `duplicateguid/golem-plugins`, so it works only once such a release is
published and `gol` can read the repository. Until then, install from a local
checkout.
