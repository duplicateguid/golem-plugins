---
title: "Release resolution"
description: "The component manifest, flags and JSON output of resolve release"
icon: "rocket_launch"
weight: 40
---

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

## Component manifest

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

## Output (`schemaVersion` 1)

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
