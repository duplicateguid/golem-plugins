---
title: "Commands"
description: "The command tree, with repo-version, bump and update in detail"
icon: "terminal"
weight: 10
---

## Commands

```
golem-semver
├── repo-version            version computed from version.yaml
├── bump                    in-place canonical version.yaml bump
├── deconflict              version.yaml conflict resolver
├── resolve
│   ├── release             selective build / test / version / release
│   │   └── validate        validate the component manifest only
│   └── version-conflicts   version.yaml / Chart.yaml conflict resolution
│       └── merge-driver    git merge driver (hidden; run by git)
├── update                  install the newest release (never automatic)
├── version                 build version, commit and date
└── help                    flags and usage for a command
```

## `repo-version`

```sh
gol semver repo-version
gol semver repo-version --json
# {"base_version":"1.2.3","is_release":true,"major":1,"minor":2,"patch":3,"version_tag":"1.2.3"}
gol semver repo-version --file api/version.yaml --tag-prefix 'api/v' --tag
```

(`--json` output is indented; it is shown on one line here.)

| Flag | Description |
| --- | --- |
| `--file` | path to `version.yaml` (default `version.yaml`) |
| `--json` | print `version_tag`, `base_version`, `is_release`, `major`, `minor`, `patch`, plus `name` for prereleases and `build` when set |
| `--prerelease-name` | override the `name` field |
| `--tag` | create the git tag if it is absent (changes the repository; off by default) |
| `--tag-prefix` | prefix for the tag; overrides `tagPrefix`, and `''` forces a bare tag |

The composed tag is checked against git's tag-name rules on every output path.
An illegal one exits `4`; it is never silently rewritten.

## `bump`

Rewrites a `version.yaml` in place, in canonical form.

```sh
gol semver bump patch              # 1.2.3-alpha -> 1.2.4-alpha
gol semver bump patch --release    # 1.2.3-alpha -> 1.2.4
gol semver bump minor --pre beta   # 1.2.3       -> 1.3.0-beta
gol semver bump --release          # 1.2.3-alpha -> 1.2.3
gol semver bump minor --dry-run    # print, write nothing
```

| Flag | Description |
| --- | --- |
| `major` / `minor` / `patch` | increment and reset the lower numbers (optional) |
| `--pre` | set the `name` field to a valid SemVer prerelease label |
| `--release` | remove the `name` field; `--release=false` does nothing |
| `--dry-run` | print the result without writing |
| `--path` | file to rewrite (default `version.yaml`) |

A numeric bump keeps the existing `name`, `tagPrefix` and `build`. `--pre` and
`--release` are mutually exclusive. An invalid label is rejected and nothing is
written. `bump` never creates tags and never infers a bump from commit titles.

## `update`

Only for a binary installed from a release archive:

```sh
golem-semver update
```

Under Golem (`gol semver update`) it refuses: run `gol plugin update semver`.

Downloads the newest `projects/golem-semver/vX.Y.Z` release of
`duplicateguid/golem-plugins` for this platform with the GitHub CLI (`gh`),
checks its SHA-256 against `checksums.txt`, and atomically replaces the running
binary. The repository releases several plugins, so the newest release is found
from this plugin's tags, not from GitHub's "latest release". It is the only way the binary
replaces itself. It refuses a development build, a binary managed by aqua, and a
binary managed by Golem (`GOLEM_PLUGIN_DIR` is set, or it sits under a directory
whose `plugin.yaml` names `semver`), which would leave the version Golem lists
wrong.
