# Addis Eats Backend Capstone

A Go REST API for the Addis Eats food-delivery capstone. It uses an in-memory,
mutex-protected store and standard-library HTTP packages.

## Prerequisites

- Go 1.22 or newer

## Run

```powershell
go run ./cmd/api
```

The API listens on `http://localhost:8080`.

## Demo accounts

| Phone | Password | Role |
|---|---|---|
| `+251911111111` | `password` | customer |
| `+251922222222` | `password` | courier |
| `+251933333333` | `password` | restaurant |

## Quick start

```powershell
$body = '{"phone":"+251911111111","password":"password"}'
$login = Invoke-RestMethod -Method Post -Uri http://localhost:8080/v1/auth/login -ContentType application/json -Body $body
$headers = @{ Authorization = "Bearer $($login.access_token)" }

Invoke-RestMethod -Uri http://localhost:8080/v1/dishes
Invoke-RestMethod -Method Post -Uri http://localhost:8080/v1/orders -Headers $headers -ContentType application/json `
  -Body '{"area":"Bole","items":[{"dish_id":"d2","quantity":2}]}'
```

## Verification

```powershell
go test ./...
go vet ./...
powershell -ExecutionPolicy Bypass -File .\scripts\audit.ps1
```

The design, endpoint contract, state transitions, and architecture are in
[docs/design.md](docs/design.md). The machine-readable API contract is in
[openapi.yaml](openapi.yaml).