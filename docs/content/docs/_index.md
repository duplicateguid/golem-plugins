---
title: "Overview"
---

Plugins for [Golem](https://github.com/duplicateguid/golem), each with its own
version and releases.

| Plugin | What it does | Guide |
| --- | --- | --- |
| `cluster` (`gol cluster`) | Manage clusters and switch the kubectl context between them | [golem-cluster](https://github.com/duplicateguid/golem-plugins/blob/main/projects/golem-cluster/README.md) |
| `report` (`gol report`) | File bug reports, feature requests and questions with environment diagnostics | [golem-report](https://github.com/duplicateguid/golem-plugins/blob/main/projects/golem-report/README.md) |
| `semver` (`gol semver`) | Deterministic versioning from `version.yaml`, merge conflicts and release resolution | [golem-semver](semver/_index.md) |
| `stats` (`gol stats`) | Show how long builds take and how often they pass | [golem-stats](https://github.com/duplicateguid/golem-plugins/blob/main/projects/golem-stats/README.md) |
| `tools` (`gol tools`) | Install the external tools Golem works with, at the pinned versions | [golem-tools](https://github.com/duplicateguid/golem-plugins/blob/main/projects/golem-tools/README.md) |

Domain vocabulary and design decisions of `semver` are in
[Concepts](concepts.md) and [Architecture](architecture.md).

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
