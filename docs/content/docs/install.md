---
title: "Install"
---

You need Golem 1.x, `git`, [Task](https://taskfile.dev) and Go. From the
repository root:

```sh
gol plugin install "$PWD/projects/golem-semver"   # add --force to reinstall
gol semver version
```

The module path `udit.ca/golem-semver` does not resolve with `go get` or
`go install`; build from source.
