---
title: "Version conflicts"
description: "Resolve version.yaml and Chart.yaml conflicts, in CI or as a git merge driver"
icon: "merge_type"
weight: 30
---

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
