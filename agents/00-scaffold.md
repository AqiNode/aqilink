# 00 — Scaffold

## Goal
Create the Go repo skeleton so every other module has a home.

## Tasks
- `go mod init github.com/ollytechie/aqilink`
- Create the directory layout from AGENTS.md with a placeholder `doc.go` per package.
- `cmd/aqilink/main.go` with cobra root and stub subcommands:
  `init`, `uninstall`, `daemon`, `wrap`, `hook`, `ls`, `send`, and default (TUI).
- `internal/proto`: message struct, kinds, IPC request/response envelopes (JSON lines).
- Makefile: `build`, `test`, `lint`, `release` (cross-compile linux/amd64, linux/arm64, darwin/arm64).
- GitHub Actions: vet + test + build on push.
- README with the user flow and install via `go install`.

## Acceptance
- `go build ./...` and `go test ./...` pass.
- `aqilink --help` lists all stub subcommands.
- Binary builds with `CGO_ENABLED=0`.

## Non-goals
Any real behavior. Stubs only.
