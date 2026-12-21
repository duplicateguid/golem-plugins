# golem-tools

The opt-in `tools` plugin for [Golem](https://github.com/duplicateguid/golem).
It installs the external tools Golem works with at the exact versions the
toolchain manifest in [`manifest/`](manifest/README.md) pins: the ones core's
preflight requires (task, syft, grype) and the optional ones (helm, kubectl, gh,
hauler, jq, yq). It only checks docker and never installs it. Core itself never
installs anything.

The user documentation is in the golem repository, at
`docs/content/docs/plugins/tools.md`.

## Install

You need Golem 1.x, [Task](https://taskfile.dev) and Go. The install hook runs
`task build`, which compiles the binary with the Go version named in `go.mod`
(Go downloads it when `GOTOOLCHAIN` is `auto`, the default).

From a local checkout of this repository, point at this directory, not at the
repository root:

```sh
gol plugin install /path/to/golem-plugins/projects/golem-tools
```

## Usage

```bash
gol tools                      # wizard on a terminal; list + hint otherwise
gol tools install              # every installable tool, or name some: syft gh
gol tools list [--json]
gol tools doctor
```

## Layout

| Path | What it is |
| --- | --- |
| `main.go` | Entry point; calls `cmd.Execute`. |
| `cmd/` | The cobra/fang command tree. The plugin's version comes from its own embedded `version.yaml` (`ParseVersionYAML`). Every process, network and terminal interaction is a field of `app`, so tests run the real commands against fakes. |
| `manifest/` | The toolchain manifest data and the Go package that embeds and parses it. |
| `internal/status` | Reads core's `gol preflight --json` (schemaVersion 1) and joins it with the toolchain manifest. The plugin never probes a tool itself. |
| `internal/install` | Install plans, the user's aqua (found on PATH or in aqua's standard root, checked against the minimum; bootstrapped with the pinned aqua-installer v3.1.2 when absent), the gh-derived `AQUA_GITHUB_TOKEN`, the install engine, and the print-only shell setup. |
| `internal/globalcfg` | Merges the manifest into the user's aqua global config, policy and the Golem registry file, preserving comments and never downgrading. |
| `internal/profile` | The supported shells, the rc file of each and the syntax of the lines to add to it. It never writes a shell file. |
| `internal/doctor` | `gol tools doctor`'s findings: the tools core checks, plugin/core version skew, PATH. |
| `internal/wizard` | `BuildChoices`/`SelectionToPlan`, the huh form and the bubbletea progress model. |
| `internal/semver` | A port of core's range comparison, for the skew check. |
| `internal/ui`, `internal/sys` | Styling (NO_COLOR-aware) and the process/environment seams. |

## How an install works

The plugin has no root of its own. It finds the user's aqua (or installs it
into aqua's standard root), merges the selected tools into the user's aqua
global config with `internal/globalcfg` (adding only what is missing or below
core's minimum on `PATH`), and runs `aqua -c <global config> install` with
`AQUA_ROOT_DIR`, `AQUA_GLOBAL_CONFIG` and `AQUA_POLICY_CONFIG` set for that
process. Shell setup is printed, never written.

## Build and test

The plugin is a stand-alone Go module. From this directory:

```bash
task build        # bin/golem-tools
task test
task cover        # fails below 85% total coverage
task lint
task fmt:check
```

Tests are table-driven and hermetic. aqua, gh, the aqua installer and Golem are
fakes behind `sys.Runner`, and every `HOME`, XDG directory and aqua root they
write to lives in `t.TempDir()`.

To build the release assets, from the repository root:

```bash
bash .github/scripts/package-plugin.sh tools
```
