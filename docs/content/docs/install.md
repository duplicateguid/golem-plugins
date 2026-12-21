---
title: "Install"
---

You need Golem 1.x, `git`, [Task](https://taskfile.dev) and Go. From the
repository root:

```sh
gol plugin install "$PWD/projects/golem-semver"   # add --force to reinstall
gol semver version
```

The other plugins install the same way, from `projects/golem-<name>`. The module
paths (`udit.ca/golem-semver`, and
`github.com/duplicateguid/golem/projects/golem-<name>` for the others) do not
resolve to this repository with `go get` or `go install`; build from source.
