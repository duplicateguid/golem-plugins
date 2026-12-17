# golem-plugins

This is the vocabulary and design of `golem-semver`, one of the plugins in
`golem-plugins`. It is a deterministic versioning CLI, shipped as the Golem
plugin `semver`. CI and `git` consume its output as authoritative.

The guiding property is **determinism**: identical inputs must produce
byte-identical output, and anything ambiguous must **fail closed** rather than
guess. The design decisions below follow from that.

## Language

### Packaging

**Plugin**:
`semver`, the Golem plugin described by `projects/golem-semver/plugin.yaml`. Users run it as
`gol semver <command>`.
_Avoid_: Extension, subcommand (a command of the binary).

**Binary**:
`golem-semver`, built into the plugin's `bin/`. It is not on `PATH`, so anything
that calls it later (the merge driver) records its absolute path.

### Versioning

**Version source**:
The file a component's version is read from: `version.yaml` for repositories and
Go projects, `Chart.yaml` for Helm charts.
_Avoid_: Version file (ambiguous with the tracked artifact), manifest (different concept).

**Version tag**:
The computed SemVer string, such as `1.2.3` or `1.2.3-alpha.47.hab12cd3`. What
`repo-version` prints.
_Avoid_: Git tag (a git ref, only created with `--tag`), release name.

**Base version**:
The `major.minor.patch` triple from the version source, before prerelease or
build suffixes.

**Prerelease**:
A version whose source sets `name:`. Rendered as
`<base>-<name>.<gitHeight>.h<shortSHA>` and reported as `is_release = false`.
_Avoid_: Pre-release (spelling), snapshot, dev build.

**Build metadata**:
The optional `build:` field, rendered as a SemVer 2.0.0 `+<build>` suffix. It is
parallel to `name:`, never affects release status, and is **ignored for
precedence**: a change to `build:` alone is not a version advance.

**Git height**:
`git rev-list --first-parent --count HEAD`. The monotonic commit count that
orders prerelease versions.

**Version advance**:
A version source change where the new version is a **strictly greater** SemVer
than the old. Only an advance puts a component into `versionChanged`.
_Avoid_: Version bump (the human act of editing the file), version change (weaker: includes non-advances).

### Resolution

**Component**:
A typed, independently versionable unit declared in the component manifest. Owns
paths, dependencies and optionally a version source.
_Avoid_: Project, module, service.

**Component manifest**:
The `components.yaml` file describing the component dependency graph, the input
to `resolve release`. The graph is **data**, never code.
_Avoid_: Config, components file.

**Changed paths**:
The repository-relative paths a resolution is computed from, given explicitly
(`--changed-paths-file`) or derived from a git range (`--base`/`--head`,
three-dot merge-base diff, `--no-renames`).

**Path class**:
The classification a changed path receives: which component it maps to, or
whether it is repository-global or unknown.

**Propagation**:
Walking the graph from directly affected components to those that transitively
need rebuilding, retesting or re-releasing.

**Full build**:
The conservative fallback. Any unknown or repository-global changed path forces
the complete build and test set with `fullBuild = true` and a
`fullBuildReason`. This is fail-closed behaviour, not an error.

**Evidence**:
Caller-supplied facts that control gated graph edges (`--evidence key=true`) or
supply before and after versions (`--version-evidence id=1.2.0,1.2.1`). Missing
evidence fails closed.

**Resolution contract**:
The `schemaVersion: 1` JSON document emitted by `resolve release`. **CI must
consume it, never re-derive the graph in workflow YAML.**

### Conflict resolution

**Ours / theirs**:
The two conflicting sides of a version source. `--ours` is the base branch
(`git show :2:`), `--theirs` the pull request (`git show :3:`), matching git's
vocabulary.

**Merge driver**:
The hidden `resolve version-conflicts merge-driver` subcommand that git invokes
through `merge.golem-semver-version.*` config, by the binary's absolute path.
**Rebase-only**; outside a rebase, or when the binary cannot start, it fails
closed to git's conflict markers.

**Install**:
Registering the merge driver: git config plus attribute lines in the clone-local
`.git/info/attributes` (or the user attributes file with `--global`). Opt-in,
and it never creates or modifies a tracked `.gitattributes`. Run again if the
binary moves.

**Chart mode**:
`--mode chart`. Surgical resolution of a first-party `Chart.yaml`: the base
document is preserved and only the top-level `version:` and `appVersion:`
scalars are replaced.

**Impure conflict**:
A chart conflict touching fields other than `version:`/`appVersion:`. Exits `2`,
writes nothing, and defers to a person.

**Advisory**:
A breaking-change warning derived from the pull request title alone. It only
warns; it never bumps major or minor.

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
