# ADR-0015 — Backend perfect architecture refactor is the standard

## Status
Accepted

## Context
The backend refactor must not merely shrink individual functions or accumulate tiny wrappers in `backend/internal/app`. The target is a maintainable, high-performance architecture with strict boundaries.

The previous incremental approach improved layering but did not sufficiently reduce `app/*` workflow ownership. This is not enough for the project goal.

## Decision
Backend refactor work must use this target as the architectural north star:

```txt
app       = composition + HTTP adapters only
modules   = product workflows and transactional application services
agents    = AI runtime/brains/proposal behavior
/domain   = pure business rules and validation
platform  = infra helpers
```

`backend/internal/app` may keep:

- route registration;
- HTTP request parsing;
- HTTP response/error writing;
- auth/session/CSRF middleware;
- dependency wiring;
- thin port adapters when unavoidable.

`backend/internal/app` must not keep:

- product workflow execution;
- proposal/workflow orchestration;
- domain repair/normalization logic;
- DB-backed product business logic;
- preview formatting/business text generation;
- multi-step transaction services;
- tiny wrappers that only hide module calls.

Future refactor batches should prioritize deleting or consolidating app workflow files, not only shrinking them.

## Consequences
- Prefer extracting full services with ports over adding app wrappers.
- Use module/agent service boundaries that app can wire through explicit ports.
- File-count reduction in `app` is a meaningful success metric when achieved by removing wrong-layer responsibilities.
- Compatibility adapters are acceptable only as short-lived transitional seams.
- Verification remains required per batch.

## Immediate guidance
Next backend refactor should introduce real workflow services, starting with Blueprint Agent workflow/service extraction, with a goal to delete app files such as:

```txt
backend/internal/app/blueprint_slots_create_executor.go
backend/internal/app/blueprint_slots_create_validate.go
backend/internal/app/blueprint_slots_create_preview.go
backend/internal/app/blueprint_slot_edit_prepare.go
backend/internal/app/blueprint_slot_edit_executor.go
backend/internal/app/blueprint_slots_edit_executor.go
```

The standard is not “stable enough”; the standard is architecturally excellent, maintainable, and performant.
