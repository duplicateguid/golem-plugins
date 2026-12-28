---
title: "semver"
description: "Versioning, conflict and release resolution from version.yaml"
icon: "tag"
weight: 20
---

A deterministic versioning CLI, packaged as the [Golem](https://github.com/duplicateguid/golem)
plugin `semver`. It answers these questions, giving byte-identical output for
identical input and failing closed on anything ambiguous:

| Question | Command |
| --- | --- |
| What version is this repository or component? | `gol semver repo-version` |
| How do I advance `version.yaml`? | `gol semver bump` |
| How do two conflicting `version.yaml` sides reconcile? | `gol semver deconflict`, `gol semver resolve version-conflicts` |
| Given these changed paths, what must build, test, version and release? | `gol semver resolve release` |

It hardcodes nothing about any repository: the component graph is data (a
`components.yaml` manifest), and versioning is driven by `version.yaml` and git
history. Domain vocabulary is in
[Concepts](../design/concepts.md).

## Install

You need Golem 1.x, `git`, [Task](https://taskfile.dev) and Go. The install hook
runs `task build`, which compiles the binary with the Go version named in
`go.mod` (Go downloads it when `GOTOOLCHAIN` is `auto`, the default).

From a local checkout of the repository, point at this directory, not at the
repository root:

```sh
gol plugin install /path/to/golem-plugins/projects/golem-semver
gol semver version
```

Golem copies the directory into its plugin directory and builds it there.

```sh
gol plugin install /path/to/golem-plugins/projects/golem-semver --force   # copy again and rebuild
gol plugin update semver    # rebuilds only if the checkout has a newer version
gol plugin remove semver    # asks first; --yes skips the question
```

The Go module path is `udit.ca/golem-semver`. Do not use `go install` for the
plugin: `gol` would not find it.

## Using it through `gol`

`gol semver <command> [flags]` runs the plugin's `golem-semver` binary with the
same working directory, standard streams and exit code. The binary is not put on
`PATH`. Diagnostics from Golem itself go to stderr, so `--json` output on stdout
stays clean.

- **Help.** Golem answers `--help` itself and shows only the plugin summary. Use
  `gol semver help <command>`, for example `gol semver help resolve release`.
- **`--config`.** Golem passes `--config` through to the plugin wherever it
  appears, so it always names a golem-semver config file. `gol --config <dir>
  semver ...` therefore fails: select Golem's config directory with
  `GOLEM_CONFIG_DIR`.
- **Golem's other global flags** (such as `-v`) are passed through too, and the
  plugin rejects them as unknown.
