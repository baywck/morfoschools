# FEATURE_CHECKLIST.md — Blueprint Agent Refactor

## Phase 0 — Baseline

- [ ] Read project memory/context/ADR for blueprint + AI architecture.
- [ ] Run baseline tests/build or record existing failures.
- [ ] Map current blueprint/kisi-kisi flow:
  - [ ] routing/classifier
  - [ ] discussion prompt
  - [ ] draft generation
  - [ ] memory save/extract
  - [ ] audit
  - [ ] create proposal
  - [ ] edit proposal
  - [ ] confirm/mutation
  - [ ] suggested actions

## Phase 1 — New Package Skeleton

- [x] Create `backend/internal/app/agents/blueprint/`.
- [x] Add `types.go`:
  - [x] Request
  - [x] Response
  - [x] Message
  - [x] SuggestedAction
  - [x] ProposalRef
  - [x] WorkflowResult
- [x] Add `policy.go`:
  - [x] MaxProposalSlots = 5
  - [x] MaxAuditIssues = 5
  - [x] MaxSuggestedActions = 3
  - [x] AllowDelete = false
  - [x] RequireProposal = true
  - [x] RequireConfirmation = true
- [x] Add `router.go`:
  - [x] ModeDiscuss
  - [x] ModeDraft
  - [x] ModeAudit
  - [x] ModeReviseDraft
  - [x] ModeCreateProposal
  - [x] ModeEditProposal
  - [x] ModeConfirm
- [x] Add `ports.go` for Store/LLM interfaces.
- [x] Add package-level tests for pure router/policy behavior.

## Phase 2 — Prompt Refactor

- [x] Add `prompts.go` with mode-specific prompt builders.
- [ ] Move blueprint-specific prompt text out of `agent_chat.go`.
- [ ] Keep general assistant prompt small.
- [x] Add initial Blueprint Agent app adapter and route discussion/audit/draft modes through package.
- [ ] Ensure no duplicated Kurikulum Merdeka/TP/indicator rules across prompts.
- [ ] Tests/snapshots for critical prompt invariants:
  - [ ] no mutation claim
  - [ ] proposal requires proposalId
  - [ ] max-5 guidance belongs to agent prompt
  - [ ] DB audit facts override stale context

## Phase 3 — Context + DB Audit Facts

- [ ] Add `context.go` domain context types.
- [ ] Add/port `audit.go` facts types.
- [ ] Implement app adapter to load DB audit facts.
- [ ] Ensure audit/check/periksa routes request DB-backed audit facts.
- [ ] Test missing CP / invalid elemen CP / duplicate content facts.

## Phase 4 — Structured Draft Ledger

- [x] Add `draft_ledger.go`.
- [x] Decide storage for v1:
  - [x] JSON in existing session memory, or
  - [ ] new DB tables if approved.
- [x] Draft generation writes structured slots to ledger through JSON-first Blueprint Agent path.
- [x] Repair/hydrate official CP from curriculum before ledger write.
- [x] Block draft ledger write when required slot fields or official Elemen CP are invalid.
- [x] Save/proposal reads ledger first via `latestUsableBlueprintDraft`.
- [x] `ajukan proposal slot X-Y` / comma slot commands select only requested ledger slots.
- [ ] Raw assistant prose parser becomes fallback only or is removed.
- [ ] Tests:
  - [ ] draft 30 creates ledger with 30 slots
  - [ ] `ajukan proposal slot 1-5` selects exactly 1-5
  - [ ] `simpan draft ini` does not parse audit prose
  - [ ] stale chat text cannot corrupt proposal

## Phase 5 — Proposal Flow Ownership

- [x] Add `proposal_plan.go`.
- [x] Create proposal plans from ledger for create-slot proposals.
- [x] Keep actual proposal creation/confirmation in app/backend transaction layer.
- [ ] Create proposal plans from DB slots for edits.
- [x] Ensure create vs edit distinction is explicit.
- [x] Ensure no delete plan exists.
- [ ] Tests:
  - [ ] existing slot request becomes edit proposal
  - [ ] new slot request becomes create proposal
  - [x] malformed data blocked by validators
  - [ ] no `proposalId` in discussion response

## Phase 6 — Suggested Actions

- [ ] Move structured suggested action parsing/sanitization into Blueprint Agent package.
- [ ] Agent-provided actions only; frontend remains passive.
- [ ] Max 3 actions.
- [ ] Command messages are chat commands only, not direct transactions.
- [ ] Tests for hidden block stripping and safe command filtering.

## Phase 7 — Route Integration

- [ ] Add `blueprint.Agent` construction in app.
- [ ] Route all kisi-kisi/blueprint chat intents to new agent.
  - [x] Initial route for non-proposal discussion/audit/draft modes.
- [ ] Preserve non-blueprint chat behavior.
- [ ] Confirm confirm/cancel proposal endpoints still work.
- [ ] End-to-end smoke:
  - [ ] draft 5
  - [ ] draft 30 then propose 1-5
  - [ ] audit DB
  - [ ] edit proposal from audit
  - [ ] confirm mutation
  - [ ] audit ulang reads DB fresh

## Phase 8 — Legacy Cleanup

- [ ] Use `rg` to identify unused old blueprint/kisi-kisi functions/files.
- [ ] Remove unused code paths; do not leave dormant duplicates.
- [ ] Remove obsolete prompt text from `agent_chat.go`.
- [ ] Remove obsolete parser/memory fallback if no longer needed.
- [ ] Delete or rewrite obsolete tests to target new Blueprint Agent.
- [ ] Run full verification.

## Phase 9 — Documentation + Memory

- [ ] Update `.ai/PROJECT_MEMORY.md` with Blueprint Agent architecture.
- [ ] Add ADR if gates met: new dedicated Blueprint Agent package + draft ledger architecture.
- [ ] Update `.ai/TASKS.md` with completion status.
- [ ] Document cleanup decisions.

## Final Verification

- [ ] `go test ./internal/app/...`
- [ ] `go build ./...`
- [ ] `npx tsc --noEmit --pretty false` if frontend touched
- [ ] `git diff --check`
- [ ] Docker backend rebuild + `/readyz` if backend behavior changed
