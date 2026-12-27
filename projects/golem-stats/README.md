# golem-stats

The `stats` plugin: shows how long the builds, deploys and tests of a repository
take, how often they pass, what is slowest, fails most or is flaky, and what the
security scans found.

The numbers come from the runs that `gol` saves on this machine, which it does
from version 1.5.0 on, and from the security scans that `gol validate security`
saves, which it does from version 1.18.0 on. The plugin only reads those files,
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
gol stats --json       # everything as JSON, for other programs
gol stats --clear      # delete the runs and scans of this repository
```

| Flag | Default | Description |
| --- | --- | --- |
| `--all` | `false` | Cover every repository on this machine: the totals, and one line per repository with runs in the period. |
| `--days` | `30` | Cover this many days, or everything with `0`. |
| `--clear` | `false` | Delete the saved runs and security scans of this repository, or of all repositories with `--all`. This cannot be undone. |
| `--json` | `false` | Print everything as one JSON object, described under [JSON](#json). It cannot be used with `--clear`. |
| `--no-icons` | `false` | Leave the badges out of `--json`. Without `--json` it is a usage error. |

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
With symbols      1 of 1 target (100%)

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
✓ ☼ Early bird             earned 24 Jan                         ━━━━━━━━━━━━━━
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
  apart. On a narrow terminal the list is below the others. With `--all` the work
  is named with its repository.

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
is earned, and a `✓` marks an earned one. `gol stats achievements` shows the badge
itself [where the terminal can](#gol-stats-achievements). Those about single
findings are left out when no scan keeps findings, and Polyglot is only there with
`--all`. Night owl is a run that started from midnight to before 4am and Early
bird one from 4am to before 6am, by the clock of the machine. Clean sweep is
earned when nothing critical or high is open, counted as the section above does:
from the latest scan of every target. That makes 23 achievements: the 22 of one repository, 3 of them about
single findings, and Polyglot.

An earned achievement also says when it was earned, such as `earned 24 Jan`, by
the date of the machine, or `earned Dec 2025` once that year is over. It takes
the place of what the achievement is for, or follows the next tier:
`next: silver, earned 24 Jan`.

The date is not saved: it is worked out from the runs and scans. It is the time
of the earliest record from which the achievement has been held, at its tier or
a higher one, through the latest record. So it is the date of the tier shown,
and an achievement that was lost and earned again has the date on which it was
earned again. Spring cleaning, Under a minute, Diet, Fully covered and, more
rarely, the three about single findings can be lost. With `--all` it is the
earliest such date among the repositories that hold the achievement now. It is
the same on every machine that has the same records and time zone, because days
and times of day are those of the machine, and `--clear` removes it with them.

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
gol stats achievements --images never  # symbols in every terminal
gol stats achievements --icons badges  # write every badge into badges/
```

| Flag | Default | Description |
| --- | --- | --- |
| `--all` | `false` | Cover every repository on this machine: each achievement is the best that one repository has, and Polyglot is added. |
| `--days` | `30` | Accepted as `gol stats` has it, but it changes nothing: achievements look at everything that was saved. A negative number is still a usage error. |
| `--icons` | | Write the badge of every achievement in every state as an SVG file into this directory, and print nothing else of the section. |
| `--images` | `auto` | Show the badges as images: `auto` where the terminal can, `always` or `never`. It changes nothing with `--icons`. |

In a terminal that can draw images, each achievement takes two lines, with its
badge in front of them in place of the symbol. That is so in kitty, Ghostty,
WezTerm, iTerm2 and Konsole.

- `auto` asks the terminal with the query of the
  [kitty graphics protocol](https://sw.kovidgoyal.net/kitty/graphics-protocol/).
  iTerm2 and WezTerm are also known by name and get
  [iTerm2's protocol](https://iterm2.com/documentation-images.html) when they do
  not answer it.
- `auto` draws the symbols when it is not sure: when the output is not a terminal,
  in tmux, screen and Zellij, in the terminals of editors, in CI, with `TERM` empty
  or `dumb`, on Windows, and when the terminal does not reply within two seconds.
  A terminal that replies later than that, for example over a slow connection, can
  leave its reply in the input of the shell. Use `--images never` there.
- While `auto` waits for that reply, the keys Ctrl+C, Ctrl+\ and Ctrl+Z work once
  the reply is there or the two seconds are over. Ctrl+Z stops the command also
  where nothing can bring it back, such as a shell without job control. Send it
  `SIGCONT` there, or use `--images never`.
- `always` sends images without asking, also into a file or a pipe. What cannot
  draw them shows a gap, or text that makes no sense.

`gol stats` itself always draws the symbols, and `--json` does not depend on the
terminal.

With `--icons` the directory is created when it is missing, and files of the same
name are overwritten. All 23 achievements are written, whatever was saved, also
those that are only listed with `--all` or with scans that keep findings. These
are the file names, and nothing else is written:

| File | The badge of |
| --- | --- |
| `<id>.svg` | An achievement that is not earned. |
| `<id>-bronze.svg`, `<id>-silver.svg`, `<id>-gold.svg` | Each tier that an achievement with tiers has. |
| `<id>-earned.svg` | An earned achievement without tiers. |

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
| `summary` (default) | The builds of the last 30 days, the latest 40 runs, the three jobs that are slowest and that fail most, and every achievement that CI runs can earn as its badge with its name and the tier or progress. With scans, a security row too: the open findings by severity (negligible and unknown together as `other`), how many have a fix and the age of the last scan. |
| `full` | The same, with five jobs in each list and the sections of `gol stats`: every security stat (with scans), the reliability and time stats, and each achievement with what it is for and how far it has come. With `detail: summary`, the security stats that need the list of findings are left out. |

Without scans the card has no security row and no security section, and only the
achievements of the runs. The achievements rate every saved run, and the other
numbers the last 30 days. A CI run is saved as one command and names neither its
`gol` nor the images it built. So the card leaves out the three achievements
that need those (Full house, Up to date and Fully covered), which makes 19 with
scans that keep findings, and it shows the scan coverage as not available. `gol
stats` on a machine has all of them. Times of day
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

## JSON

`gol stats --json` prints one object with everything `gol stats` prints, for
other programs to read.

```bash
gol stats --json             # this repository, last 30 days
gol stats --json --all       # every repository on this machine
gol stats --json --days 0    # everything
gol stats --json --no-icons  # without the badges
```

A [sample](cmd/testdata/stats-v1.json) is what the command prints for a small
history; a test keeps the two the same.

### Rules

- `schema` is `1`. Fields may be added without a new number, so ignore the ones
  you do not know. A field that is removed, renamed or changes its meaning raises
  it.
- Durations are in seconds, shares are from `0` to `1`, and times are
  [RFC 3339](https://www.rfc-editor.org/rfc/rfc3339) in UTC, possibly with a
  fraction of a second.
- Every section is always there. A list without entries is `[]`, never `null`.
- Only these can be `null`: `timing.trend.typical`, `timing.trend.passRate`,
  `security.lastScan`, `security.db` and `runs.repositories[].open`.
- Only these can be left out: `earned_at`, `tier`, `tiers` and `icon` of an
  achievement.
- A number with nothing behind it is `0`. The count or the `available` beside it
  tells that from a real `0`.
- The command fails with a message on standard error and a
  [status](#exit-codes) other than `0`. A plugin that is too old for `--json`
  exits with `2`.

### The object

| Field | Type | Description |
| --- | --- | --- |
| `schema` | number | `1`. |
| `repo` | string | The repository, such as `github.com/acme/shop`, or its directory when it has no remote. `""` with `--all`. |
| `days` | number | The period, as `--days`. `0` is everything. |
| `runs` | object | [The runs](#runs) of the period. |
| `reliability` | object | [How reliable](#reliability) they were. |
| `timing` | object | [Where the time went](#timing). |
| `security` | object | [What the scans found](#security). |
| `achievements` | list | [Every achievement](#achievements), in an order that never changes. |

[What the numbers mean](#what-the-numbers-mean) describes them; this is only
their shape.

### `runs`

| Field | Type | Description |
| --- | --- | --- |
| `runs`, `passed`, `failed`, `stopped` | number | Runs of the period, and how they ended. |
| `seconds` | number | The time they took together. |
| `main` | string | The command that ran most often, such as `build`. |
| `typical` | number | Median time of its passing runs. |
| `latest` | list | Its last 40 runs that passed or failed, oldest first: `{"at": time, "seconds": number, "result": "passed" \| "failed"}`. |
| `slowest` | list | All work that passed at least once, slowest first: `{"kind": string, "name": string, "typical": number}`. |
| `failsMost` | list | All work that failed, most often first: `{"kind": string, "name": string, "failed": number}`. |
| `repositories` | list | With `--all`, one entry for each repository with runs in the period, the one with the most runs first. Without it, `[]`. |

Work is a project, image or chart, and `kind` says which: `project`, `image` or
`chart`. A step that has none of those is listed by its name with a `kind` of
`""`. This holds for every list of work. `gol stats` draws the first five
of `slowest` and `failsMost`.

With `--all`, `main` is `""`, `typical` is `0` and `latest`, `slowest` and
`failsMost` are `[]`, since the runs of different repositories cannot be
compared. An entry of `repositories` is:

| Field | Type | Description |
| --- | --- | --- |
| `repo` | string | The repository. |
| `runs`, `passed`, `failed`, `stopped`, `seconds`, `main`, `typical` | | As above, for this repository. |
| `lastRun` | time | When its latest run started. |
| `open` | object or `null` | The open findings as [counts](#counts), `null` when it was never scanned. |

### `reliability`

| Field | Type | Description |
| --- | --- | --- |
| `flaky` | list | Work that failed and then passed on the same commit, flakiest first: `{"repo": string, "kind": string, "name": string, "times": number}`. With `--all`, work of the same kind and name in two repositories is two entries. |
| `flakyReruns` | number | CI runs that passed on a later attempt. |
| `lostSeconds` | number | The time of the runs that failed. |
| `recoverySeconds` | number | Median time from a failed run to the next pass. |
| `recoveries` | number | How many such passes there were. |
| `stopped` | number | Runs that were stopped. |
| `stoppedSeconds` | number | Median time they ran before that. |
| `stoppedShare` | share | Their part of all runs. |

### `timing`

| Field | Type | Description |
| --- | --- | --- |
| `trend` | object | The period against the one before it, see below. |
| `stepShare` | list | The steps of a typical passing run, in the order they start: `{"step": string, "seconds": number, "share": share}`. Steps can overlap, so the shares need not add up to `1`. |
| `parallelism` | list | The steps that worked on several items: `{"step": string, "atOnce": number}`, where `atOnce` is the time of the items added up over the time of the step. |
| `busiest` | object | `{"hours": [24 numbers], "weekdays": [7 numbers]}`: runs by the local hour they started in, from 0, and by weekday, from Monday. |
| `byGol` | list | Typical time of the main command per `gol` version, in the order the versions first appear: `{"version": string, "runs": number, "typical": number}`. `runs` counts the passing runs. |
| `deploys` | object | `{"count": number, "perWeek": number, "gapSeconds": number, "gaps": number}`. `gapSeconds` is the median time from the last passing build to a deploy, over `gaps` deploys. |

With `--all`, `stepShare`, `parallelism` and `byGol` are `[]`. `trend` is still
filled, from the runs of all repositories together: `command` is their main
command, and `typical` is given, both the change and the time in `now` and
`before`.

`trend`:

| Field | Type | Description |
| --- | --- | --- |
| `available` | boolean | Both periods have runs. It is `false` with `--days 0`. When `false`, the rest is empty, `0` or `null`. |
| `command` | string | The main command of the period. |
| `typical` | number or `null` | By which part its typical time grew, negative when it got faster: `-0.08` is 8% faster. `null` when either period has no passing run of it. |
| `passRate` | number or `null` | By how much the pass rate rose, as a difference of shares: `0.03` is 3 points. `null` when either period has no run that passed or failed. |
| `now`, `before` | object | Each period: `{"runs": number, "passed": number, "failed": number, "typical": number, "passRate": share}`. Here `typical` is a time and `passRate` a share. |

### `security`

| Field | Type | Description |
| --- | --- | --- |
| `available` | boolean | There are scans. When `false`, the rest is empty, `0` or `null`. |
| `detail` | string | `full` when the scans keep single findings, `summary` when none does, `""` without scans. |
| `scans` | number | Scans in the period. |
| `lastScan` | time or `null` | When the latest scan was made. |
| `db` | time or `null` | When its vulnerability database was built. |
| `counts` | [counts](#counts) | Open findings. |
| `fixable` | number | How many of them have a fix. |
| `history` | list | What was open after each scan of the period, oldest first: `{"at": time, "counts": counts}`. |
| `oldest` | list | The open finding that was first seen longest ago. It has at most one entry, see below. |
| `targets` | list | Targets with open findings, worst first: `{"repo": string, "kind": "repo" \| "image" \| "filesystem", "name": string, "counts": counts}`. |
| `packages` | list | Packages with open findings, the most first: `{"package": string, "counts": counts}`. |
| `timeToFix` | object | By severity, for those of which findings were fixed in the period: `{"critical": {"seconds": number, "fixed": number}}`. `seconds` is the median. |
| `new`, `fixed` | number | Findings that appeared and disappeared in the period. |
| `coverage` | object | `{"scanned": number, "built": number, "missing": [{"repo": string, "name": string}]}`: images built in the period, those of them with a scan, and those without. `built` is `0` when the runs name no images. |
| `sizes` | list | Packages of each target, in its first scan and its latest: `{"repo": string, "kind": string, "name": string, "first": number, "latest": number}`. |
| `withSymbols` | number | Targets that were last scanned from the scan SBOM. |
| `latestTargets` | number | All targets that were scanned. |

`counts`, `fixable`, `oldest`, `targets`, `packages`, `sizes`, `withSymbols` and
`latestTargets` are about the latest scan of each target, whatever the period is.

`counts`, `fixable`, `history` and `targets` have one entry per package version:
a vulnerability in two versions of a package counts twice. `packages`, `new`,
`fixed` and `timeToFix.*.fixed` follow findings by id, package and target, so
they need not add up to those.

With `detail` `summary`, `oldest` and `packages` are `[]`, `timeToFix` is `{}`
and `new` and `fixed` are `0`, because they are not known.

An entry of `oldest`:

| Field | Type | Description |
| --- | --- | --- |
| `id` | string | The vulnerability, such as `GO-2026-5970`. |
| `severity`, `package`, `version`, `type` | string | As the scan found it. |
| `fixedIn` | string | The version with the fix, `""` when there is none. |
| `repo`, `kind`, `target` | string | The target it is in. |
| `firstSeen` | time | The first scan that had it. |

#### Counts

An object with the number of findings of each severity, all six always there:
`{"critical": 0, "high": 1, "medium": 2, "low": 0, "negligible": 0, "unknown": 0}`.

### `achievements`

Each entry is:

| Field | Type | Description |
| --- | --- | --- |
| `id` | string | Never changes once released. |
| `name`, `about` | string | What it is called and what it takes. |
| `group` | string | `runs` or `security`. |
| `earned` | boolean | The goal, or the first tier, was reached. |
| `earned_at` | time | The time of the earliest run or scan from which it has been held, at its `tier` or a higher one, through the latest one: [the date `gol stats` shows](#what-the-numbers-mean). With `--all`, the earliest of the repositories that hold it. The same records and time zone give the same time. Left out when it is not earned, or when the record tells no time. |
| `tier` | string | The highest tier reached: `bronze`, `silver` or `gold`. Left out before the first. |
| `tiers` | list | The tiers there are, lowest first. Left out for an achievement without tiers. |
| `progress` | share | Towards the next tier, counted from zero and not from the last tier, `1` when there is nothing left to reach. |
| `now` | string | How far it has come, in words, or `""`. |
| `icon` | string | The badge for the state it is in: a complete SVG of 64 by 64 with fixed colours and no script, link, font or outside reference. Left out with `--no-icons`. |

Achievements look at everything that was saved, whatever `days` says. Polyglot is
only there with `--all`, and those about single findings only when a scan keeps
them. Show an `icon` as an image, such as from a data URI, not as markup.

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
| `cmd/` | The cobra/fang command tree, the report it draws and its JSON. |
| `internal/stats` | Reads the files, names the repository, adds up the runs. |
| `internal/stats/glyphs.go` | The icon and the terminal symbol of each achievement; see [ATTRIBUTIONS.md](ATTRIBUTIONS.md). |
| `internal/stats/raster.go` | Draws a badge as a PNG for terminals, with [oksvg](https://github.com/srwiley/oksvg). |
| `internal/palette` | The colours of Golem's own output. |
| `internal/ident` | The host CLI's names. |

## Build and test

From the repository root:

```bash
task -t projects/golem-stats/Taskfile.yml build   # plain go build, into bin/
task -t projects/golem-stats/Taskfile.yml cover   # tests, failing below 85%
task -t projects/golem-stats/Taskfile.yml lint
task -t projects/golem-stats/Taskfile.yml badges  # draws all 23 badges in every state into artifacts/badges.svg
```

`build` is also the plugin's install and update hook. Tests are hermetic: each
uses its own config directory and repository.

A change of what `gol stats --json` prints fails a test until
`cmd/testdata/stats-v1.json` is written again, with
`go test ./cmd -run TestJSONSample -update` from the plugin's directory. Change
[JSON](#json) with it.
