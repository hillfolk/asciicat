# asciicat

[한국어](README.md) · **English**

A starting point for new Go CLI applications. It ships with a [Cobra](https://github.com/spf13/cobra)-based command structure, a [Bubble Tea](https://github.com/charmbracelet/bubbletea) progress TUI, and an automatic fallback to plain output when stdout is not a terminal. On top of that it adds a `version` command, unit tests, golangci-lint, GitHub Actions CI, multi-platform releases via [GoReleaser](https://goreleaser.com), and a hardened Docker image — so you can start a production pipeline right after cloning.

## Purpose

This template provides the boilerplate you rebuild for every CLI — command routing, progress reporting, output decoupling, an HTTP client, and signal handling. The core design is the **separation of output from business logic**.

- Work logic depends only on the `progress.Reporter` interface, so it knows nothing about how output is rendered.
- The same logic renders as an interactive TUI in a terminal and as plain logs in CI / pipes.

## Requirements

- Go 1.26 or later

## Build & Install

```bash
# tidy dependencies
go mod tidy

# build with the Makefile (injects version metadata automatically)
make build

# or build directly
go build -o bin/asciicat .

# or run directly
go run . run
```

Common tasks live in the `Makefile`; run `make help` to list every target.

| Target | Description |
| --- | --- |
| `make build` | Build into `bin/`, injecting version/commit/date via `ldflags` |
| `make test` | Run tests with the race detector |
| `make test-cover` | Write a coverage profile and print the total |
| `make lint` | Run golangci-lint |
| `make release-snapshot` | Build a local GoReleaser snapshot |

## Usage

### `run` — execute the demo pipeline

Runs a four-step demo pipeline (`fetch source → transform → validate → publish`) with progress reporting.

```bash
# in a terminal, the Bubble Tea TUI is shown
asciicat run

# force plain output (useful in CI)
asciicat run --no-tui
```

| Flag | Description |
| --- | --- |
| `--no-tui` | Disable the TUI and force plain output to stderr. |

The output mode is selected automatically:

- **stdout is a terminal** and `--no-tui` is not set → Bubble Tea TUI (spinner · progress bar · per-step checks)
- otherwise (pipe, redirect, CI, `--no-tui`) → plain line output to stderr

You can cancel at any time with `q` / `ctrl-c` / `esc`, or `SIGINT` · `SIGTERM`; the cancellation propagates to the handler through `context`.

### `version` — print build info

```bash
asciicat version   # version · commit · build date · Go version · OS/Arch
asciicat --version # just the version
```

Version values are not baked into the source; they are injected at build time via `ldflags` (`version`/`commit`/`date` in `cmd/version.go`). `make build`, GoReleaser, and the Dockerfile all fill them through the same path, so they always match the git tag and commit.

## Test · Lint · Release

```bash
make test          # go test -race ./...
make lint          # golangci-lint (.golangci.yml)
make release-snapshot   # local GoReleaser snapshot
```

- **Tests:** the `RecordingReporter` in `internal/progress` (an event-recording Reporter) lets you assert a handler's progress events without a terminal. See `app/handler/handler_test.go` for happy-path and cancellation examples.
- **CI:** `.github/workflows/ci.yml` runs build · test · coverage (Codecov) · lint on every push/PR.
- **Release:** pushing a `v*` tag triggers `.github/workflows/release.yml`, which runs GoReleaser to produce multi-platform binaries, `.deb`/`.rpm`/`.apk` packages, and shell completion scripts (`.goreleaser.yaml`). The Homebrew tap is disabled via `skip_upload`; create an `OWNER/homebrew-tap` repo and enable it.
- **Docker:** the `Dockerfile` builds a distroless (`nonroot`) static-binary image.

  ```bash
  docker build -t asciicat .
  docker run --rm asciicat version
  ```

## Project Layout

```
.
├── main.go                      # entry point — calls cmd.Execute()
├── cmd/
│   ├── root.go                  # root Cobra command
│   ├── run.go                   # run subcommand + TTY detection / fallback
│   └── version.go               # version subcommand + ldflags build metadata
├── app/
│   ├── app.go                   # app-wide state holder (placeholder)
│   ├── handler/
│   │   └── handler.go           # SampleHandler — demo pipeline logic
│   └── client/
│       └── client.go            # resty-based HTTP client wrapper
├── internal/
│   └── progress/
│       ├── reporter.go          # Reporter / Handler interfaces, Step model
│       ├── events.go            # Bubble Tea message types
│       ├── plain.go             # PlainReporter — plain line output
│       ├── tui.go               # Model (MVU) + TUIReporter — Bubble Tea TUI
│       └── recording.go         # RecordingReporter — event-recording Reporter for tests
├── Makefile                     # build/test/lint/release targets
├── Dockerfile                   # distroless nonroot multi-stage image
├── .goreleaser.yaml             # GoReleaser release config
├── .golangci.yml                # golangci-lint config
└── .github/workflows/           # ci.yml (build·test·lint) · release.yml (GoReleaser)
```

## Architecture

### The Reporter abstraction

Progress reporting is abstracted behind interfaces in `internal/progress/reporter.go`.

```go
type Reporter interface {
    StartStep(name string, total int)
    Advance()
    CompleteStep()
    Fail(err error)
    Done()
}

type Handler interface {
    Handle(ctx context.Context, r Reporter) error
}
```

The `Handler` (work logic) only needs to know the `Reporter` interface. There are two implementations:

- **`TUIReporter`** (`tui.go`): converts events into Bubble Tea messages and delivers them via `Program.Send()`. The handler runs in a separate goroutine while the TUI drives the Model-Update-View loop on the main goroutine.
- **`PlainReporter`** (`plain.go`): translates the same calls into line output to an `io.Writer`, guarded by a mutex for concurrent calls.

`cmd/run.go` picks and injects one of them based on whether stdout is a TTY, so adding a new output style (e.g. JSON logs) is just a matter of implementing `Reporter`.

### Adding your own logic

Use `SampleHandler` in `app/handler/handler.go` as a reference: write a handler that calls the `Reporter`, add a new subcommand under `cmd/`, and wire it up. If you need to call an external API, use the resty wrapper in `app/client`.

```go
client := client.NewClient("https://api.example.com")
resp, err := client.R().Get("/v1/items")
```

## Key Dependencies

| Package | Purpose |
| --- | --- |
| [spf13/cobra](https://github.com/spf13/cobra) | CLI command structure |
| [charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea) | TUI framework (Elm/MVU architecture) |
| [charmbracelet/bubbles](https://github.com/charmbracelet/bubbles) | spinner · progress bar components |
| [charmbracelet/lipgloss](https://github.com/charmbracelet/lipgloss) | terminal styling |
| [go-resty/resty](https://github.com/go-resty/resty) | HTTP client |
| [mattn/go-isatty](https://github.com/mattn/go-isatty) | TTY detection |
| [stretchr/testify](https://github.com/stretchr/testify) | test assertions |

## Starting a new project from this template

The module path is set to the placeholder `github.com/hillfolk/asciicat`. Replace `OWNER` (and optionally the repo/binary name) with your real values.

```bash
# Replace OWNER with your real GitHub user/org across the repo
grep -rl 'hillfolk/asciicat' . --exclude-dir=.git | \
  xargs sed -i 's#hillfolk/asciicat#myname/myapp#g'   # macOS: sed -i ''
go mod tidy
```

Replacement targets: `go.mod`, every `.go` import, the `ldflags` package path in `.goreleaser.yaml`/`Dockerfile`/`Makefile`, and the Homebrew tap `owner`.

Then:

1. Update the `Use` / `Short` / `Long` descriptions in `cmd/root.go`.
2. Replace `SampleHandler` with your real work logic.
3. For releases, set up a `CODECOV_TOKEN` secret (optional) and an `OWNER/homebrew-tap` repo if you want Homebrew distribution.
