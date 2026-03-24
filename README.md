# FSAE Dynamics Simulator

A vehicle dynamics simulation platform for the Formula Bharat / FSAE community.

## Architecture

```
fsae-dynamics/
├── cmd/server/          # Entrypoint — wires everything together
├── internal/
│   ├── solver/          # Core Solver interface + TengoSolver adapter + Registry
│   │   └── builtin/     # Built-in Go solvers (brake bias, suspension, ...)
│   ├── handler/         # HTTP handlers (chi router, HTMX responses)
│   └── db/              # PostgreSQL queries (sqlc generated)
├── web/
│   ├── templates/       # HTML templates (HTMX partials)
│   └── static/          # CSS / Alpine.js
├── scripts/             # Example user Tengo solver scripts
└── db/
    ├── migrations/      # SQL schema migrations
    └── queries/         # sqlc input .sql files
```

## Solver Interface

Every solver — whether a built-in Go implementation or a user-uploaded Tengo script — satisfies the same interface:

```go
type Solver interface {
    ID()          string
    Name()        string
    Description() string
    InputSchema() map[string]FieldSchema
    Solve(SolveInput) (SolveOutput, error)
}
```

## Built-in Solvers

| ID | Description |
|----|-------------|
| `balance_bar` | Computes balance bar position for a desired front/rear brake bias; outputs MC force split and line pressures |

## Custom Solvers (Tengo)

Users can upload `.tengo` scripts that satisfy the solver contract. See `scripts/example_brake_balance.tengo` for a template.

**Sandbox:** scripts have access to `math`, `text`, `fmt`, `json` stdlib modules only. Execution is capped at 5 seconds and 1M object allocations.

## Getting Started

```bash
# Install dependencies
go mod tidy

# Run development server
go run ./cmd/server

# Server listens on :8080 by default
# Override with PORT env var
```

## API Endpoints

| Method | Path | Description |
|--------|------|-------------|
| GET | `/solver/` | List all solvers |
| GET | `/solver/{id}/schema` | Get input schema for a solver |
| POST | `/solver/{id}/solve` | Run a solver |
| POST | `/solver/upload` | Upload a Tengo script solver |

## Tech Stack

- **Backend:** Go, [chi](https://github.com/go-chi/chi), [Tengo](https://github.com/d5/tengo)
- **Database:** PostgreSQL + [sqlc](https://sqlc.dev)
- **Frontend:** HTMX + Alpine.js
