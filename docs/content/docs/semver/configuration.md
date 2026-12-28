---
title: "Configuration and exit codes"
description: "The golem-semver config file, exit codes and development notes"
icon: "settings"
weight: 50
---

## Configuration

`golem-semver` loads an optional `golem-semver.yaml` from the working directory,
then `$HOME/.config/golem-semver/`, or the file named by `--config`, and binds
`GOLEM_SEMVER_*` environment variables. No command currently reads a setting
from either, so there are no keys to set; a config file that cannot be parsed is
still an error (exit `2`).

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | success (including a conservative full build) |
| `2` | usage or input error |
| `3` | component manifest load or validation failure |
| `4` | runtime failure (git, I/O, encoding, parsing, resolution, invalid tag) |
| `5` | `version.yaml` conflict unresolvable; resolve it by hand |

`deconflict` (`0`/`1`) and `--mode chart` (`0`/`2`/`1`) use the narrower
contracts above. Golem passes these codes through.

## Development

This directory is the Go module: `cmd/` holds the command tree and `internal/`
the engine. `task build` here compiles `bin/golem-semver`, stamped with the
version in `version.yaml`; it is also the plugin's install and update hook.

The version is recorded in both `version.yaml` and `plugin.yaml`; a test keeps
them equal. Tests, lint, packaging and releases are run from the repository root,
described in the
[repository README](https://github.com/duplicateguid/golem-plugins#readme).
