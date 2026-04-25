# Contributing to everywhere

Thanks for thinking about contributing.

## Ground rules

- One change per PR. If you find tangentially-related issues while
  working, file them separately.
- Keep `cmd/everywhere/main.go` as wiring only — business logic lives
  in `internal/`.
- New behavior gets a test. Bug fixes get a regression test that
  fails before your fix and passes after.
- `go test ./...` and `go vet ./...` must pass on Windows and Linux.
- Run `gofmt -s -w` on your changes.

## Local dev loop

```sh
go test ./...
go run ./cmd/everywhere status
```

## Releases

Tags matching `v*.*.*` trigger a GoReleaser build that produces signed
Windows and Linux binaries. Maintainers cut releases.
