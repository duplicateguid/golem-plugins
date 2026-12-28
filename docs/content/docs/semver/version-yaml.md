---
title: "version.yaml"
description: "The fields of version.yaml and the version tag they produce"
icon: "description"
weight: 20
---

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
