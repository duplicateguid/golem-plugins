# golem-stats

The `stats` plugin: shows how long the builds, deploys and tests of a repository
take, how often they pass, and what is slowest or fails most.

The numbers come from the runs that `gol` saves on this machine, which it does
from version 1.5.0 on. The plugin only reads those files, and deletes them with
`--clear`. Without the plugin, `gol` still uses them to show how long a build
has left.

## Install

```bash
gol plugin install stats
```

From the root of a local checkout of `duplicateguid/golem-plugins`, with
[Task](https://taskfile.dev) and Go:

```bash
gol plugin install "$PWD/projects/golem-stats"   # add --force to reinstall
```

## Usage

```bash
gol stats              # this repository, last 30 days
gol stats --all        # every repository on this machine
gol stats --days 7     # the last week
gol stats --days 0     # everything that was saved
gol stats --clear      # delete the runs of this repository
```

| Flag | Default | Description |
| --- | --- | --- |
| `--all` | `false` | Cover every repository on this machine: the totals, and one line per repository. |
| `--days` | `30` | Cover this many days, or everything with `0`. |
| `--clear` | `false` | Delete the saved runs of this repository, or of all repositories with `--all`. This cannot be undone. |

`gol stats` is short for `gol stats show`, and `gol stats show --help` lists the
flags.

```text
acme/shop  last 30 days

148                 87%                 1m 09s              2h 49m
runs                passed              typical build       spent running

gol build, latest 40
█ ▇ ▅ █ ▆ ▆ ▆ ▇ ▅ █ ▆ █ █ ▄ ▅ █ ▇ ▅ ▆ ▇ ▅ ▇ ▆ █ █ █ ▆ ▅ ▆ ▄ ▆ █ ▇ ▇ ▇ ▅ ▆ ▆ ▆ ▆
█ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █
                      ✗ ✗     ✗         ✗           ✗                 ✗
longest 1m 16s

Slowest                                 Fails most
web image                 35.5s         web image                 19 times
api project               25.6s
```

### What the numbers mean

- **Passed** leaves out runs that were stopped with Ctrl+C.
- **Typical** is the median time of the passing runs of the command that ran
  most often.
- **Slowest** is the median time of each project, image and chart when it
  passes.
- **Achievements** look at everything that was saved, whatever `--days` says.

### Exit codes

`0` success, `1` failure, `2` usage error (unknown flag, an argument, a negative
`--days`), `3` unknown subcommand when the binary is run directly.

## The files

`gol` writes one JSON-lines file per repository in `stats/` below its config
directory, `$GOLEM_CONFIG_DIR`, which the host sets when it runs a plugin.
`--config <dir>` overrides it wherever it appears on the command line. The
format is described in the Golem docs, under
[Stats Files](https://github.com/duplicateguid/golem/blob/main/docs/content/docs/configuration/stats-files.md).

`internal/stats/testdata/runs-v1.jsonl` is a copy of the sample file in the
golem repository. A test there checks that `gol` writes it, and a test here that
the plugin reads all of it. Copy it again when the format gets a new field.

Set `save-stats: false` in Golem's `config.yaml` to stop saving runs.

## Layout

| Path | What it is |
| --- | --- |
| `main.go` | Entry point; calls `cmd.Execute`. |
| `cmd/` | The cobra/fang command tree and the report it draws. |
| `internal/stats` | Reads the files, names the repository, adds up the runs. |
| `internal/palette` | The colours of Golem's own output. |
| `internal/ident` | The host CLI's names. |

## Build and test

From the repository root:

```bash
task -t projects/golem-stats/Taskfile.yml build   # plain go build, into bin/
task -t projects/golem-stats/Taskfile.yml cover   # tests, failing below 85%
task -t projects/golem-stats/Taskfile.yml lint
```

`build` is also the plugin's install and update hook. Tests are hermetic: each
uses its own config directory and repository.
