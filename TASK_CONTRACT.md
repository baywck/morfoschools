# TASK_CONTRACT.md

Feature: **blueprint-agent-refactor**
Branch: `feature/blueprint-agent-refactor`
Worktree: `/home/bayw/Documents/Morfosis/morfoschools-blueprint-agent-refactor`
Forked from: `feat/ai-active-page-context`
Size: L
Created: 2026-05-31

## Goal

Rebuild the kisi-kisi/blueprint AI workflow as a clean, production-grade **Blueprint Agent** package with a mature structure from day one, then remove all unused legacy blueprint-agent code paths once the new agent owns the flow.

## Non-Negotiable Architecture

- New agent code lives under `backend/internal/app/agents/blueprint/`.
- `agent_chat.go` must become a thin orchestrator, not a prompt/routing dumping ground.
- Blueprint prompts must be mode-specific and centralized in the Blueprint Agent package.
- Backend must never silently insert/update/delete blueprint data from discussion.
- Mutation remains proposal + explicit confirmation only.
- LLM handles conversational guidance/refusal, e.g. max-5 batch guidance.
- Backend handles technical invariants only: validation, DB facts, proposal creation/confirmation, transaction safety.
- Audit/check/periksa existing kisi-kisi must use DB-backed facts, not stale chat memory.
- Draft memory must be structured as a draft ledger; raw assistant prose is not the primary source for saving.
- After this feature is complete, unused legacy blueprint agent code must be deleted. Do not leave dormant duplicate flows.

## In Scope

1. Create `backend/internal/app/agents/blueprint/` package with mature contracts:
   - `Agent`
   - `Policy`
   - `Mode`
   - `Request` / `Response`
   - `Context`
   - `AuditFacts`
   - `DraftLedger`
   - `ProposalPlan`
   - `SuggestedAction`
   - `Store` / `LLM` ports
2. Centralize Blueprint Agent policy:
   - max proposal slots: 5
   - max audit issues: 5
   - max suggested actions: 3
   - no chat delete
   - proposal + confirm required for mutation
3. Move prompt definitions into Blueprint Agent package:
   - shared policy prompt
   - draft prompt
   - audit prompt
   - revision prompt
   - proposal guidance prompt
   - JSON slot generation prompt
4. Implement structured draft ledger as canonical draft source.
5. Route all kisi-kisi/blueprint chat intents through the new Blueprint Agent.
6. Preserve/upgrade DB-backed audit facts.
7. Preserve proposal/confirmation workflow and validators.
8. Remove legacy unused code paths after the new flow is active.
9. Add focused regression tests for routing, prompts/policy, draft ledger, audit facts, suggested actions, proposal safety, and no false proposal claims.

## Out of Scope

- Rebuilding the full exam authoring system.
- Changing core proposal confirmation semantics outside blueprint workflows.
- AI delete support. Delete via chat remains forbidden.
- Dropping historical DB migrations unless a separate explicit cleanup migration is approved.
- UI redesign beyond wiring response contracts if needed.

## Acceptance Criteria

- [ ] `backend/internal/app/agents/blueprint/` exists and owns Blueprint Agent contracts/policy/prompts.
- [ ] General chat code delegates blueprint/kisi-kisi intents to Blueprint Agent instead of embedding long blueprint prompts.
- [ ] Draft generation creates structured draft ledger entries.
- [ ] `simpan draft ini` / `ajukan proposal slot X-Y` uses structured draft data, not raw assistant prose as primary source.
- [ ] Audit/check/periksa existing kisi-kisi uses fresh DB-backed audit facts.
- [ ] Agent never claims proposal created unless response contains real `proposalId`.
- [ ] Agent never claims mutation unless backend result has `mutated=true`.
- [ ] User-facing max-5 proposal batch guidance comes from LLM/agent prompts, not backend hard-rejection copy.
- [ ] Backend still blocks invalid technical data: empty CP, invalid elemen CP, missing TP/materi/indikator, duplicate create position, malformed payload.
- [ ] AI delete requests are safely refused by agent; no delete workflow exists.
- [ ] Legacy unused blueprint-agent code paths are removed, not left dormant.
- [ ] Tests pass: targeted Go tests, full Go build, frontend typecheck if frontend touched.

## Cleanup Requirement

Before finalizing this feature, run a legacy cleanup pass:

1. Search all old blueprint/kisi-kisi chat functions and files.
2. Confirm references with `rg`/compiler/tests.
3. Delete unused code, not comment it out.
4. Keep only code actively used by the new Blueprint Agent or shared domain APIs.
5. Document any intentionally retained legacy code with a TODO and reason; this should be exceptional.

## Verification

Required before completion:

```bash
cd backend
go test ./internal/app/...
go build ./...
cd ../frontend
npx tsc --noEmit --pretty false
cd ..
git diff --check
```

Docker equivalents are acceptable if local Go/Node versions differ.
