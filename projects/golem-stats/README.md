# golem-stats

The `stats` plugin: shows how long the builds, deploys and tests of a repository
take, how often they pass, what is slowest, fails most or is flaky, and what the
security scans found.

The numbers come from the runs that `gol` saves on this machine, which it does
from version 1.5.0 on, and from the security scans that `gol validate security`
saves, which it does from version 1.17.0 on. The plugin only reads those files,
and deletes them with `--clear`. Without the plugin, `gol` still uses them to show how long a build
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
gol stats security     # the security stats alone
gol stats achievements # the achievements alone
gol stats --clear      # delete the runs and scans of this repository
```

| Flag | Default | Description |
| --- | --- | --- |
| `--all` | `false` | Cover every repository on this machine: the totals, and one line per repository with runs in the period. |
| `--days` | `30` | Cover this many days, or everything with `0`. |
| `--clear` | `false` | Delete the saved runs and security scans of this repository, or of all repositories with `--all`. This cannot be undone. |

`gol stats` is short for `gol stats show`, and `gol stats show --help` lists the
flags.

`gol stats` prints everything, in this order: the totals, the latest runs, the
work that is slowest, fails most or is flaky, then **Security**, **Reliability
and time** and every **achievement**. With `--all` the chart and the lists give
way to one line per repository.

```text
acme/shop  last 30 days, arrows against the 30 days before

44                  90% ↑ 2 pts         1m 09s ↓ 16%        50m 33s
runs                passed              typical build       spent running

gol build, latest 40
▇ ▇ ▇ █ █ █ ▇ ▇ ▇ ▇ █ █ ▇ ▇ ▇ ▇ █ █ █ ▇ ▇ ▇ █ █ █ ▇ ▇ ▇ ▇ █ █ ▇ ▇ ▇ ▇ █ █ █ ▇ ▇
█ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █ █
                ✗               ✗               ✗               ✗
longest 1m 12s

Slowest                             Fails most                          Flaky
web image                 34.5s     web image                 4 times   web image                 4 times
api image                 27.6s

Security
Open findings     1 high, 1 medium
Over scans        ▅█▅  from 2 to 2 open in 3 scans
Fixable           2 of 2 (100%)
New and fixed     1 new, 1 fixed in the period
Time to fix       median critical 18.0 days (1 fixed)
Oldest open       GO-2026-2 high golang.org/x/text in web image, first seen 20d ago
Worst packages
  golang.org/x/text                     1 high
  openssl                               1 medium
Most vulnerable
  web image                             1 high, 1 medium
SBOM packages
  web image                             300, first 420
Last scan         2d ago, database 1d old at that scan, 3 scans in the period
Scan coverage     1 of 2 images built have a scan (50%), missing api
With symbols      1 of 1 targets (100%)

Reliability and time
Flaky             failed, then passed on the same commit: 4 times
Time lost         4m 37s in failed runs
Recovery          typically 15h 59m from a failure to the next pass (4 times)
Stopped           no run was stopped
Trend             typical build 1m 09s (was 1m 22s), 90% passed (was 88%), over 30 days
Deploys           4, 0.9 a week, typically 15h 58m after a build
Runs by hour          █       ▇       █     0-23h, most at 04:00
Runs by weekday   ▆▆▆▆▆█▆  Mon-Sun, most on Saturday
Step share        of a typical passing run
  Build container images            70%     48.3s  1.3 at once
By gol version    typical passing run
  1.17.0             1m 09s  36 runs

Achievements  3 of 22 earned
  ≡ Ten in a row           ten passing runs without a failure    ━━━━━━━━━━━───  best 8
  ↯ Quick fix              back to passing within 2 minutes      ──────────────  fastest 15h 59m
✓ ☼ Early bird             a run between 4am and 6am             ━━━━━━━━━━━━━━
...
```

`--all` has a `Crit/High` column once there is a scan:

```text
Repository   Runs  Passed  Crit/High     Spent  Last run    Typical
acme/shop      44  90%        0/1   50m 33s  16h ago     build 1m 09s
acme/other      1  100%        0/2     10.0s  1h ago      build 10.0s
```

### What the numbers mean

Runs:

- **Passed** leaves out runs that were stopped with Ctrl+C.
- **Typical** is the median time of the passing runs of the command that ran
  most often.
- **Arrows** beside passed and typical compare the period with the same number
  of days before it: the pass rate in points, the typical time in percent. Green
  is better, red is worse. There are none with `--days 0`, when either period has
  no runs, or when nothing changed.
- **Slowest** is the median time of each project, image and chart when it
  passes.
- **Flaky** counts how often a project, image, chart or step failed and then
  passed on the same commit. A CI run that passed on a later attempt is counted
  apart. On a narrow terminal the list is below the others.

Security, from what the latest scan of each target found, unless the period is
named:

- **Open findings** are counted by severity, and **Over scans** draws how many
  were open after each scan of the period.
- **Fixable** is the open findings that have a fix, and their share.
- **New and fixed** are the findings that appeared and disappeared in the period.
- **Time to fix** is the median time from the first scan with a finding to the
  first scan of the same target without it, for those fixed in the period.
- **Oldest open** is the open finding that was first seen longest ago.
- **Worst packages** and **Most vulnerable** are the packages and targets with
  the most open findings, the first five of each.
- **SBOM packages** is the number of packages of a target, now and in its first
  scan.
- **Last scan** tells how long ago it was, how old the vulnerability database was
  then, and how many scans the period has.
- **Scan coverage** is the images built in the period that have a scan from it.
  It is not available when the runs name no images, as CI runs do not.
- **With symbols** is the share of targets that were scanned from the scan SBOM.

New and fixed, time to fix, oldest open and worst packages need the single
findings. When the scans keep none, they are reported as not available.

Reliability and time, from the runs of the period:

- **Time lost** is the time of the runs that failed.
- **Recovery** is the median time from a failed run to the next pass of the same
  command.
- **Stopped** is the share of runs that were stopped, and how long they typically
  ran before that.
- **Trend** is the typical time and pass rate of the period and, in brackets, of
  the period before.
- **Deploys** counts passing deploys, per week, and the median time from the last
  passing build to a deploy.
- **Runs by hour** and **by weekday** are when runs start, in local time.
- **Step share** is the part of a typical passing run that each step takes, with
  how many items it works on at once.
- **By gol version** is the typical time of the main command per `gol` version.

Step share and by gol version are left out with `--all`, since the runs of
different repositories cannot be compared.

**Achievements** look at everything that was saved, whatever `--days` says. Each
shows the tier it reached and, with a bar, how far it has come towards the next
one. Each has a symbol of its own, in the colour of its tier or muted before it
is earned, and a `✓` marks an earned one. Those about single findings are left out when no scan keeps
findings, and Polyglot is only there with `--all`.

### `gol stats security`

Prints the **Security** section of `gol stats` by itself, with the numbers
described above.

```bash
gol stats security           # this repository, last 30 days
gol stats security --all     # every repository on this machine
gol stats security --days 7  # the last week
```

| Flag | Default | Description |
| --- | --- | --- |
| `--all` | `false` | Cover every repository on this machine. Targets are named with their repository. |
| `--days` | `30` | Cover this many days, or everything with `0`. |

### `gol stats achievements`

Prints every achievement as `gol stats` does, by itself.

```bash
gol stats achievements        # this repository
gol stats achievements --all  # every repository on this machine
```

| Flag | Default | Description |
| --- | --- | --- |
| `--all` | `false` | Cover every repository on this machine: each achievement is the best that one repository has, and Polyglot is added. |
| `--days` | `30` | Accepted as `gol stats` has it, but it changes nothing: achievements look at everything that was saved. A negative number is still a usage error. |

### `gol stats ci`

Keeps how long the GitHub Actions runs of a repository and their jobs took, and
draws the history as an SVG for the README. It also keeps what the security scans
of those runs found. Golem's `golem-stats.yaml` reusable workflow runs it, so you
only need it yourself for a workflow of your own.

```bash
gol stats ci --dir stats < runs.json   # add runs, draw the card again
gol stats ci --dir stats --scans scans --golem-file .golem.yaml < runs.json
gol stats ci --dir stats --detail summary --card full < runs.json
gol stats ci --dir stats --list        # id and attempt of the saved runs
```

| Flag | Default | Description |
| --- | --- | --- |
| `--dir` | | Directory that holds the files. Required. |
| `--scans` | | Directory with the scan records of this run, as `gol validate security --record-dir` saves them. They are added to `scans.jsonl`. |
| `--golem-file` | | Copy of the repository's `.golem.yaml`, which sets `stats.ci.detail` and `stats.ci.card`. |
| `--detail` | `full` | What `scans.jsonl` keeps: `full` or `summary`. It wins over `--golem-file`. Anything else is a usage error, and nothing is written. |
| `--card` | `summary` | What `stats.svg` draws: `summary` or `full`. It wins over `--golem-file`. Anything else is a usage error, and nothing is written. |
| `--list` | `false` | Print the id and attempt of the saved runs, and change nothing. |

It reads the runs from standard input, one JSON object after the other:

```json
{"id": 1, "attempt": 1, "event": "push", "commit": "<sha>", "jobs": []}
```

`jobs` holds what `GET /repos/{owner}/{repo}/actions/runs/{id}/jobs` returns for
each job: `name`, `conclusion`, `started_at` and `completed_at`. Jobs that were
skipped or have not ended are left out. A run that was saved before is replaced,
so a rerun counts once. `GITHUB_REPOSITORY` and `GITHUB_SERVER_URL`, which GitHub
Actions sets, name the repository.

#### What `scans.jsonl` and the card hold

```yaml
# .golem.yaml
stats:
  ci:
    detail: full  # what scans.jsonl keeps: full (default) or summary
    card: summary # what stats.svg draws: summary (default) or full
```

| `detail` | Kept in `scans.jsonl` for each scan |
| --- | --- |
| `full` (default) | Per target: its name, kind and how it was scanned, the number of packages, the findings by severity, how many have a fix, and every finding: its id, severity, package, versions and package type. |
| `summary` | The same without the list of findings, which makes a smaller file. |

| `card` | What `stats.svg` draws |
| --- | --- |
| `summary` (default) | The builds of the last 30 days, the latest 40 runs, the three jobs that are slowest and that fail most, and every achievement as its badge with its name and the tier or progress. With scans, a security row too: the open findings by severity (negligible and unknown together as `other`), how many have a fix and the age of the last scan. |
| `full` | The same, with five jobs in each list and the sections of `gol stats`: every security stat (with scans), the reliability and time stats, and each achievement with what it is for and how far it has come. With `detail: summary`, the security stats that need the list of findings are left out. |

Without scans the card has no security row, section or achievements. The
achievements rate every saved run, and the other numbers the last 30 days. CI
runs name no images, so the scan coverage is shown as not available. Times of day
are those of the machine that draws the card, which is UTC on GitHub's runners.

`gol` checks `.golem.yaml` strictly, so a file with a `stats` key needs `gol`
1.18.0 or newer.

- Each key is read on its own. It has its default when nothing sets it: no flag,
  and no `--golem-file`, no such file or no key in it.
- A value that is not allowed in the file gives its key the default, and the
  other key keeps its value. A file that cannot be read or is not valid YAML
  gives both keys their defaults. Both cases print a warning.
- Every save applies `detail` to the whole file, with or without `--scans`. At
  `summary` it also removes the list of findings from the records that are
  already there.
- `scans.jsonl` is written again from the fields this version of the plugin
  knows. A field that a newer `gol` added, and a line with another `schema` or
  that cannot be read, is not kept at either level.
- A record of `--scans` gets `source` `ci`, the repository, and the run id and
  attempt from `GITHUB_RUN_ID` and `GITHUB_RUN_ATTEMPT`. A rerun replaces what
  was saved of its run. A record that names another repository is left out.

| File in `--dir` | What it is |
| --- | --- |
| `runs.jsonl` | The latest 2000 runs, in the format of [the files](#the-files) with `source` `ci` and the extra fields `id`, `attempt` and `trigger` (`main` or `pr`). The steps of a run are its jobs. |
| `scans.jsonl` | The latest 500 security scans, at the `detail` above. It is only there once a scan was saved. |
| `stats.svg` | The card, as `card` above describes, with Golem's logo in the corner. It is drawn from `runs.jsonl` and `scans.jsonl`, and follows the light or dark mode of the viewer. |

### Exit codes

`0` success, `1` failure, `2` usage error (unknown flag, an argument, a negative
`--days`, no `--dir`), `3` unknown subcommand when the binary is run directly.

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
| `internal/stats/glyphs.go` | The icon and the terminal symbol of each achievement; see [ATTRIBUTIONS.md](ATTRIBUTIONS.md). |
| `internal/palette` | The colours of Golem's own output. |
| `internal/ident` | The host CLI's names. |

## Build and test

From the repository root:

```bash
task -t projects/golem-stats/Taskfile.yml build   # plain go build, into bin/
task -t projects/golem-stats/Taskfile.yml cover   # tests, failing below 85%
task -t projects/golem-stats/Taskfile.yml lint
task -t projects/golem-stats/Taskfile.yml badges  # draws every badge into artifacts/badges.svg
```

`build` is also the plugin's install and update hook. Tests are hermetic: each
uses its own config directory and repository.
