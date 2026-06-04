# Agent / Module / App Boundary Architecture

Morfoschools backend uses a thin app boundary. `backend/internal/app` is for composition and HTTP adapters only; product workflows, AI behavior, business rules, and infra helpers live outside app.

## Final Directory Contract

```txt
backend/internal/app/
  app.go             # Config, App container, New/Close, root Handler, health/readiness
  http_auth.go       # auth/session/CSRF/security HTTP adapter + request guards
  http_ai.go         # AI chat/proposal/provider/session HTTP adapter + app wiring callbacks
  http_modules.go    # module HTTP route adapters + dependency composition
  app_http_test.go   # app-level HTTP/security tests

backend/internal/modules/<module>/
  # product workflow/application services, DB-backed operations, transaction orchestration

backend/internal/agents/<agent>/
  # AI runtime/brains/proposal behavior, prompts, intent/policy/payload mapping

backend/internal/domain/<domain>/
  # pure business rules, validation, predicates, immutable domain helpers

backend/internal/platform/<capability>/
  # infra helpers: provider clients, crypto, storage, JSON codecs, environment fallback
```

## Non-Negotiable Rules

1. `backend/internal/modules`, `backend/internal/agents`, and `backend/internal/domain` must not import `backend/internal/app`.
2. `backend/internal/app` must not own DB query seams. Keep this scan clean:
   ```bash
   rg "QueryRowContext|QueryContext|ExecContext|BeginTx" -n backend/internal/app
   ```
3. App may hold `*sql.DB` only as a composition dependency passed into modules/agents/runtime adapters.
4. HTTP/auth/CSRF/session/error-envelope concerns stay in app.
5. DB writes and transactions belong in modules or runtime services, not app handlers.
6. AI behavior belongs in `backend/internal/agents/*`; app only supplies HTTP request/response handling and provider/session callbacks.
7. Pure mapping, validation predicates, response payload builders, and JSON/provider/storage/crypto helpers should live in domain/agents/modules/platform as appropriate.
8. Write-capable AI must preserve the safety flow:
   ```txt
   draft/diskusi → revisi → explicit proposal/save → confirm → backend transaction
   ```
9. Suggested action buttons must not bypass proposal/confirmation safety.
10. AI delete remains forbidden.

## App Boundary File Responsibilities

### `app.go`

Owns only:
- `Config`, `App`, `New`, `Close`;
- root `Handler()` composition;
- health/readiness handlers.

### `http_auth.go`

Owns only:
- login/logout/me HTTP handlers;
- auth and CSRF middleware;
- request auth context;
- permission/effective tenant/CSRF guards;
- tenant switching HTTP adapter;
- app-level JSON/error/validation helpers;
- audit wrapper.

### `http_ai.go`

Owns only:
- AI chat/proposal/session/provider HTTP routes;
- request/response mapping for AI endpoints;
- app callbacks into agents/runtime/modules/platform;
- provider/LLM wiring that depends on app config/session state.

Does not own:
- prompts;
- proposal lifecycle semantics;
- workflow classification;
- pure payload mapping;
- provider clients/crypto/model semantics.

### `http_modules.go`

Owns only:
- route registration for product modules;
- module dependency construction;
- request/response mapping where still HTTP-specific;
- permission/CSRF/audit callback wiring.

Does not own:
- module transactions;
- DB-backed persistence helpers;
- product workflow policy;
- pure validation rules.

## Verification Gates

After any boundary refactor:

```bash
docker run --rm -v "$PWD/backend":/app -w /app golang:1.26-alpine sh -c '
  go test ./internal/app \
    ./internal/agents/blueprint ./internal/agents/orchestrator ./internal/agents/exam ./internal/agents/runtime \
    ./internal/modules/blueprints ./internal/modules/exams ./internal/modules/subjects ./internal/modules/identity ./internal/modules/collaboration ./internal/modules/curriculum ./internal/modules/tenancy \
    ./internal/domain/questions ./internal/domain/blueprints ./internal/domain/collaboration \
    ./internal/platform/ai ./internal/platform/secretbox ./internal/platform/storage \
    ./cmd/normalize-questions
'
cd frontend && npx tsc --noEmit --pretty false && cd ..
git diff --check
rg "QueryRowContext|QueryContext|ExecContext|BeginTx" -n backend/internal/app || true
rg "internal/app" -n backend/internal/modules backend/internal/agents backend/internal/domain || true
```

## Current Refactor Status

The app boundary was reduced from ~80 Go files to 5 boundary files. The final healthy shape is **not** `/app = 0`; app remains the composition and HTTP adapter package.

Current target is to keep `/app` small and readable while continuing deeper ownership extraction only when clear. Do not chase file count at the expense of maintainability.
