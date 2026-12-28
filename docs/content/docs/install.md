---
title: "Install"
description: "Install a plugin from a local checkout of the repository"
icon: "download"
weight: 10
---

You need Golem 1.x, `git`, [Task](https://taskfile.dev) and Go. From the
repository root:

```sh
gol plugin install "$PWD/projects/golem-semver"   # add --force to reinstall
gol semver version
```

The other plugins install the same way, from `projects/golem-<name>`. Their Go
module paths are `udit.ca/golem-<name>`. Do not use `go install` for a plugin:
`gol` would not find it.
