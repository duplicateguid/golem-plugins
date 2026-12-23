# golem-semver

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
[CONTEXT.md](https://github.com/duplicateguid/golem-plugins/blob/main/CONTEXT.md).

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

The Go module path is `udit.ca/golem-semver`. It does not resolve with `go get`
or `go install`; build from source as above.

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

## `version.yaml`

```yaml
major: 1          # required
minor: 2          # required
patch: 3          # required
name: alpha       # optional: makes it a prerelease
build: rc.1       # optional: SemVer build metadata
tagPrefix: api/v  # optional: namespaces the git tag
```

- **Release** (no `name`): the version tag is `<major>.<minor>.<patch>`.
- **Prerelease** (`name` set, or `--prerelease-name`):
  `<major>.<minor>.<patch>-<name>.<gitHeight>.h<shortSHA>`, where `gitHeight` is
  `git rev-list --first-parent --count HEAD`.
- `build` adds a `+<build>` suffix made of dot-separated `[0-9A-Za-z-]+`
  identifiers. It does not affect release status or precedence, so changing only
  `build` is not a version advance.
- `tagPrefix` is prepended to the version tag, so components in one repository
  get distinct tags (`api/v1.2.3`). It never affects the base version.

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

## `deconflict`

Resolves a `version.yaml` conflict with SemVer arithmetic, for CI.

```sh
gol semver deconflict --ours ours.yaml --theirs theirs.yaml \
  --title "$PR_TITLE" --out version.yaml --advisory-out advisory.txt

gol semver deconflict --path version.yaml   # read index stages :2: and :3:
```

| Flag | Description |
| --- | --- |
| `--ours` | base side (`git show :2:version.yaml`) |
| `--theirs` | pull request side (`git show :3:version.yaml`) |
| `--title` | pull request title, used only for the breaking-change advisory |
| `--out` | output file (default stdout, or the `--path` file) |
| `--advisory-out` | also write the advisory here |
| `--path` | resolve a conflicted path in place; not with `--ours`/`--theirs` |

It exits `0` on success and `1` on any bad input, so a caller can fail closed.

## `resolve version-conflicts`

The same resolution, with its own exit codes and a git merge driver. With no
flags it prints help.

```sh
gol semver resolve version-conflicts \
  --ours ours.yaml --theirs theirs.yaml --title "$PR_TITLE" --out version.yaml
```

The result is an asymmetric function of the two sides (swapping them can change
it), keyed on whether `--theirs` still has a `name`:

- **The pull request keeps its prerelease label:** if the base is also a
  prerelease, the base numbers are kept; if the base is a release, the label is
  applied to the next patch above it.
- **The pull request drops the label:** its own number is used, never below the
  base. No major or minor bump is invented.

`build` is taken from `--theirs` if set, otherwise from `--ours`. The advisory
only warns that a breaking change looks unversioned.

### Charts (`--mode chart`)

```sh
gol semver resolve version-conflicts --mode chart \
  --ours ours.yaml --theirs theirs.yaml --out helm-charts/app/Chart.yaml
```

The base document is kept byte for byte; only the top-level `version:` and
`appVersion:` lines are resolved.

| Exit | Meaning |
| --- | --- |
| `0` | resolved |
| `2` | impure: other fields conflict, or a differing `appVersion` is not SemVer; nothing is written |
| `1` | the chart's `version:` is missing or unparseable |

### Git merge driver

```sh
gol semver resolve version-conflicts --install            # this repository
gol semver resolve version-conflicts --install --global   # your user
```

This sets the git config and attributes below. A local install writes
`.git/info/attributes`, never a tracked `.gitattributes`.

```
merge.golem-semver-version.name    golem-semver deterministic version.yaml resolver
merge.golem-semver-version.driver  sh -c '<script>' '/path/to/golem-semver' %O %A %B %P
```

```gitattributes
version.yaml merge=golem-semver-version
helm-charts/*/Chart.yaml merge=golem-semver-version
```

A repository that keeps its charts elsewhere names the directory in
`.golem.yaml` (`dirs.helm-charts`), and a local install registers that directory
instead. Run `--install` again if it changes. A `--global` install always uses
`helm-charts`, so run a local one too in such a repository.

The driver names, by absolute path, the binary that ran `--install`, so it needs
neither `gol` nor the binary on `PATH`. **Run `--install` again if the binary
moves** (for example after changing Golem's config directory). The script first
checks that the binary still starts; if it does not (removed, not executable,
wrong platform, or a config file in the working tree that does not parse), it
writes git's conflict markers itself, so neither side is lost. Git needs `sh`,
which Git for Windows includes.

The driver resolves only during a rebase, and leaves git's normal conflict
markers when it cannot resolve safely.

To remove it, delete the two attribute lines and run
`git config --remove-section merge.golem-semver-version` (add `--global` for a
user install).

## `resolve release`

Maps changed paths onto a component graph and reports what must **build**,
**test**, **version** and **release**. It builds and publishes nothing; CI should
consume its JSON and not work out the graph again.

```sh
printf '%s\n' app/main.go |
  gol semver resolve release --manifest components.yaml --changed-paths-file -

gol semver resolve release --base "$BASE_SHA" --head "$HEAD_SHA"

gol semver resolve release validate --manifest components.yaml
```

| Flag | Description |
| --- | --- |
| `--manifest` | component manifest (default `components.yaml`) |
| `--changed-paths-file` | newline-separated changed paths; `-` reads stdin |
| `--base`, `--head` | git range (merge-base diff, renames not detected), instead of the file |
| `--evidence` | `<key>=<bool>` for a gated edge; repeatable |
| `--version-evidence` | `<id>=<old>,<new>` version change; only with `--changed-paths-file` |

### Component manifest

```yaml
schemaVersion: 1
docsPaths: ["docs/**"]        # changes here release nothing
globalPaths: ["go.work"]      # changes here force a full build
components:
  - id: lib
    kind: component           # or aggregate
    paths: ["lib/**"]
    versionSource: lib/version.yaml
  - id: app
    kind: component
    paths: ["app/**"]
    testOnlyPaths: ["app/testdata/**"]
    versionSource: app/version.yaml
    tagPrefix: app/v
    publishable: true
edges:
  - from: lib
    to: app
    modes: [build, test, version]
    gatedBy: [apiChanged]     # optional evidence keys
```

A component may also set `buildable`, `versionSourceIsContent` and
`compatibility`. Unknown fields are errors. A version source has either a
`version:` value (as in `Chart.yaml`) or `major`, `minor` and `patch`.

### Output (`schemaVersion` 1)

```json
{
  "schemaVersion": 1,
  "base": "<rev>", "head": "<rev>",
  "changedPaths": [],
  "build": [], "test": [],
  "version": [], "versionChanged": [], "release": [],
  "fullBuild": false, "fullBuildReason": "",
  "validation": { "missingBumps": [], "unjustifiedBumps": [] },
  "reasons": { "components": {}, "paths": {} },
  "versions": {
    "app": { "version": "0.3.2", "previousVersion": "0.3.1", "tag": "app/v0.3.2", "isRelease": true }
  }
}
```

Arrays are sorted and de-duplicated, and empty collections are `[]` or `{}`,
never `null`. An unknown or global path forces the full build and test set with
`fullBuild: true`. A component is in `versionChanged` only when its version
source advances to a strictly greater SemVer. `versions` has one entry for each
such component; `isRelease` marks the tags to create now. An invalid
`tagPrefix` exits `3` and prints no JSON.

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
