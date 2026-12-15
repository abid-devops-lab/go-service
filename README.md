# Order Service (`go-service`)

Production-grade Go HTTP microservice built for **DevOps Academy — Module A6**.

## Architecture

```mermaid
flowchart LR
    Client --> Nginx["Nginx (:80)<br/>keepalive 32"]
    Nginx --> Go["go-service (:8080)<br/>systemd (gosvc)"]
    Go --> Health["/healthz & /readyz"]
    Go --> Metrics["/metrics (Prometheus)"]
    Go --> API["/api/v1/orders"]
```

## Features

- Go 1.23 standard library `net/http` (`ServeMux` method/path routing)
- Build metadata injected via `-ldflags` (`version`, `commit`, `build_date`) with `runtime/debug` fallback
- Structured JSON logging via `log/slog` (including `http.Server.ErrorLog` bridge)
- Prometheus `/metrics` (`http_requests_total`, `http_requests_in_flight`, `http_request_duration_seconds`, Go runtime metrics)
- Liveness (`/healthz`) and readiness (`/readyz` with draining state) probes
- Graceful `SIGTERM`/`SIGINT` shutdown
- Strict JSON validation (`415` on non-JSON `Content-Type`, `413` above 64 KiB, unknown field rejection), security headers, panic recovery with stack trace, and `X-Request-ID` propagation

## Local Build & Test

```bash
# Resolve dependencies & generate go.sum
go mod tidy

# Run unit & integration tests (with race detector)
go test -race -v ./...

# Build static binary with embedded version metadata
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
  -ldflags="-s -w -X github.com/devops-academy/go-service/internal/version.Version=0.1.0 -X github.com/devops-academy/go-service/internal/version.Commit=$(git rev-parse --short HEAD) -X github.com/devops-academy/go-service/internal/version.BuildDate=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -o bin/go-service ./cmd/server

# Run locally
./bin/go-service
```

## Configuration

| Variable | Default | Description |
|---|---|---|
| `HOST` | `""` (all interfaces) | Bind IP (set `127.0.0.1` behind Nginx) |
| `PORT` | `8080` | HTTP listen port (`1-65535`) |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `SERVICE_NAME` | `order-service` | Service name in logs and `/healthz` |
| `APP_ENV` | `dev` | Environment label (`dev`, `stage`, `prod`) |
| `SHUTDOWN_TIMEOUT` | `10s` | Graceful shutdown drain timeout |

## Deployment (`systemd` + `Nginx`)

1. Build static binary and install to `/opt/go-service/go-service`
2. Run under dedicated system user `gosvc` via `/etc/systemd/system/go-service.service`
3. Reverse-proxy port `80` to `127.0.0.1:8080` with Nginx `keepalive 32`

## Troubleshooting

- **Service fails to start:** `sudo journalctl -u go-service -n 50 --no-pager`
- **Nginx 502 Bad Gateway:** verify `ss -tlnp | grep 8080` and `curl -s http://127.0.0.1:8080/healthz`
- **Port conflict:** check `HOST`/`PORT` in `/etc/go-service/env` and `sudo ss -tlnp`
