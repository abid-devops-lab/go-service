.PHONY: build lint test run deploy clean

VERSION ?= 0.1.0
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X github.com/devops-academy/go-service/internal/version.Version=$(VERSION) -X github.com/devops-academy/go-service/internal/version.Commit=$(COMMIT) -X github.com/devops-academy/go-service/internal/version.BuildDate=$(DATE)

build:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o bin/go-service ./cmd/server

test:
	go test -race -v ./...

lint:
	test -z "$$(gofmt -l .)"
	go vet ./...

run:
	go run ./cmd/server

deploy: build
	sudo cp bin/go-service /opt/go-service/go-service
	sudo cp deploy/go-service.service /etc/systemd/system/go-service.service
	sudo systemctl daemon-reload
	sudo systemctl restart go-service

clean:
	rm -rf bin/
