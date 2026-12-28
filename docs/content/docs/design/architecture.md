---
title: "Architecture"
description: "The packages of golem-semver and its deliberate design choices"
icon: "account_tree"
weight: 20
---

## Architecture

Paths below are relative to `projects/golem-semver/`.

```mermaid
flowchart TD
    CLI["cmd/: cobra tree, exit codes"]
    CLI --> RV[internal/repoversion]
    CLI --> CF[internal/conflict]
    CLI --> IN[internal/input]
    CLI --> MF[internal/manifest]
    CLI --> RES[internal/resolver]
    CLI --> SU[internal/selfupdate]

    RV --> VER[internal/version]
    CF --> VER
    RES --> MF
    RES --> RV
    RES --> CT[internal/contract]
    IN --> SV[internal/semver]
    SU --> SV
    SV --> META[internal/semvermeta]
    VER --> META
```

| Package | Responsibility |
| --- | --- |
| `cmd/` | Cobra command tree, exit-code mapping, build info |
| `internal/version` | `version.yaml` parse and format, SemVer arithmetic |
| `internal/semvermeta` | SemVer 2.0.0 build-metadata parsing and validation |
| `internal/conflict` | Conflict resolution and advisory, including chart mode |
| `internal/repoversion` | `repo-version` computation |
| `internal/manifest` | Component graph loader, validator and glob matcher |
| `internal/input` | Changed paths, git diff, evidence and version-advance decisions |
| `internal/resolver` | Propagation and validation |
| `internal/semver` | Dependency-free SemVer parse and compare |
| `internal/contract` | The stable JSON output shape |
| `internal/selfupdate` | `update`: installs the release archive after verifying `checksums.txt` |

## Deliberate choices

- **`repo-version` does not tag by default.** `--tag` opts in, so computing a
  version never changes the checkout.
- **The merge driver is rebase-only.** Resolving during a merge could silently
  discard a version decision, so it fails closed instead.
- **Advisories never bump.** A pull request title is not reliable enough to act
  on, only to warn about.
- **`update` is never automatic.** A background update would overwrite a binary
  whose version something else pinned. For the same reason it refuses a binary
  Golem or aqua manages.
- **The plugin builds with plain `go build`.** Golem needs this tool to compute
  versions, so building it through Golem would be circular.
