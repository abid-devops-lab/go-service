# Changelog

All notable changes to this project will be documented in this file.

## [0.1.0] - 2026-12-21

### Added
- Go 1.23 `order-service` HTTP microservice (`/healthz`, `/readyz`, `/metrics`, `/api/v1/orders`)
- Structured JSON logging (`log/slog`), Prometheus metrics, request validation, and graceful `SIGTERM` shutdown
- Build-time version/commit/date injection via `-ldflags`
- `systemd` unit (`deploy/go-service.service`) and Nginx reverse proxy (`deploy/nginx.conf`)
- `Makefile`, `.editorconfig`, `.env.example`, `ADR-001`, and `.github/` templates
