# golem-report

A Golem plugin that provides an interactive command for filing bug reports, feature requests, and questions with automatic environment diagnostics.

## Usage

### Interactive Mode

```bash
gol report
```

Launches an interactive TUI that guides you through:

1. **Report type** — Bug, Feature Request, or Question
2. **Title & Description** — describe the issue
3. **Review** — see auto-collected environment diagnostics and a preview of the issue that will be filed
4. **Confirm & Submit** — file the issue via `gh issue create`

### Non-Interactive Mode

```bash
# File a bug report
gol report --title "Build fails on ARM" --body "When running gol build images..."

# File a feature request
gol report --title "Support ARM builds" --body "Details..." --type feature

# Preview without filing
gol report --title "Build fails" --body "Details" --dry-run

# Print diagnostics as JSON
gol report --diagnostics-only
```

## Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--title` | | Issue title (enables non-interactive mode) |
| `--body` | | Issue description |
| `--type` | `bug` | Report type: `bug`, `feature`, `question` |
| `--repo` | `duplicateguid/golem` | Target GitHub repository |
| `--dry-run` | `false` | Preview issue without filing |
| `--diagnostics-only` | `false` | Print diagnostics as JSON and exit |
| `--no-dedupe` | `false` | Skip duplicate issue check |

## Diagnostics Collected

The plugin automatically collects and displays the following before submission:

- Golem CLI version
- OS and architecture
- Go, Docker, Helm, Task, and gh CLI versions
- Active cluster name
- Git branch, commit, and working tree state
- Installed Golem plugins

All diagnostics are best-effort — missing tools show "unknown".

## Prerequisites

- **`gh` CLI** — required for filing issues ([install](https://cli.github.com))
- Must be authenticated: `gh auth login`

## Installation

You need Golem 1.x. Building from a local checkout also needs
[Task](https://taskfile.dev) and Go: the install hook runs `task build`, which
compiles the binary with the Go version named in `go.mod`.

From the root of a `golem-plugins` checkout:

```bash
gol plugin install "$PWD/projects/golem-report"   # add --force to reinstall
```

`gol plugin install report` takes the newest `projects/golem-report/v*` release
of `duplicateguid/golem-plugins`, so it works only once such a release is
published and `gol` can read the repository.

The Go module path is `github.com/duplicateguid/golem/projects/golem-report`. It
does not resolve with `go get` or `go install`; build from source as above.
