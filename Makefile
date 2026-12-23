.PHONY: build run test verify audit load

build:
	go build -o bin/api.exe ./cmd/api

run:
	go run ./cmd/api

test:
	go test ./...

verify: test
	go vet ./...

audit:
	powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\audit.ps1

load:
	go test ./internal/httpapi -run '^TestConcurrentReads$'
