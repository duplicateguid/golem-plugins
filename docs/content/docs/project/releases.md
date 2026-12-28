---
title: "Releases"
description: "How each plugin is released, and what a release holds"
icon: "new_releases"
weight: 20
---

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
`README.md`, `Taskfile.yml` and, when the plugin has one, `ATTRIBUTIONS.md`. `gol`
checks it against the digest GitHub publishes for the asset. `task package` builds
the same assets locally.

`gol plugin install semver` takes the newest `projects/golem-semver/v*` release
of `duplicateguid/golem-plugins`, so it works only once such a release is
published and `gol` can read the repository. Until then, install from a local
checkout.
