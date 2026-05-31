# Agent Module Architecture

Morfoschools agents are workflow modules, not random `agent_*` helpers in `backend/internal/app`.

## Directory Contract

```txt
backend/internal/app/
  agent_chat.go                 # generic chat/session orchestration only
  agent_proposals.go            # generic proposal persistence
  agent_workflows.go            # generic workflow dispatcher
  agent_memory.go               # generic scoped memory store
  blueprint_agent_adapter.go    # app adapter implementing blueprint ports
  blueprint_agent_integration.go# app orchestration glue for blueprint agent
  blueprint_*_executor.go       # confirmed DB transactions for blueprint workflows
  blueprint_*_http.go           # HTTP handlers / auth / CSRF / response mapping

backend/internal/app/agents/<module>/
  agent.go
  router.go
  policy.go
  ports.go
  prompts.go
  actions.go
  types.go
  *_plan.go
  *_validation.go
  *_render.go
```

## Non-Negotiable Rules

1. `backend/internal/app/agents/<module>` must not import `backend/internal/app`.
2. Agent packages produce structured responses/plans; they do not write DB directly.
3. DB writes happen only in app adapters/executors after proposal confirmation.
4. HTTP/auth/CSRF/session concerns stay in `backend/internal/app`.
5. Root `backend/internal/app/agent_*` files are reserved for generic agent runtime only.
6. Domain-specific root files must use explicit adapter/executor/http names, e.g. `blueprint_workflow_executor.go`, not `agent_blueprint_*.go`.
7. Every write-capable agent must support proposal/confirmation flow and must not claim persistence without a real backend proposal/transaction.

## Blueprint Agent as Reference Module

Blueprint is the first production agent module and sets the pattern for future modules:

```txt
backend/internal/app/agents/blueprint/
```

Blueprint owns:
- routing/classification;
- policy;
- prompt construction;
- draft ledger rules;
- draft validation/repair;
- proposal planning;
- suggested actions;
- renderable assistant responses.

App owns:
- loading DB context;
- calling configured LLM provider;
- proposal persistence;
- confirmed workflow execution;
- HTTP handlers and permissions.

## Future Agent Checklist

Before adding a new agent module:

- [ ] Create `backend/internal/app/agents/<module>/`.
- [ ] Define `ports.go` for data/LLM/proposal operations.
- [ ] Keep app-specific DB/HTTP/auth in adapter files.
- [ ] Add package tests for classify/plan/validate/render behavior.
- [ ] Add integration tests at app boundary if workflow writes data.
- [ ] Do not create `backend/internal/app/agent_<module>_*.go`.
