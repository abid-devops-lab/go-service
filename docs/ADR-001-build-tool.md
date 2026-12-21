# ADR-001: Go Toolchain & Static Binary Build (`CGO_ENABLED=0`)

## Status
Accepted

## Context
We need a lightweight, fast-starting HTTP microservice that deploys cleanly to bare Linux (`systemd` + Nginx) and later containers without managing a language VM or runtime on the target host.

## Decision
Use the standard Go 1.23 toolchain (`go mod`, `net/http` `ServeMux`, `log/slog`) compiled with:
- `CGO_ENABLED=0` (pure-Go static ELF binary, no `glibc` dependency)
- `-trimpath` and `-ldflags="-s -w -X ..."` (reproducible, stripped binary with embedded version metadata)

## Consequences
- Produces a single ~8 MB binary using ~2 MB RSS at runtime.
- Zero runtime dependencies on the production host (`gosvc` user only needs the binary + env file).
- `go vet ./...` and `go test -race -v ./...` run natively without external build tools.
