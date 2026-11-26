# Tasks — Morfoschools

## Current Phase: Phase 9 + 9.5 — IN AUDIT (worktrees, not merged)

Both phases are implemented in separate worktrees and pass go vet/build/test + tsc.
Reviewer audit (2026-05-19) flagged BLOCKERS in both. Neither is merge-ready.

### Worktrees
- `morfoschools-phase-9-exams` @ `8d55dc8` — **✅ ALL BLOCKERS FIXED** (committed); audit at `AUDIT_REPORT.md`
- `morfoschools-phase-9-5-blueprints-collab` @ `3f20707` — rebased on Phase 9 fix; **8 Tier 3 blockers remain**; audit at `AUDIT_REPORT.md`

### Phase 9 — BLOCKERS (must fix before merge)
- [x] **Gate window not enforced** on `GET /api/v1/exams/{id}/questions` — fixed in `questions.go:103` (callers without `exams:write` need exam published + open gate window)
- [x] **Update-exam can reassign to unassigned subject** without RBAC recheck — fixed in `exams.go:380`
- [x] **RBAC bypass on multiple writes**: publish/archive/restore, section update/delete, gate create/update/delete, all AI write tools — fixed via new `requireExamWriteAccess` / `requireExamSectionWriteAccess` / `requireExamGateWriteAccess` helpers in `exams.go`; AI tools use `checkExamWriteAccess` predicate at propose + execute layers
- [x] **Editing question options is silently dropped** — fixed in `questions.go:280`; PATCH now accepts `options[]` and atomically replaces inside transaction; adds duplicate-on-update check excluding self
- [x] **Option CRUD breaks MCQ/TF invariants** — fixed via new `validateOptionsAfterMutation` simulating post-state; wired into Create/Update/Delete handlers
- [x] **AI executors lack execute-layer dupe/RBAC/audit** — fixed in `ai_exam_tools.go`; new `checkExamWriteAccess` + `auditAI` (actor_type='ai_agent') wired into all three executors
- [x] **Gate update missing final window-ordering check** — fixed in `exam_gates.go:154`; loads existing row, validates merged `closes_at > opens_at`

### Phase 9.5 — BLOCKERS (Tier 3, security review required)
- [x] **AI authz bypass**: `capAnalyzeQuestionsToBlueprint`, `capAddBlueprintSlot`, `capGenerateQuestionForSlot` — fixed via new `ai_blueprint_access.go` (`checkAIExamAccess`, `checkAIBlueprintAccess`)
- [x] **Exam-scoped stimulus privacy broken** — fixed in `stimuli.go` list/get with parent-exam access gating
- [x] **Publish gate doesn't enforce strict-coverage blueprint** — fixed in `exams.go` publish handler; locks `exam_blueprints.status='locked'` in same tx
- [x] **Reverse-flow analyze tool returns wrong shape** — rewritten `capAnalyzeQuestionsToBlueprint` to ADR-0010 shape with `minConfidence`/`batchSize`/50-cap; `apply_blueprint_analysis` extended schema
- [x] **Stimulus lifecycle locks unimplemented** — added `stimulusContentLocked` predicate + `POST /api/v1/stimuli/{id}/sync-snapshot` endpoint
- [x] **Phase 9 retrofit incomplete** — `handleCreateExam` no longer subject-gated; only validates tenant membership
- [x] **Slot dupe guards insufficient** — added `checkBlueprintSlotDuplicate` (committed + in-flight + pending-batch)
- [x] **ShareDialog uses native `<select>`** — replaced with `SelectField`; visible label added

### Phase 9.5 — Continuity (after blockers fixed)
- [x] Fix useCRUD infinite loop (callbacks latched in refs); commit `2780cfa`
- [x] Normalize blueprint sheet button styling (h-9+text-white → h-8+token); commit `2780cfa`

### Phase 9.6/9.7/9.8 — Authoring UX evolution (in worktree, not merged)

9.6 (commit `c5d62d7`, ADR-0011): three-mode authoring (`quick`/`structured`/`akm`) — SUPERSEDED.

9.7 (commit `0a63d8e`, ADR-0012): replaced 3-mode with three orthogonal axes:
- `exams.uses_kisi_kisi` boolean (replaces authoring_mode)
- AKM detection from `exam_blueprints.blueprint_type`
- Universal stimulus axis on `exam_questions.stimulus_id` (XOR with group_id)
- @dnd-kit drag-and-drop reorder + group/section moves; slot binding preserved across DnD
- Migration 000017

9.7 follow-up (commit `54d083c`): inline accordion authoring rewrite
- Modal/sheet question form gone; click question row → inline accordion
- Contextual stimulus picker (location tells you scope)
- Three states for kisi-kisi toggle (off / on-no-template / on-with-template)
- New components in `frontend/src/components/exams/`
- Net delta: +247 / –1987 LOC (page file 1379 → 386)

9.8 (commit `2cc4334`): mandatory sections + reverse flow as default + inline kisi-kisi fields
- Migration 000018: section_id NOT NULL, backfill default "Section 1" for orphan exams/questions
- Auto-blueprint when kisi-kisi=ON without template (per-question slot creation)
- Section toolbar moved into each section card; "+ Tambah Section" full-width dashed button at bottom
- Last-section delete blocked (422 with structured fields)
- Kisi-Kisi subsection rendered inline in question accordion when toggle on
- AKM-aware field labels (Konten/Konteks/Proses Kognitif/Level 1-5)
- Template-bound slots: locked fields with tooltip; auto-blueprint slots: editable
- LoadKisiKisi simplified to small icon button next to toggle

### Next Session Decision Tree
1. **✅ Phase 9 blockers DONE** (commit `8d55dc8`)
2. **✅ Phase 9.5 rebased + Tier 3 blockers DONE** (commit `98dd4ec`)
3. **✅ Phase 9.6 → 9.7 → 9.8 UX evolution DONE** (commits `c5d62d7` → `0a63d8e` → `54d083c` → `2cc4334`)
4. **Browser smoke test** by user across the kisi-kisi flow at http://127.0.0.1:1666
5. **Address remaining UX feedback** if any
6. **Merge sequence**: Phase 9 first (`feature/phase-9-exams`), then Phase 9.5/9.6/9.7/9.8 (`feature/phase-9-5-blueprints-collab`)

### Deferred polish (not blockers)
- Group → section drag-drop end-to-end (PATCH /groups/{id} doesn't accept sectionId yet — soft no-op)
- In-app reverse-flow review screen (currently AI chat handles it)
- ESLint v9 migration (separate concern)
- In-canvas "✨ Generate via AI" button on empty slots (currently passive placeholder)

### Backlog (after Phase 9/9.5 merge)
- [ ] Phase 10: Exam Critical Path (take, autosave, submit, receipt)
- [ ] Phase 11: Teacher Operations (monitor, grading)
- [ ] Phase 12: AI Agent Runtime (continue from Phase 2 chatbot baseline)
- [ ] Tenant logo upload (R2/local)
- [ ] Consolidate `ToolRegistry` and `CapabilityRegistry`
- [ ] AI Phase 3: task states for long workflows (50 exam questions)

## In Progress
- [ ] Blueprint Agent cleanup and production smoke
  - [x] Deprecated action-plan runtime from normal kisi-kisi flow
  - [x] Removed action-plan backend runtime files and smoke scripts
  - [x] Removed legacy prose-based kisi-kisi draft/proposal builders
  - [x] Added JSON-first Blueprint Agent draft ledger + create proposal flow
  - [x] Merged into active existing project worktree and rebuilt on default dev ports
  - [ ] Browser smoke: draft → proposal → confirm → audit on `http://localhost:1666`
  - [ ] Move or simplify remaining active blueprint edit/audit app helpers after smoke confirms behavior

## Completed
- [x] Phase 0: .ai/ memory files, ADRs, AGENTS.md, standards
- [x] Phase 1: Docker Compose (6 services), migrations (6), backend skeleton, frontend skeleton
- [x] Phase 2: Auth/login/RBAC/session/CSRF, dev seed (7 users, roles, permissions)
- [x] Phase 3: Frontend shell (morfosis-studio: dark shell, 66px sidebar, floating card, AI chat panel)
- [x] Phase 4: Backend patterns (pagination, response helpers, RBAC helpers, tenant switch)
- [x] Phase 6: All Admin Modules (BE + FE) — Users, Tenants, Teachers, Students, Staff, Guardians
  - Composite create (user + profile in one request)
  - Teachers: multi-subject assignment
  - Students: optional class + guardian management
  - Role select (enum, not text)
  - Edit flows for all modules
- [x] Phase 7: Academic Structure (BE + FE) — Academic Years, Subjects, Class Sections, Teacher-Subject assignments
  - Grade level predefined (SD1-SMA12) + custom
  - Homeroom teacher select
  - Academic year select
- [x] Phase 8: Programs + Courses (BE + FE)
  - Programs: CRUD + sections + items + publish/archive
  - Courses: CRUD + publish/archive
  - Program sections with nested items (json_agg)
- [x] Phase 9.6 — Authoring Modes (ADR-0011, worktree `phase-9-5-blueprints-collab`) — **SUPERSEDED by 9.7 / ADR-0012 within 1 week of merge**
  - Migration 16: `exams.authoring_mode` (quick / structured / akm) + backfill from existing blueprints
  - Mode-aware question handlers: structured/akm require `blueprintSlotId`; downgrade to quick allowed only on draft (or platform admin) and surfaces a warning when slot bindings remain
  - New endpoints: `GET /api/v1/exams/{id}/slots-with-questions`, `POST /api/v1/exams/{id}/questions/from-slot`
  - Auto-set authoring_mode on `clone_blueprint_to_exam` (HTTP + AI executor) and on reverse-flow apply
  - Publish gate: quick bypasses kisi-kisi gate; structured honors `strict_coverage`; akm always strict
  - Frontend: single content area in /app/exams/[id], mode pill in header, ModeSwitchModal with three radio options, SlotFirstCanvas (slot cards + Tulis Soal / unlinked questions section)
  - AI capabilities: `set_authoring_mode`, `convert_questions_to_kisi_kisi` (high-level reverse-flow wrapper)
  - Tests: 6 new unit tests (`isValidAuthoringMode`, `isAdminOverrideRole`, mode requires/allows slot, draft-only transition, mode-immutable-after-publish)
  - **Why superseded:** AKM is structurally a property of the blueprint not the exam; `structured` and `akm` enum branches collapsed into the same handler logic; stimulus needed to be orthogonal so non-AKM exams can attach passages too. See ADR-0012 for the 3-axis replacement.
- [x] Phase 9.7 — Kisi-Kisi Toggle + Stimulus Axis (ADR-0012, supersedes ADR-0011, worktree `phase-9-5-blueprints-collab`)
  - Migration 17: drops `authoring_mode`, adds `exams.uses_kisi_kisi BOOLEAN` (backfilled from blueprint presence) + `exam_questions.stimulus_id UUID` + `stimulus_id XOR group_id` CHECK constraint
  - 3-axis model: kisi-kisi boolean toggle (replaces 3-mode discriminator) + AKM detection from `exam_blueprints.blueprint_type` (no exam-level AKM column) + universal stimulus axis (direct stimulus_id OR group-mediated)
  - Drag-and-drop: `@dnd-kit/core@6.1.0` + `@dnd-kit/sortable@8.0.0` + `@dnd-kit/utilities@3.2.2` (exact pins). New `POST /api/v1/exams/{id}/questions/move` atomic endpoint; slot binding (`blueprint_slot_id`) PRESERVED across moves — visual reorder is decoupled from pedagogical anchoring
  - Group CRUD: `POST /api/v1/exams/{id}/groups`, `PATCH /api/v1/groups/{id}` (name, sortOrder, stimulus reassign + resyncSnapshot), `DELETE /api/v1/groups/{id}` (draft-only)
  - AKM auto-grouping: when applying an AKM template (blueprint_type IN akm_*), `autoCreateAkmGroups` scans cloned slots for unique `stimulus_id` refs and pre-creates `exam_question_groups`. Best-effort; templates without stimulus pre-assignments fall through silently
  - Frontend: `KisiKisiToggle` replaces 3-radio `ModeSwitchModal` (deleted); SlotFirstCanvas rewritten with @dnd-kit + AKM-aware metadata labels (Konten/Konteks/Proses Kognitif/Level vs Cog/Diff) read from `blueprintType` in `/slots-with-questions`; AKM badge in page header derived from blueprint_type; stimulus picker in question form (radio: none / direct / group, mutex matching backend constraint)
  - AI tools: `set_authoring_mode` → renamed `set_uses_kisi_kisi` (`{examId, enabled}`); `clone_blueprint_to_exam` and `convert_questions_to_kisi_kisi` flip `uses_kisi_kisi=true` instead of rotating an enum
  - Stale `exam-blueprint-section.tsx` deleted alongside `mode-switch-modal.tsx` cleanup
  - Tests: `kisi_kisi_test.go` (6 tests covering RequiresSlotWhenKisiKisiOn, AllowsNoSlotWhenKisiKisiOff, DisableKisiKisi_DraftOnly, KisiKisiToggleImmutableAfterPublish, StimulusAndGroupMutuallyExclusive, MoveQuestion_PreservesSlotBinding)
  - Verification clean: go vet/build/test + tsc --noEmit + migration 000017 applied + /readyz 200
- [x] Phase 9.8 — Section-mandatory + inline kisi-kisi UX (worktree `phase-9-5-blueprints-collab`)
  - Migration 18: backfills a default "Section 1" for every exam without one, reassigns orphan questions/groups to the first section, then locks `exam_questions.section_id NOT NULL`
  - `handleCreateExam` now creates "Section 1" inside the same transaction as the exam row; response carries `defaultSectionId` so the frontend can land users on a usable empty surface
  - `handleDeleteExamSection` blocks delete when the candidate is the only remaining section (returns structured 422 with `fields.section`); when allowed, reassigns members to the first remaining section in one tx
  - Auto-blueprint + auto-slot path on `handleCreateQuestion`: when `uses_kisi_kisi=true` AND no `blueprintSlotId` supplied, helper `ensureExamBlueprint` creates an ad-hoc blueprint (curriculum=k13, blueprint_type=reguler, no template_id) and `appendBlueprintSlot` mints a slot carrying the inline kisi-kisi metadata. Replaces the old "must load template before authoring" gate
  - `handleUpdateQuestion` accepts inline kisi-kisi fields (`competencyCode`, `materi`, `indikator`, `cognitiveLevel`, `difficulty`, AKM dimensions) and writes them through to the bound slot in the same tx with a dedicated `exam_blueprints.slot_updated` audit event
  - `slots-with-questions` response carries `sourceTemplateId` so the frontend can lock metadata fields on template-cloned slots; `Question.slot` now embeds AKM dimensions + `fromTemplate` flag
  - Frontend canvas restructure: `SectionCard` gains pencil-icon edit + disabled-trash-when-only behaviour; old global toolbar removed; new full-width dashed `+ Tambah Section` CTA below all sections; per-section footer carries `+ Tambah Soal` and `+ Tambah Group`
  - `KisiKisiToggle` simplified to single pill ("Kisi-Kisi" filled vs ghost); `LoadKisiKisiButton` becomes a small `ClipboardPaste` icon button with tooltip; `LoadKisiKisiSheet` drops the "Generate dari Soal" card (inline KK fields replace it as the natural authoring path)
  - `QuestionAccordion` adds an inline `KisiKisiInline` subsection (KD / Materi / Indikator + Cognitive/Difficulty for reguler, Konten / Konteks / Proses Kognitif / Level 1–5 for AKM) gated on `usesKisiKisi`; fields lock with a `Lock` icon when `slotLockedFromTemplate=true`
  - Tests: `section_mandatory_test.go` (5 tests — CreateExam_AutoCreatesDefaultSection, DeleteSection_BlocksWhenLastSection, CreateQuestion_AutoCreatesBlueprintWhenKisiKisiOnAndNoBlueprintYet, CreateQuestion_AppendsSlotWhenKisiKisiOnAndNoTemplate, SlotPayloadHasMeta_EmptyShortCircuits)
  - Verification clean: go vet/build/test + tsc --noEmit + migration 000018 applied + /readyz 200
- [x] AI Chatbot Phase 1-2 (ADR-0006)
  - CapabilityRegistry + domain-routed tool injection
  - Structured ToolError envelopes with recovery hints
  - Self-correction protocol in system prompt
  - Multi-proposal confirmation flow
  - `morfoschools:data-changed` event for cross-component refresh
- [x] Email Reuse After Archive (ADR-0007)
  - Migration 12: partial unique index + `original_email` column
  - Cascade rules (profile→user up, user→profiles down)
  - Restore endpoints per module with 409 conflict resolution
  - Synthetic email format `archived+<uuid>@archived.morfoschools.local`

## UI Components Built
- [x] InputField (floating label, h-11, prefix icon)
- [x] SelectField (floating label dropdown, disabled support)
- [x] DatePicker (custom calendar, no native)
- [x] DateRangePicker (start/end range)
- [x] SearchInput (compact h-8, plain)
- [x] Button (primary=black, loading spinner)
- [x] RightPullSheet (no overlay, rounded-r-inherit)
- [x] ConfirmDialog (centered, destructive variant)
- [x] RowActions (portal dropdown, 3-dot)
- [x] Toast (border-l-4, tones)
- [x] Skeleton
- [x] Breadcrumb (dynamic, Home icon)
- [x] PageShell (sticky header, responsive)
- [x] AppShell (dark shell + floating card + AI chat push)
- [x] Sidebar (66px icon strip)
- [x] Topbar (breadcrumb + user + AI toggle)
- [x] MobileNav (bottom h-16, horizontal scroll)
- [x] AI Chat Panel (360px, model selector, attach menu, auto-resize)

## Key Decisions Made
- No native form validation (all server-side)
- Loading state on every async action
- System font stack (no Google Fonts)
- Portal for dropdowns (escape overflow)
- RightPullSheet without overlay (user can interact outside)
- AI Chat pushes content (not overlays)
- Composite create endpoints (user + profile + assignments)
- Programs as enrollment unit (ADR-0001)
- Score decoupling (ADR-0002)
- Enrollment persistence on class transfer (ADR-0003)
- Status + Result separation (ADR-0004)
- No structure locking (ADR-0005)

## Backend Architecture Refactor Standard — 2026-06-02

User explicitly corrected direction: backend refactor must optimize for perfect architecture, maintainability, and performance. Do not settle for app wrappers or incremental shrinking that leaves workflow responsibility in `backend/internal/app`.

Patokan:
- `app` = composition + HTTP adapters only.
- `modules` = product workflows + transaction services.
- `agents` = AI runtime/brains/proposal behavior.
- `domain` = pure rules.
- `platform` = infra helpers.

Next BE batches must prioritize deleting wrong-layer app workflow files by extracting real services with ports. Start with Blueprint Agent workflow service extraction, not more tiny app wrapper movement.

## Backend Architecture Refactor Completion Snapshot — 2026-06-04

- [x] App boundary reduced from ~80 Go files to 5 readable HTTP/composition boundary files:
  - `backend/internal/app/app.go`
  - `backend/internal/app/http_auth.go`
  - `backend/internal/app/http_ai.go`
  - `backend/internal/app/http_modules.go`
  - `backend/internal/app/app_http_test.go`
- [x] Final boundary naming established: `http_auth.go`, `http_ai.go`, `http_modules.go`.
- [x] Over-consolidated 2-file state was corrected back to 5 files for maintainability.
- [x] Direct app DB seam scan clean: no `QueryRowContext`, `QueryContext`, `ExecContext`, or `BeginTx` in `backend/internal/app`.
- [x] Reverse import scan clean: `modules`, `agents`, and `domain` do not import `internal/app`.
- [x] Verification clean after final boundary polish: targeted backend package tests, frontend `npx tsc --noEmit --pretty false`, and `git diff --check`.

Next backend work should not chase lower app file count. Continue only with real ownership extraction from `http_ai.go` / `http_modules.go` into `agents/*`, `modules/*`, `domain/*`, or `platform/*` when ownership is clear.

## Backend Architecture Refactor Post-Polish Snapshot — 2026-06-04

- [x] Completed post-boundary cleanup without reducing the final healthy 5-file app shape.
- [x] Removed remaining app pass-through/conversion shims where ownership was already clear:
  - exam agent validation/change shims removed from `http_ai.go`
  - collaboration role/access shims removed from `http_modules.go`
  - single-use exam auth adapter inlined at its only HTTP call site
  - unused slot validation shim deleted
  - blueprint create-slot args now alias the module-owned type
  - blueprint edit proposal path now builds module-owned args directly
- [x] Moved pure helpers to owning packages:
  - role membership predicate to `modules/identity`
  - string pointer value helper to `platform/textutil`
  - optional question fingerprint helpers to `domain/questions`
- [x] Added owner-package tests for moved/relied-upon behavior:
  - `modules/identity` role predicates
  - `platform/textutil` string helpers
  - `domain/questions` optional fingerprints
  - `domain/collaboration` access predicates
  - `agents/blueprint` slot payload mapping
- [x] Final verification clean after post-polish:
  - targeted backend Go package tests passed via Docker Go toolchain
  - frontend `npx tsc --noEmit --pretty false` passed
  - `git diff --check` passed
  - `backend/internal/app` remains exactly 5 Go files
  - direct app DB seam scan clean
  - reverse import scan clean

Stopping rule: Do not continue app-boundary polishing without a new explicit architecture target. Remaining `slotPayload` bridge helpers in app are acceptable HTTP DTO adapters unless a larger DTO ownership redesign is approved.

## 2026-06-08 — AI chat context compression reset/v0.1

- [x] Legacy AI agents reset; current chat agent is rebuilt minimally under `backend/internal/agents/chat`.
- [x] Backend semantic/deterministic thinking removed from active chat path: no backend scope filter, no regex memory extraction, no keyword routing.
- [x] AI chat is discussion-only for now; mutations/proposals/tools still disabled/rebuild-pending.
- [x] Context compression execution plan written at `docs/ai-context-compression-plan.md`.
- [x] Step 1 started: storage/runtime foundation for LLM-generated compressed context.
  - Added migration `backend/migrations/000038_ai_session_compressed_context.sql`.
  - Added `backend/internal/platform/airuntime/compressed_context.go`.
  - Extended `airuntime.MessageRow` with optional `ID`.
  - Added marker-based compression progress via `compressed_through_message_id`, not mutable counter.
  - Added bounded helper APIs for compression message loading.
- [x] Step 1 targeted verification passed:
  ```bash
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine \
    go test ./internal/platform/airuntime ./internal/app ./internal/agents/chat
  ```
- [ ] Step 1 remaining: optionally add focused airuntime tests with sqlmock/fake store if desired.
- [ ] Step 2 next: implement budget/split prompt builder with no-gap invariant and hard caps.

Non-negotiable: BACKEND TIDAK BOLEH MELAKUKAN DETERMINISTIK THINK. Backend may count/order/split by token/byte/message budget only; LLM owns memory compression and semantic decisions.

## 2026-06-08 — AI context compression architecture hardening

- [x] Promoted compression ordering from `(created_at, id)` tuple comparison to explicit `ai_messages.append_seq` operational marker.
- [x] Updated migration `000038_ai_session_compressed_context.sql` to add/backfill `append_seq`, sequence default, unique index, and `(session_id, append_seq)` index.
- [x] Reworked airuntime compression storage into a deeper seam: `backend/internal/platform/airuntime/compression_store.go`.
- [x] Compression store now owns exact compressed-context persistence, ownership-checked loading/counting, append-order loading, and monotonic marker save guard.
- [x] Updated `MessageRow` to carry `ID` and `AppendSeq`; message loading now orders by append order.
- [x] Added targeted airuntime tests for append-seq marker invariants.
- [x] Added ADR `0016-ai-context-compression-runtime.md` documenting LLM-authored compressed memory and append-order runtime marker.
- [x] Updated `docs/ai-context-compression-plan.md` to reflect append-seq, deeper runtime seam, and exact Step 1 architecture.
- [x] Verification passed:
  ```bash
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine \
    go test ./internal/platform/airuntime ./internal/app ./internal/agents/chat
  ```

## 2026-06-08 — AI chat agent runnable with context compression

- [x] Implemented mature discussion chat agent runtime:
  - `backend/internal/agents/chat/budget.go`
  - `backend/internal/agents/chat/prompts.go`
  - `backend/internal/agents/chat/compression.go`
  - `backend/internal/agents/chat/maintenance.go`
- [x] Wired `/api/v1/ai/chat` to:
  - append user message with returned ID
  - load LLM-authored compressed context
  - load recent raw transcript by append order and hard caps
  - include compressed context + recent raw transcript in chat prompt
  - append assistant response with returned ID
  - run synchronous best-effort compression maintenance after chat
  - return `contextMaintenance` metadata
- [x] Compression semantics:
  - LLM compressor only; backend does not extract facts or classify meaning
  - trigger by message count or estimated prompt token threshold
  - compressor timeout 5s
  - compressor failure records redacted error and never fails chat
  - marker saves are append_seq-monotonic
- [x] Frontend AI panel accepts `contextMaintenance` and shows subtle status text; no compression chat bubble.
- [x] Backend rebuilt and migration `000038_ai_session_compressed_context.sql` applied in dev DB.
- [x] DB verified:
  - `ai_messages.append_seq BIGINT NOT NULL`
  - `ai_sessions.compressed_*` fields present
- [x] Automated verification passed:
  ```bash
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine \
    go test ./internal/agents/chat ./internal/app ./internal/platform/airuntime ./internal/platform/ai
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine \
    sh -c 'go test ./... && go vet ./...'
  docker compose exec frontend sh -lc 'cd /app && npx tsc --noEmit --pretty false'
  git diff --check
  ```
- [x] Live smoke passed against `http://localhost:18080`:
  - `POST /api/v1/ai/chat` returns 200
  - memory smoke: user says `namaku Bayu`, later asks `siapa namaku?`, assistant replies `Bayu.`

Still intentionally unavailable:
- write/proposal/mutation tools after reset
- backend semantic memory extraction
- backend deterministic scope/intent classification

## 2026-06-08 — AI chat authenticated actor context

- [x] AI chat now receives verified logged-in actor facts in `MorfoschoolsActiveContext`:
  - user id, display name, email, platform-admin flag
  - effective tenant id/name/code
  - role slugs from auth middleware
  - active teacher profile when present
  - active teacher subject assignments from `teacher_subjects`
  - active teaching assignments from `teaching_assignments` when present
- [x] Implemented in identity module, not as backend semantic thinking:
  - `backend/internal/modules/identity/actor_context.go`
  - `backend/internal/modules/identity/actor_context_test.go`
- [x] Wired into chat prompt request:
  - `backend/internal/app/http_ai_chat.go`
  - `backend/internal/agents/chat/types.go`
  - `backend/internal/agents/chat/prompts.go`
- [x] Dev seed now creates a real teacher profile + Matematika subject assignment for `teacher@morfoschools.local`:
  - `backend/internal/platform/devseed/devseed.go`
- [x] Live smoke passed as `teacher@morfoschools.local`:
  ```txt
  Aku login sebagai siapa dan role-ku apa? Kalau aku guru, aku guru mapel apa?
  → Kamu login sebagai Guru Demo dengan role guru dan mengajar mapel Matematika.
  ```
- [x] Verification passed:
  ```bash
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine \
    go test ./internal/platform/devseed ./internal/modules/identity ./internal/agents/chat ./internal/app ./internal/platform/airuntime ./internal/platform/ai
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine \
    sh -c 'go test ./... && go vet ./...'
  docker compose up -d --build backend
  ```

## 2026-06-08 — AI provider empty-response hardening

- [x] Diagnosed `ai_error` / `AI service unavailable` request `req-39182d0e25b2584a`.
- [x] Root cause in backend logs:
  ```txt
  ai chat agent failed error="empty provider response: "
  ```
- [x] Hardened `backend/internal/platform/ai/client.go` so OpenAI-compatible 2xx responses with empty direct choice content or empty SSE content are treated as `ErrEmptyProviderResponse` and retried with short backoff.
- [x] Added regression tests in `backend/internal/platform/ai/client_test.go` for:
  - direct JSON `choices[0].message.content` whitespace-only
  - SSE stream with no actual content before `[DONE]`
- [x] Verification passed:
  ```bash
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine \
    go test ./internal/platform/ai -run 'TestDoChatRequestTreats' -count=1
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine \
    go test ./internal/platform/ai ./internal/agents/chat ./internal/app ./internal/platform/airuntime ./internal/modules/identity
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine \
    sh -c 'go test ./... && go vet ./...'
  docker compose up -d --build backend
  ```
- [x] Live smoke after rebuild passed:
  ```txt
  POST /api/v1/ai/chat -> 200 OK
  Kamu login sebagai Guru Demo, guru mapel Matematika.
  ```

## 2026-06-08 — AI chat table full-view modal

- [x] Added full-view modal support for markdown tables rendered in the AI chat panel.
- [x] Each chat table now shows a compact toolbar with table dimensions and a `Lihat penuh` button.
- [x] The full-view modal uses a body portal, close button, backdrop click, Escape close, sticky table header, and wider scrollable table surface.
- [x] Implemented in:
  ```txt
  frontend/src/components/layout/ai-chat-panel.tsx
  ```
- [x] Verification passed:
  ```bash
  docker compose exec frontend sh -lc 'cd /app && npx tsc --noEmit --pretty false'
  git diff --check
  curl -fsSI http://localhost:1666
  ```

## 2026-06-08 — AI chat table modal header/wrapping fix

- [x] Fixed full-view chat table modal header transparency by giving sticky `<thead>` and `<th>` cells opaque `bg-[var(--card)]` backgrounds.
- [x] Changed full-view table to `w-full table-fixed` so it fills modal width.
- [x] Enabled wrapped table content in the modal with `whitespace-normal break-words` on headers/cells.
- [x] Verification passed:
  ```bash
  docker compose exec frontend sh -lc 'cd /app && npx tsc --noEmit --pretty false'
  git diff --check
  ```

## 2026-06-08 — AI chat table smart column sizing

- [x] Improved full-view chat table modal column sizing.
- [x] Removed equal-width `table-fixed` behavior for the popup table.
- [x] Added heuristic `colgroup` widths:
  - narrow columns for `No`, `Level`, `Cognitive`, `Difficulty`, `Kode/KD/CP`, `Tipe/Bentuk`, etc.
  - wider columns for narrative fields such as `Materi`, `Indikator`, `Deskripsi`, `TP`, `Kompetensi`, `Question/Pertanyaan`, notes/summary.
- [x] Kept wrapped content with `break-words` and opaque sticky header.
- [x] Verification passed:
  ```bash
  docker compose exec frontend sh -lc 'cd /app && npx tsc --noEmit --pretty false'
  git diff --check
  ```

## 2026-06-08 — AI chat table parser + lag fix

- [x] Fixed markdown table parsing when math formulas contain pipe characters, e.g. conditional probability `P(A\|B)` / `P(A | B)`.
- [x] Extracted table parsing/column sizing helpers to:
  ```txt
  frontend/src/components/layout/ai-chat-table-utils.ts
  ```
- [x] Added regression tests for escaped and unescaped conditional-probability pipes so `Indikator Soal` and trailing `C4` level columns no longer shift.
- [x] Reduced AI chat lag by:
  - lazy-mounting the full table modal only when opened
  - memoizing rendered message content per message
  - stabilizing `sendMessage` callback so typing in the textarea does not re-render every existing message bubble
- [x] Verification passed:
  ```bash
  docker compose exec frontend sh -lc 'cd /app && npx vitest run src/components/layout/ai-chat-table-utils.test.ts --environment node'
  docker compose exec frontend sh -lc 'cd /app && npx tsc --noEmit --pretty false'
  git diff --check
  ```
- Note: default Vitest jsdom mode is still blocked because the frontend container lacks the `jsdom` package; the new table utility test is pure and passed under `--environment node`.

## 2026-06-09 — AI chat loose markdown table rows

- [x] Retried/fixed table collection for loose markdown rows that miss a trailing pipe or even miss the leading pipe after a long rendered table.
- [x] `collectMarkdownTableLines(...)` now keeps likely table data rows in the same block and supports continuation lines for broken math/bold formulas.
- [x] Regression now covers row 45 without trailing `|` and row 46 without leading `|`, preventing later rows from falling outside the rendered table.
- [x] Verification passed:
  ```bash
  docker compose exec frontend sh -lc 'cd /app && npx vitest run src/components/layout/ai-chat-table-utils.test.ts --environment node'
  docker compose exec frontend sh -lc 'cd /app && npx tsc --noEmit --pretty false'
  git diff --check
  ```

## 2026-06-09 — Blueprint Agent V0 discussion context

- [x] Started fresh Blueprint Agent rebuild in the active `main` workspace under:
  ```txt
  backend/internal/agents/blueprint/
  ```
- [x] Kept reset invariant: V0 is discussion-only, does not create/update/delete/save/confirm data, and does not use backend keyword intent routing.
- [x] `POST /api/v1/ai/chat` now uses the Blueprint Agent when an active `examId` is present, based on factual page context, not message keyword semantics.
- [x] Blueprint Agent receives verified DB/page facts via `BlueprintActiveContext`:
  - active exam ID
  - exam blueprint header when present
  - exam blueprint slots from DB when present
  - authenticated actor context
  - compressed context + recent raw transcript
- [x] Output budget for Blueprint Agent starts at `15_000` tokens to reduce cutoff risk for long kisi-kisi tables.
- [x] Verification passed:
  ```bash
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine go test ./internal/agents/blueprint
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine go test ./internal/app
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine go test ./internal/agents/chat ./internal/agents/blueprint ./internal/app ./internal/modules/blueprints ./internal/domain/blueprints ./internal/platform/airuntime ./internal/platform/ai
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine go build ./cmd/api
  docker compose up -d --build backend
  curl -fsS http://localhost:18080/readyz
  git diff --check
  ```
- [x] Live smoke passed as `teacher@morfoschools.local` on an exam page with active `examId` and no blueprint:
  ```txt
  POST /api/v1/ai/chat -> 200 OK
  Belum, exam ini belum memiliki kisi-kisi.
  ```

## 2026-06-09 — AI agent orchestration implementation plan

- [x] Paused further Blueprint Agent coding for design discussion.
- [x] Created a new branch in the same repository folder, not a new worktree:
  ```txt
  plan/ai-agent-orchestration-blueprint-exam
  ```
- [x] Added implementation plan:
  ```txt
  docs/ai-agent-orchestration-implementation-plan.md
  ```
- [x] Plan records the intended architecture:
  - separate agents for orchestrator, blueprint, exam, question, stimulus
  - LLM orchestrator chooses delegation
  - backend never keyword-routes semantics
  - Blueprint Agent owns Kurikulum Merdeka kisi-kisi behavior and uses curriculum/blueprint tools for exact facts
  - read tools before proposal/write tools
  - write flows remain proposal + confirm + transaction + audit

## 2026-06-09 — Blueprint Agent standardization plan

- [x] Added discussion-first standardization plan focused on quality before tools/writes:
  ```txt
  docs/blueprint-agent-standardization-plan.md
  ```
- [x] Plan prioritizes low teacher effort and consistent high-quality kisi-kisi aligned to Kurikulum Merdeka.
- [x] Clarified Phase 1 tool scope: only read-only `get CP` and `get existing kisi-kisi` are needed early to prevent hallucination and reduce teacher burden.
- [x] Added TP ABCD guidance specific to assessment/kisi-kisi:
  - A/B required in practice
  - C strongly recommended for context/stimulus
  - D useful but should not be forced awkwardly
  - one dominant measurable behavior per kisi-kisi row
  - broad/compound TP should be split into assessment-ready rows
- [x] Added output hygiene/source discipline to prevent UI artifacts such as `Vvisualize`, CSS snippets, widget tokens, and noisy unofficial citations from leaking into teacher-facing answers.

## 2026-06-09 — Agent orchestration disabled for chat stability

- [x] User requested disabling agents to allow discussion without specialist delegation after repeated Blueprint provider empty responses.
- [x] `/api/v1/ai/chat` now uses the general discussion-only Chat Agent directly again:
  ```txt
  user -> chat agent -> response
  ```
- [x] Orchestrator/Blueprint code was later removed from the active backend after user requested a simpler single-call chat model.
- [x] Live smoke passed for 50-row kisi-kisi discussion:
  ```txt
  status=200
  seconds=21
  agent metadata absent
  orchestration metadata absent
  rows_detected=50
  max=50
  ```
- [x] Verification passed:
  ```bash
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine sh -c 'gofmt -w internal/app/http_ai_chat.go && go test ./internal/agents/chat ./internal/app ./internal/platform/airuntime ./internal/platform/ai'
  docker compose up -d --build backend
  curl -fsS http://localhost:18080/readyz
  git diff --check
  ```

## 2026-06-20 — Reset AI chat to clean fast streaming chatbot

- [x] User requested full reset to earliest clean chatbot behavior: no active tools, no hidden planning, no skill packs, no quality review, no hidden draft/repair lifecycle.
- [x] Active stream path is now:
  ```txt
  prepareAIChatTurn -> chatagent.BuildMessages -> provider stream=true -> SSE delta -> persist -> context maintenance
  ```
- [x] Removed active `planning_context` stage and `runAIReadToolPlanning` invocation from:
  ```txt
  backend/internal/app/http_ai_chat.go
  ```
- [x] Removed hidden quality-review branch from active chat stream.
- [x] Deleted newly-added prompt files:
  ```txt
  backend/internal/agents/chat/kisi_kisi_inline_quality_gate.go
  backend/internal/agents/chat/kisi_kisi_quality_review.go
  ```
- [x] Removed unused active-chat tool/skill code after cleanup scan:
  ```txt
  backend/internal/app/ai_read_tools.go
  backend/internal/app/http_ai_exam_context.go
  backend/internal/agents/chat/kisi_kisi_skill.go
  ```
- [x] Removed exam-specific quality/tool prompt injection from `chatagent.BuildMessages`; active chat now no longer injects `MandatoryExamPageAuthoringQualityGuard`, `VerifiedExamPageContext`, read-tool instructions, or kisi-kisi skill prompts.
- [x] Updated chat tests to assert clean chatbot prompt does not include exam/tool/skill prompt artifacts.
- [x] Reduced chat budgets for fast default behavior:
  ```txt
  AI_CHAT_MAX_OUTPUT_TOKENS default 8192
  AI_CHAT_RECENT_TARGET_TOKENS default 4000
  AI_CHAT_RECENT_HARD_CAP_TOKENS default 6000
  AI_CHAT_RECENT_HARD_CAP_MESSAGES default 40
  ```
- [x] Smoke-tested simple chat after cleanup: no planning stage, direct provider streaming, estimated prompt tokens reduced to ~957, first visible delta around ~7s in current provider conditions.
- [x] Aggressive first-agent cleanup after user clarified it is okay to touch related features:
  - removed legacy agent packages:
    ```txt
    backend/internal/agents/blueprint/
    backend/internal/agents/exam/
    backend/internal/agents/orchestrator/
    backend/internal/agents/runtime/
    ```
  - active agents package now contains only:
    ```txt
    backend/internal/agents/chat/
    ```
  - removed disabled/stale AI route adapters:
    ```txt
    backend/internal/app/http_ai.go
    backend/internal/app/http_ai_blueprint_agent.go
    backend/internal/app/http_ai_classifier.go
    backend/internal/app/http_ai_context.go
    backend/internal/app/http_ai_exam_workflows.go
    backend/internal/app/http_ai_proposals.go
    backend/internal/app/http_modules_blueprints_ai.go
    ```
  - removed `/api/v1/ai/confirm`, `/api/v1/ai/cancel`, and blueprint slot AI edit route registration.
  - frontend cleanup: removed AI proposal confirmation UI/code paths from AI panel and exam detail slot actions; removed `aiEditExamBlueprintSlot` and `confirmAgentProposal` API helpers.
  - removed stale agent docs/test docs for orchestration/proposal flows.
- [x] Verified after aggressive cleanup:
  ```bash
  go test ./...
  docker compose exec frontend sh -lc 'cd /app && npx tsc --noEmit --pretty false'
  docker compose up -d --build backend frontend
  curl -fsS http://localhost:18080/readyz
  git diff --check
  ```
- [x] Smoke-tested clean chat stream after cleanup: no planning stage, estimated prompt tokens ~957, first visible delta ~9s in current provider conditions.

## 2026-06-20 — LLM quality-review pass for kisi-kisi drafts

- [x] Added hidden LLM reviewer prompt:
  ```txt
  backend/internal/agents/chat/kisi_kisi_quality_review.go
  ```
- [x] Added planner support for:
  ```json
  {"qualityReview":"kisi_kisi"}
  ```
  when the LLM planner selects `kisi_kisi_create` for create/draft/revise/audit quality turns.
- [x] Added runtime marker:
  ```txt
  KisiKisiQualityReviewRequested: true
  ```
  to trigger the quality pass without backend keyword/intent routing.
- [x] Updated stream path for review-requested turns:
  ```txt
  hidden draft LLM call -> hidden quality-review/repair LLM call -> backend SSE deltas for repaired final answer
  ```
- [x] Reviewer repairs:
  - full `Fase E`, not `E`
  - compact CP/Elemen labels, not bare Elemen
  - practical ABCD TP
  - authentic C4-C6
  - form/score alignment
  - phase/topic fidelity
  - clean Markdown/no UI artifacts
  - no saved/imported/direct-import claims
- [x] Added SSE status stage:
  ```txt
  Mengecek kualitas TP, CP, dan format kisi-kisi...
  ```
- [x] Verified backend tests, backend rebuild, `/readyz`, and `git diff --check`.
- [x] Debugged user report where prompt `exams ini adalah untuk kelas 10, buatkan 50 kisi-kisi` still produced bad kisi-kisi. Root cause confirmed in debug dumps: hidden planning failed repeatedly with `empty_choice_content`, so final prompt had only `ReadOnlyToolPlanningStatus: unavailable` and did not include `KisiKisiCreateSkill`, `ReadOnlyToolResults`, or quality-review marker.
- [x] Changed planner-unavailable fallback to fail closed for high-stakes educational artifacts: when planning/context/skill/review is unavailable, final LLM is instructed not to generate a full kisi-kisi/blueprint from assumptions; it should ask user to retry or offer only a small clearly-labeled illustrative sample.
- [x] Debugged second user report where review-enabled request failed with `AI service unavailable`. Root cause confirmed: skill, CP read tools, and `KisiKisiQualityReviewRequested` were present, but hidden draft generation used non-stream `Complete()` for a long 50-row artifact and provider/proxy returned `[502]: fetch connect timeout` after ~179s.
- [x] Changed hidden draft generation and hidden quality-review repair from non-stream `Complete()` to provider streaming internally. Deltas are swallowed during hidden draft/review and only the repaired final answer is emitted to user-visible SSE.
- [x] Added hidden lifecycle heartbeat statuses every ~10s during draft/review:
  ```txt
  Menyusun draft kisi-kisi...
  Merapikan format akhir kisi-kisi...
  ```
- [x] Smoke-tested 3-row generation: planner selected skill/review, CP tool results were present, quality-review stage ran, final deltas streamed, and output had Fase E + compact CP labels + practical ABCD-style TP.
- [x] Debugged third user report: review-pass UX felt non-streaming because final user-visible deltas were withheld until hidden draft (~178s) + hidden review (~166s) finished; first visible delta arrived at ~364s.
- [x] Switched chat stream quality strategy from hidden draft-review-final to one-pass visible streaming with an inline LLM quality gate:
  ```txt
  backend/internal/agents/chat/kisi_kisi_inline_quality_gate.go
  ```
  Planner `qualityReview: "kisi_kisi"` now attaches `KisiKisiInlineQualityGatePrompt()` instead of the hidden review marker.
- [x] The old hidden review helper remains available but is no longer triggered by planner qualityReview in normal chat stream.
- [x] Smoke-tested 3-row prompt after change: no hidden `quality_review` stage, user-visible deltas streamed in the main provider stream; first visible delta dropped from ~364s to ~90s in current provider conditions (still dominated by planning + provider first-token latency).
- [ ] Follow-up: hidden planner can still be slow/fail with provider empty response; best production fix is explicit UI/capability request for generate-kisi-kisi so backend can skip planner for this UI action without semantic keyword routing.

## 2026-06-18 — Kisi-kisi presentation/Markdown contract hardening

- [x] User reported generated output still used overly decorative Markdown/table UI artifacts and unsafe "ready/import" language.
- [x] Tightened `KisiKisiCreateSkill` v2.6:
  - clean plain Markdown only
  - no emojis in headings/body
  - no UI artifacts like `Tabel`, `Lihat penuh`, `4 kolom`, `6 baris`, `rows`, `columns`
  - no blank lines between table rows
  - one compact Markdown table for kisi-kisi rows
  - normal Markdown summary tables only
  - no claim that draft was saved/imported/created/ready for direct import
  - safer closing: reviewable draft requiring ATP/semester/policy review
- [x] Tightened CP/Elemen compactness:
  - row-level compact CP/sub-CP labels
  - do not repeat full general CP sentence across many rows
- [x] Tightened weak TP rejection:
  - reject `mengingat/mengidentifikasi/menentukan/menghitung/menjelaskan X` unless expanded with condition + product + criterion
- [x] Reinforced exam page guard with clean Markdown/no artifact/no import claim rules.
- [x] Verified backend tests, backend rebuild, `/readyz`, and `git diff --check`.

## 2026-06-18 — Kisi-kisi TP ABCD hardening

- [x] User confirmed generated kisi-kisi still had weak TP quality despite improved columns/CP phase.
- [x] Tightened `KisiKisiCreateSkill` v2.5:
  - TP must be practical ABCD, not merely Audience + Behavior
  - Condition/stimulus/context is mandatory for teacher-ready TP
  - Degree/quality criterion must be included with varied criteria, not repeated generic `dengan tepat`
  - invalid if TP only says `Peserta didik dapat menentukan/menghitung/menjelaskan X`
  - TP should not be weaker or less specific than indicator
  - C4-C6 TP must include reasoning/comparison/criteria/evidence/justification/design choice/evaluation basis
  - added bad/good examples for barisan aritmetika, bunga tunggal, and bunga tunggal vs majemuk
- [x] Reinforced exam page guard with concise ABCD sentence pattern.
- [x] Verified backend tests, backend rebuild, `/readyz`, and `git diff --check`.

## 2026-06-17 — Kisi-kisi CP fidelity hardening

- [x] Inspected latest debug prompt and confirmed both `KisiKisiCreateSkill` and `ReadOnlyToolResults` were present, including Matematika Fase E/F CP previews.
- [x] Root cause of poor output: model followed table columns but still mixed phase/topic quality and weakened CP/TP, not missing skill attachment.
- [x] Tightened `KisiKisiCreateSkill` v2.4:
  - when user/class gives phase, use only matching CP phase from tool facts
  - Kelas 10 => Fase E; do not use Fase F topics unless explicitly requested as pengayaan
  - Fase column must say `Fase E`, not just `E`
  - CP/Elemen must include Elemen + compact CP/sub-CP phrase, not bare Elemen only
  - TP should start with audience (`Peserta didik dapat ...`) and measurable behavior
  - avoid weak verbs like `menjelaskan cara`
  - keep Fase E Matematika material within verified Fase E CP topics
- [x] Reinforced exam page guard with the same phase fidelity and CP/Elemen quality instructions.
- [x] Verified backend tests, backend rebuild, `/readyz`, and `git diff --check`.

## 2026-06-17 — AI chat status UX and kisi-kisi output contract tightening

- [x] Reworded runtime status SSE messages to be more user-friendly:
  ```txt
  Menyiapkan percakapan...
  Membaca konteks halaman...
  Menyiapkan data pendukung...
  AI sedang mulai menyusun jawaban...
  Menyimpan jawaban...
  Merapikan konteks percakapan...
  ```
- [x] Updated frontend AI panel to clear status text as soon as the first `delta` arrives, so "AI sedang mulai menyusun jawaban" does not remain visible while streaming content is already showing.
- [x] Tightened `KisiKisiCreateSkill` with strict output contract v2.3:
  - full Morfoschools columns are mandatory unless user explicitly asks for shortened format
  - do not output reduced table with only `No, Elemen, CP Ringkas, TP, Materi, Indikator, Level, Bentuk`
  - do not omit `Fase`, `No. Soal`, `Skor`, assessment header, or post-table summary
- [x] Reinforced exam-page quality guard with same required table format.
- [x] Verified backend tests, frontend typecheck, `git diff --check`, backend/frontend rebuild, and `/readyz`.

## 2026-06-17 — AI chat runtime status and timing instrumentation

- [x] Added SSE `status` events for runtime stages without semantic backend routing:
  ```txt
  preparing -> building_prompt -> planning_context -> generating -> saving -> maintenance
  ```
- [x] Added per-turn timing metrics emitted in final `done` event and backend logs:
  ```txt
  prepareMs, buildPromptMs, readToolPlanningAndExecutionMs, providerFirstDeltaMs,
  firstDeltaTotalMs, providerStreamMs, persistAssistantMs, contextMaintenanceMs,
  estimatedPromptTokens, totalMs
  ```
- [x] Updated frontend AI panel to show `status` messages before first assistant delta so the UI no longer appears frozen during planning/prefill.
- [x] Kept boundary intact: backend reports runtime stage/duration only; it does not inspect message keywords or choose intent/skill/tool semantically.
- [x] Smoke test confirmed status events and timings. Example result for short exam-page turn:
  ```txt
  readToolPlanningAndExecutionMs=3499
  providerFirstDeltaMs=8886
  firstDeltaTotalMs=12396
  estimatedPromptTokens=1921
  totalMs=12612
  ```
- [x] Verified backend tests, frontend typecheck, `git diff --check`, backend/frontend rebuild, and `/readyz`.

## 2026-06-17 — CP context fallback for missing exam grade/fase

- [x] Diagnosed `get_cp_context_summary` returning `missing` for active exam despite Matematika CP existing: active exam has subject configured but `grade_level` is blank, so exact phase resolution cannot choose Fase E/F.
- [x] Updated factual CP context loader to return both:
  - exact `context` from `EnsureExamCurriculumContext`
  - `availableCPForSubject` list containing all local active CP references for the exam subject, with phase, CP preview, and element previews
- [x] This preserves the boundary: backend does not choose a phase semantically when grade/fase is missing; it exposes factual available CP references and instructs LLM to ask/label assumptions.
- [x] Confirmed DB has full Matematika Fase F element CP previews: Bilangan, Aljabar, Pengukuran, Geometri, Analisis Data dan Peluang, Kalkulus.
- [x] Verified backend tests, `git diff --check`, backend rebuild, and `/readyz`.

## 2026-06-17 — CP access prompt and planning retry hardening

- [x] Confirmed directly in DB that Matematika Fase E CP data exists for the active exam context:
  ```txt
  curriculum_cp_references subject_code=matematika phase=e
  curriculum_cp_elements: Bilangan, Aljabar, Pengukuran, Geometri, Analisis Data dan Peluang, Kalkulus
  ```
- [x] Hardened AI prompts so final response does not claim Morfoschools has no CP data/database access merely because tool results are absent in the current prompt.
- [x] Improved planning-unavailable message to distinguish "not fetched in this turn" from "not available in system".
- [x] Added one automatic retry for hidden read-tool planning failures/invalid JSON before falling back to unavailable status.
- [x] Verified backend tests, `git diff --check`, backend rebuild, and `/readyz`.

## 2026-06-17 — AI read-tool planning failure UX guard

- [x] Diagnosed chat response that said "mohon tunggu" then did nothing: hidden read-tool planning failed with provider empty response, so no read-only tools were executed; final LLM only saw tool availability in page context and incorrectly promised a future tool fetch.
- [x] Added runtime fallback system message when read-tool planning fails or returns invalid JSON:
  ```txt
  ReadOnlyToolPlanningStatus: unavailable
  ```
  instructing final LLM to answer with available context/assumptions and never say "mohon tunggu" or claim it will fetch tools in the same response.
- [x] Updated main chat system prompt to clarify final visible response cannot call read-only tools; if tool results are absent/unavailable, answer directly with available context or state missing facts.
- [x] Verified current DB has CP data for Matematika Fase E and F; current exam title `Matematika 10-1` maps by title to Fase E if grade metadata remains blank.
- [x] Verified backend tests, `git diff --check`, backend rebuild, and `/readyz`.

## 2026-06-17 — Kisi-kisi phase-aware cognitive distribution

- [x] Updated auditable kisi-kisi skill prompt to recognize that each Kurikulum Merdeka Fase needs a different cognitive-level spread.
- [x] Added recommended default C1-C6 ranges for Fase A, B, C, D, E, and F.
- [x] Clarified ranges are guidance, not fake precision; CP, assessment purpose, or teacher instruction can override with explanation.
- [x] Added self-check that cognitive distribution must match detected Fase rather than generic HOTS ratio.
- [x] Verified backend tests, `git diff --check`, backend rebuild, and `/readyz`.

## 2026-06-17 — Kisi-kisi skill pack v2 Sonnet audit merge

- [x] Audited Sonnet-recommended kisi-kisi skill prompt and merged relevant guidance into Morfoschools skill pack.
- [x] Updated auditable skill file:
  ```txt
  backend/internal/agents/chat/kisi_kisi_skill.go
  ```
- [x] Added Kurikulum Merdeka alignment: Fase mapping, Elemen examples, CP-vs-TP guidance, ATP coherence, assessment type handling, and P5 redirect.
- [x] Added assessment header and expanded required columns:
  ```txt
  No | Fase | CP/Elemen | TP | Materi Pokok | Indikator Soal | Level Kognitif | Bentuk Soal | No. Soal | Skor
  ```
- [x] Adopted Sonnet's ABCD guidance but tuned it for Morfoschools long-table usability: Audience + measurable Behavior required, Condition strongly required via TP/indicator, Degree included when useful without forcing verbose repeated phrasing on every row.
- [x] Added stronger cognitive-level/form/score taxonomy and post-table distribution summary requirements.
- [x] Verified backend tests, frontend typecheck, `git diff --check`, backend rebuild, and `/readyz`.

## 2026-06-17 — Kisi-kisi create skill pack

- [x] Added auditable dedicated kisi-kisi creation skill prompt at:
  ```txt
  backend/internal/agents/chat/kisi_kisi_skill.go
  ```
- [x] Skill covers required columns, TP/indicator standards, cognitive-level alignment, form/score rules, distribution guidance, and silent self-check.
- [x] Updated hidden read-tool planning to support LLM-selected skill packs:
  ```json
  {"skillPacks":["kisi_kisi_create"],"toolCalls":[]}
  ```
- [x] Backend does not keyword-route create requests; LLM planning decides when to attach `kisi_kisi_create`, backend only attaches the named prompt pack.
- [x] Smoke confirmed final stream prompt contains `KisiKisiCreateSkill` for a create kisi-kisi request.
- [x] Verified backend tests, frontend typecheck, `git diff --check`, backend rebuild, and `/readyz`.

## 2026-06-17 — AI first-token latency reduction

- [x] Diagnosed slow first visible answer after MCP-style tools: hidden tool-planning call was using the full chat prompt/recent transcript, causing 10k-16k prompt-token planning requests before final stream could start.
- [x] Changed read-tool planning to use a compact planning prompt only:
  - available read-only tool instructions
  - active page/route/exam id
  - current user message
- [x] Reduced planning max output from `1200` to `500` tokens.
- [x] Sent SSE `ready` immediately after chat turn preparation, before hidden tool planning, so UI gets immediate stream acknowledgement.
- [x] Reduced/defaulted recent transcript caps for faster prefill:
  ```txt
  AI_CHAT_RECENT_TARGET_TOKENS=8000
  AI_CHAT_RECENT_HARD_CAP_TOKENS=12000
  AI_CHAT_RECENT_HARD_CAP_MESSAGES=80
  ```
- [x] Rebuilt backend and verified `/readyz`.

## 2026-06-10 — AI chat MCP-style read-only factual tools

- [x] Added first internal MCP-style/read-tool loop for stream-only chat.
- [x] Kept user-visible chat stream-only; added a short hidden LLM planning call only to let the LLM choose read-only factual tools.
- [x] Backend remains runtime/executor only: validates active tenant/exam, executes read-only DB fetches, paginates/limits results, and returns factual JSON.
- [x] Added read-only tools:
  - `get_current_exam`
  - `get_cp_context_summary`
  - `get_current_kisi_kisi_summary`
  - `get_current_kisi_kisi_rows`
- [x] Changed `VerifiedExamPageContext` from full eager injection to compact page/tool context, reducing default upfront exam context.
- [x] Tool results are appended as `ReadOnlyToolResults JSON` and therefore included in final prompt debug dumps.
- [x] Smoke confirmed LLM planner requested exam, CP, summary, and rows for an audit request; final streamed answer completed with tool results present.
- [x] Compacted row tool payload to table-relevant fields only to reduce final prompt size.
- [x] Verified backend tests, frontend typecheck, `git diff --check`, backend rebuild, and `/readyz`.

## 2026-06-10 — AI chat long-output cap fix

- [x] Diagnosed 50 kisi-kisi generation stopping at row 28 from debug dump:
  ```txt
  completion_tokens = 15000
  maxTokens = 15000
  content tail cut mid-row 28
  ```
- [x] Root cause: app-level `ChatMaxOutputTokens` cap, not provider stream failure/RTO.
- [x] Raised default chat output cap from `15_000` to `30_000` and made it configurable:
  ```txt
  AI_CHAT_MAX_OUTPUT_TOKENS=30000
  ```
- [x] Added compose env wiring and rebuilt backend with the higher cap.
- [x] Verified backend tests, `git diff --check`, backend rebuild, and `/readyz`.

## 2026-06-10 — AI chat stream-only foundation

- [x] Removed the non-stream chat endpoint from active routing:
  ```txt
  POST /api/v1/ai/chat
  ```
- [x] Active chat endpoint is now stream-only:
  ```txt
  POST /api/v1/ai/chat/stream
  ```
- [x] Removed non-stream `handleAIChat` and `Agent.Handle` path; Chat Agent no longer has a non-stream completion UX path.
- [x] Updated remaining frontend caller (`inline-magic-popover`) to use `/api/v1/ai/chat/stream`; repo now has no frontend/backend references to `/api/v1/ai/chat` without `/stream`.
- [x] Kept provider non-stream utility only for lower-level tasks such as compression/provider calls, not chat UX.
- [x] Live stream-only smoke passed: received `ready`, `delta`, and `done` events with persisted assistant response.
- [x] Verified backend tests, frontend typecheck, `git diff --check`, backend rebuild, and `/readyz`.

## 2026-06-10 — AI chat architecture cleanup after streaming

- [x] Consolidated duplicated non-stream/stream chat setup into one `prepareAIChatTurn` path:
  - auth-derived tenant
  - session resolve/create
  - user message persistence
  - compressed context load
  - recent transcript trim
  - authenticated actor context
  - verified exam page context
  - chat request construction
- [x] Removed obsolete `suggestedActions` from the non-stream chat JSON response; active chat is now discussion-only.
- [x] Kept chat agent package lean: prompt/message builder, budgets, compression maintenance, and no orchestrator/tool/semantic router.
- [x] Verified backend tests, frontend typecheck, `git diff --check`, backend rebuild, and `/readyz`.

## 2026-06-10 — AI chat streaming foundation

- [x] Added OpenAI-compatible streaming client foundation:
  ```txt
  backend/internal/platform/ai/client.go
  ```
  New path uses `stream: true`, parses SSE `data:` chunks, forwards deltas, persists final content, and still writes debug prompt dumps.
- [x] Added backend SSE endpoint:
  ```txt
  POST /api/v1/ai/chat/stream
  ```
  Events:
  ```txt
  ready { sessionId }
  delta { content }
  done  { sessionId, tokensUsed, contextMaintenance }
  error { code, message }
  ```
- [x] Frontend AI chat panel now calls `/api/v1/ai/chat/stream` and renders assistant text incrementally as deltas arrive.
- [x] Kept `/api/v1/ai/chat` as non-stream JSON fallback.
- [x] Live smoke passed with real provider: received `ready`, many `delta`, and `done` SSE events.
- [x] Verified backend tests, frontend typecheck, `git diff --check`, backend rebuild, and `/readyz`.

## 2026-06-10 — AI chat runtime reliability / no-RTO baseline

- [x] Raised long-generation timeout alignment to 10 minutes across active chat path:
  - provider HTTP client: `AI_CHAT_HTTP_TIMEOUT_SECONDS` default `600`
  - backend HTTP server write timeout: `HTTP_WRITE_TIMEOUT_SECONDS` default `600`
  - frontend AI chat AbortController timeout: `600_000ms`
- [x] Rationale: quality includes reliable long answers; app should behave closer to pi.dev/ChatGPT for large audit/draft generations instead of failing at 60s/180s.
- [x] Verified backend tests, frontend typecheck, `git diff --check`, backend rebuild, and `/readyz`.
- [ ] Future best-practice improvement: add streaming chat so long generations render progressively rather than waiting for full completion.

## 2026-06-09 — AI prompt debug dump + verified exam page context

- [x] Enabled current backend debug mode with:
  ```bash
  AI_DEBUG_DUMP=true AI_DEBUG_DUMP_DIR=/tmp/morfoschools-ai-debug docker compose up -d --build backend
  ```
- [x] Every LLM call now writes both JSON and readable prompt markdown when debug is enabled:
  ```txt
  /tmp/morfoschools-ai-debug/<debug-id>-00-request.json
  /tmp/morfoschools-ai-debug/<debug-id>-00-prompt.md
  ```
- [x] The request JSON includes actual `messages`, `promptText`, model, temperature, max tokens, and sanitized provider metadata. API keys are not written.
- [x] Exams page chat now injects verified factual context from DB:
  - exam id/title/description/type/status
  - subject id/name/code when present
  - grade level when present
  - uses_kisi_kisi, max/passing score
  - question/section counts
  - existing blueprint/kisi-kisi header when present
  - existing blueprint slots when present
  - curriculum/CP context including phase/status/elements/warnings when available
- [x] Live debug smoke passed: prompt file contained `MandatoryExamPageAuthoringQualityGuard` and `VerifiedExamPageContext JSON` with exam title and curriculum warning.

## 2026-06-09 — Simplified exam quality prompt in general chat

- [x] Removed the unused experimental agent packages and adapters from the active codebase:
  ```txt
  backend/internal/agents/orchestrator/
  backend/internal/agents/blueprint/
  backend/internal/app/http_ai_blueprint_agent.go
  backend/internal/app/http_ai_orchestrator_agent.go
  ```
- [x] Removed the temporary frontend orchestration badge/metadata plumbing.
- [x] Kept `/api/v1/ai/chat` as a single-call general discussion agent for speed and reliability.
- [x] Added mandatory exam authoring standard directly into Chat Agent prompts whenever the current route is an exams page (`/app/exams` or `/app/exams/{id}`):
  - kisi-kisi quality
  - CP fidelity and draft/unverified labeling
  - TP ABCD assessment-ready guidance
  - measurable indicator standard
  - cognitive-level alignment
  - output hygiene/no mutation claims
- [x] Rationale: prefer quality and teacher convenience over token minimization; provider/system caching can optimize repeated stable prompt text later.
- [x] Adjusted trigger after clarification: route/page context is the guard. An incidental `activeEntities.examId` outside exams pages does not inject the exam guard.

## 2026-06-09 — Orchestrator V0 + Blueprint standardization slice (removed)

- [x] Implemented LLM-driven Orchestrator V0 under:
  ```txt
  backend/internal/agents/orchestrator/
  ```
- [x] `POST /api/v1/ai/chat` now asks the orchestrator LLM for strict JSON decision before specialist handling.
- [x] Backend validates only the structured decision shape and known agent names; it does not inspect message keywords to choose Blueprint Agent.
- [x] Blueprint Agent now includes versioned production standard text:
  ```txt
  backend/internal/agents/blueprint/authoring_standard.go
  ```
- [x] Phase-1 read facts for Blueprint Agent are available through context loading:
  - existing kisi-kisi/slots via `BlueprintActiveContext`
  - CP/curriculum context via `CurriculumContext` using exam subject/grade when an active `examId` exists
- [x] Chat HTTP response now exposes orchestration metadata for inspection:
  ```json
  {"agent":"blueprint","orchestration":{"kind":"delegate","targetAgent":"blueprint"}}
  ```
- [x] Frontend chat bubble shows a visible badge for delegated specialist turns:
  ```txt
  Orchestrated → Blueprint Agent
  ```
- [x] Live smoke passed as teacher on an exam page:
  ```txt
  agent: blueprint
  orchestration.targetAgent: blueprint
  content labels CP as draft/unverified when official CP is unavailable
  ```
- [x] Verification passed:
  ```bash
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine go test ./internal/agents/orchestrator ./internal/agents/blueprint
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine go test ./internal/app
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine go test ./internal/agents/chat ./internal/agents/orchestrator ./internal/agents/blueprint ./internal/app ./internal/modules/blueprints ./internal/modules/curriculum ./internal/modules/exams ./internal/platform/airuntime ./internal/platform/ai
  docker run --rm -v "$PWD/backend:/src" -w /src golang:1.26-alpine go build ./cmd/api
  docker compose exec frontend sh -lc 'cd /app && npx tsc --noEmit --pretty false'
  docker compose up -d --build backend
  curl -fsS http://localhost:18080/readyz
  git diff --check
  ```

## 2026-06-20 — AI chat first-token latency pass
- [x] Investigated slow first visible delta after clean streaming reset. Backend preparation remained fast (~4-8ms); latency was provider/model prelude before normal `content` delta.
- [x] Added fast-chat provider option for OpenAI-compatible reasoning gateways:
  ```txt
  reasoning_effort=minimal
  ```
  configurable via:
  ```txt
  AI_CHAT_REASONING_EFFORT
  ```
- [x] Reduced default clean-chat max output budget:
  ```txt
  AI_CHAT_MAX_OUTPUT_TOKENS: 8192 -> 2048
  ```
- [x] Changed docker default model for local clean chat:
  ```txt
  AI_MODEL: MORFOSCHOOLS -> PLANNER
  ```
- [x] Updated current dev teacher AI setting to `PLANNER` for latency smoke.
- [x] Verification:
  ```bash
  go test ./internal/app ./internal/agents/chat ./internal/platform/ai
  docker compose up -d --build backend
  curl -fsS http://localhost:18080/readyz
  git diff --check
  ```
- [x] Smoke results:
  - MORFOSCHOOLS + reasoning/minimal: first visible delta improved to ~4.2s.
  - PLANNER: first visible delta improved to ~1.5s.

## 2026-06-20 — Clean chat foundation latency hardening
- [x] Rebuilt default clean-chat foundation without semantic short-message hacks:
  - shortened the global system prompt substantially;
  - removed default wording that encouraged careful reasoning / artifact-heavy behavior;
  - compacted active actor context sent to the model;
  - kept one universal request path for all clean chat messages.
- [x] Added provider-stream observability:
  ```txt
  providerFirstEventMs
  providerFirstContentMs
  providerPreludeEvents
  providerReasoningPreludeEvents
  providerEmptyPreludeEvents
  providerModel
  streamMetrics
  ```
- [x] Forced provider stream request toward unbuffered SSE behavior:
  ```txt
  Accept: text/event-stream
  Accept-Encoding: identity
  Cache-Control: no-cache
  DisableCompression: true
  ```
- [x] Verified targeted backend tests pass.
- [x] Current benchmark with MORFOSCHOOLS after foundation cleanup:
  ```txt
  estimatedPromptTokens: ~292
  prepareMs: 2-7ms
  buildPromptMs: 0ms
  providerModel: xiaomi/mimo-v2.5-20260422
  providerFirstEventMs: ~2.3s-4.5s
  providerFirstContentMs / firstDeltaTotalMs: ~2.5s-5.7s
  ```
- [x] Important finding: after prompt/context cleanup, remaining latency is mostly before provider's first SSE data event or provider empty prelude events, not backend prompt construction.

## 2026-06-20 — Provider reasoning stream exposed
- [x] Added provider-supplied reasoning streaming as separate SSE event:
  ```txt
  event: reasoning_delta
  data: {"content":"..."}
  ```
- [x] Backend remains a proxy only; it does not generate or infer reasoning.
- [x] Frontend renders assistant `reasoningContent` in a collapsible Thinking block, separate from final answer content.
- [x] Updated stream metrics to count OpenRouter/Xiaomi `reasoning` field as reasoning prelude in addition to `reasoning_content`.
- [x] Verification:
  ```bash
  go test ./internal/app ./internal/agents/chat ./internal/platform/ai
  docker compose exec frontend sh -lc 'cd /app && npx tsc --noEmit --pretty false'
  docker compose up -d --build backend frontend
  curl -fsS http://localhost:18080/readyz
  git diff --check
  ```
- [x] Smoke confirmed reasoning deltas stream before final content when provider emits them. Current MORFOSCHOOLS/Xiaomi still starts provider event at ~4.6s in the sample; displaying reasoning improves transparency but does not remove provider first-event latency.

## 2026-07-15 — AI question-content tools (skill `soal`)
- [x] Domain: `exams.ListExamItemsForAI` (2 query totals, ItemOrderBy ordinal) + `exams.WriteQuestionsByAI` (bulk one-tx content write: content+hash+norm, correct_answer, explanation, options replace; `exam.questions.ai_written` audit; tenant-scoped `NULLIF` guards).
- [x] Tools: `get_questions` (baca konten+opsi+kunci, filter positions, status lengkap via `ContentComplete`, fenced `<data_sistem>`) dan `write_questions` (mutating, idempotent via auditedToolRegistry).
- [x] Guards: draft-only exam; bentuk soal mengikuti `question_type` baris (ValidatePayload); overwrite butuh `overwrite=true` eksplisit; short_answer wajib kunci; dedup konten intra-batch + terhadap baris lain (hash, in-memory); batch cap 100; akses via `resolveExamAccess`; exam id tidak pernah ditranskripsi model (shared `resolveTargetExam`).
- [x] Skill `soal.md` (alur worklist → draft → persetujuan → save sekali; aturan mutu per bentuk; keselarasan indikator/level/bentuk; anti-mengarang fakta); cross-ref dari `kisi_kisi.md` §8.
- [x] Tests: 9 unit tests fake-store (fill, overwrite guard, type validation, non-draft, unknown position, missing key, dup batch, format ordinal/status, filter positions).
- [x] `go build` + `go vet` + `go test ./internal/...` + gofmt hijau; deployed, healthz 200.
- Ditunda: append baris konten-baru via AI (alur produk = buat baris kisi dulu via `create_blueprint_slots`, lalu isi — sudah tercakup komposisi tool); rubric JSONB (pedoman penskoran lewat `explanation`).

## 2026-07-15 — Tool `group_questions` (soal ber-stimulus / AKM)
- [x] Domain `exams.GroupQuestionsByAI`: satu tx — insert stimulus exam-scoped ('text', parent_exam_id) + `exam_question_groups` (group_type 'stimulus', snapshot title/body, display_order via `NextSectionPosition`) + set `group_id` anggota (`ANY($::uuid[])`, sort_order anggota TIDAK diubah → penomoran stabil); re-validasi dalam tx (semua baris ada, ungrouped, satu section); audit `exam.questions.ai_grouped`.
- [x] `AIQuestionItem` + query kini bawa SectionID/GroupID/GroupTitle (LEFT JOIN groups); `get_questions` menampilkan `Grup: «judul»`.
- [x] Tool guard: min 2 / max 20 anggota, stimulus title+content wajib, draft-only (helper `draftExamGate` dipakai write+group), tolak nomor sudah ber-grup / lintas section.
- [x] Skill `soal.md` §7 grouping: stimulus tidak disalin ke content anggota; sumber tidak boleh dikarang; draft→persetujuan dulu.
- [x] 5 unit test baru (sukses, already-grouped, mixed-section, <2 anggota, label grup di get_questions). Build+vet+test+gofmt hijau; deployed healthz 200.
- Ditunda: ungroup/edit stimulus via AI (guru pakai editor); grup tanpa stimulus (standalone) — belum ada use case agent.

## 2026-07-15 — Stimulus per-soal di `write_questions`
- [x] `AIQuestionWrite.Stimulus *AIStimulus`: dalam tx yang sama — insert stimulus exam-scoped + set `exam_questions.stimulus_id` dengan `AND group_id IS NULL` (invariant stimulus-XOR-grup ditegakkan di SQL; RowsAffected 0 = error).
- [x] `AIQuestionItem` bawa StimulusID/StimulusTitle (LEFT JOIN stimuli); `get_questions` menampilkan `Stimulus: «judul»` (atau `Grup: «…»` bila ber-grup).
- [x] Tool: field `stimulus {title, content, source?}` per item; guard tool-layer tolak stimulus pada baris ber-grup; skill §2 & §7 direvisi (stimulus panjang → field stimulus, bukan ditempel di content; jangan mengarang source).
- [x] Stimulus lama yang tergantikan dibiarkan orphan (ponytail: tidak ada usage trigger di questions; guru bisa arsip via UI).
- [x] 3 unit test baru (attach, tolak di baris ber-grup, label di get_questions) — total 17. Build+vet+test+gofmt hijau; deployed healthz 200.

## 2026-07-15 — Tool `create_questions` (soal langsung tanpa kisi-kisi)
- [x] Domain `exams.CreateQuestionsByAI`: satu tx — append baris konten-saja (spek NULL, sesuai ADR-0017 principle 3/8) ke section pertama; posisi via `NextSectionPosition`; reuse `InsertQuestion`/`InsertQuestionOptions`/`FirstSectionID`; stimulus per item opsional; scoring_mode 'correct_all'; audit `exam.questions.ai_created`.
- [x] Tool: `question_type` per item (normalisasi label Indonesia), bobot default PG/BS/Isian=5 Uraian=10, ValidatePayload, kunci wajib utk Isian, dedup intra-batch + vs existing, draft-only, cap 100.
- [x] Skill `soal.md` §1: dua jalur menambah nomor (ber-kisi → create_blueprint_slots+write_questions; tanpa kisi → create_questions; jangan paksa guru bikin kisi); deskripsi write_questions diselaraskan.
- [x] 3 unit test baru (append + default poin/type, tolak type tak dikenal, tolak duplikat vs existing) — total 20. Build+vet+test+gofmt hijau; deployed healthz 200.
- Catatan: exam buatan `create_exam` selalu uses_kisi_kisi=true → publish akan menampilkan warning spek (non-blocking) bila semua soal tanpa kisi; perilaku sesuai desain (warning, bukan blokir).

## 2026-07-15 — Live smoke non-kisi flow + fix stimulus-XOR-grup
- [x] Smoke test live DB permanen (`exams/ai_smoke_live_test.go`, gated `AISMOKE_DSN`, skip default): CreateExamByAI → CreateQuestionsByAI (MC+opsi+stimulus, essay; spek NULL diverifikasi) → ListExamItemsForAI → WriteQuestionsByAI → GroupQuestionsByAI; scratch exam dibersihkan (verified 0 sisa).
- [x] **Bug tertangkap smoke**: constraint DB `exam_questions_stimulus_xor_group_chk` (000016) — grouping baris ber-stimulus per-soal meledak 23514. Fix dua lapis: tool layer tolak dengan pesan actionable (lepas stimulus dulu / pindahkan ke stimulus grup); domain count-query kini `AND stimulus_id IS NULL`.
- [x] Unit test tolak-stimulus (total 21); smoke PASS; full suite hijau; deployed healthz 200.
- Catatan: jalur UI `question_move_service` kemungkinan punya bug laten yang sama (move soal ber-stimulus ke grup → 23514 mentah, bukan 422) — belum diperbaiki, di luar scope AI tools.

## 2026-07-15 — Fix bug laten move + gate draft yang asimetris
- [x] **Move 23514 → 422**: `MoveQuestion` service kini pre-check `stimulus_id IS NOT NULL` saat target group di-set → typed `ErrStimulusGroupConflict`; `HandleMoveQuestion` memetakan ke 422 `{"groupId": "Question carries its own stimulus; detach it before adding to a group"}`. Diverifikasi live di smoke test (sebelumnya constraint mentah).
- [x] **Snapshot-freeze invariant ditegakkan**: migration 000015 mendokumentasikan snapshot grup "Locked once the parent exam is published", tapi hanya DELETE grup yang di-gate. Helper baru `Handler.RequireDraftExam` (409 invalid_state) dipasang di `HandleCreateQuestionGroup`, `HandleUpdateQuestionGroup` (termasuk edit snapshot inline/resync/promote), dan `HandleMoveQuestion`. Sebelumnya konten stimulus exam TERPUBLIKASI bisa diubah via API (UI menyembunyikan, API tidak).
- [x] Diverifikasi: jalur create question (XOR + validasi group/section/stimulus) dan PATCH question (merged-state XOR via LoadQuestionStimulusGroup) sudah rapat — tidak diubah.
- [x] Smoke live diperluas (MoveQuestion conflict path); build+vet+test+gofmt hijau; deployed healthz 200; scratch data bersih.
- Tidak diubah (produk, bukan bug): PATCH konten question pada exam published masih diizinkan (tercatat sejak audit; putuskan terpisah bila mau dikunci).

## 2026-07-15 — Fix: UI tidak refresh setelah AI menyimpan soal
- [x] Root cause: panel chat & magic button tidak pernah dispatch `morfoschools:data-changed` setelah turn AI selesai — halaman exam/canvas hanya refetch lewat event itu, jadi mutasi AI (save kisi, write/create/group questions) tersimpan di DB tapi UI basi sampai manual refresh.
- [x] Fix 2 titik: `ai-chat-panel.tsx` (SSE `done` handler) dan `inline-magic-popover.tsx` (setelah stream selesai) kini dispatch `morfoschools:data-changed` — unconditional per turn (satu refetch ringan per turn; benar selalu > heuristik "BERHASIL").
- [x] `tsc --noEmit` bersih; frontend dev server hot-reload (bind mount) — tidak perlu rebuild.

## 2026-07-15 — Magic button dirombak: silent, scoped, tools nyata
- [x] **Bug fatal ditemukan**: aksi per-soal & grup dispatch event `morfoschools:question-magic-open` yang TIDAK punya listener (sisa reset legacy agents) — no-op total; prompt lain masih menyebut tools mati (create_question, batch_create_questions, bulk_apply_question_kisi_kisi, create_stimulus_block, find_similar_questions).
- [x] Backend: `deriveAIScopeKey(route, active)` — route "magic" → scope `magic:exam:<id>` (sesi tersembunyi, tidak menyentuh panel chat); `ResolveOrCreateSession` reuse satu sesi magic per scope (tidak menumpuk per klik); `enrichMagicFocus` (http_ai_chat_focus.go) menerjemahkan questionId/slotId/groupId → `fokusSoalNomor`/`fokusGrupNomor` (model tidak pernah pegang UUID); skill soal §1 menyebut kunci fokus itu.
- [x] Frontend `inline-magic-popover.tsx` rewrite: silent run (tanpa open-panel/turn events; route "magic"); loader "thinking" dari event SSE nyata (status/reasoning/delta → label progres, konten tidak pernah ditampilkan); trigger button spin saat jalan meski popover ditutup; state done ✓ auto-close; error inline + retry.
- [x] Semua command ditulis ulang ke kontrak tool saat ini + preamble MAGIC_CONTRACT (klik = persetujuan; eksekusi tool giliran ini juga; hanya sentuh nomor fokus). Command yang mustahil dihapus jujur: convert tipe (ErrFilledRowTypeChange), edit stimulus grup & tambah-soal-ke-grup-existing (belum ada tool), audit duplikat (read-only, dead tool).
- [x] tsc bersih; backend build+vet+test hijau; deployed healthz 200. Belum: E2E klik magic per-soal (butuh LLM live) — milik user.

## 2026-07-15 — Fix: tabel dari agent tampil sebagai pipa Markdown mentah
- [x] Root cause dua sisi: kolom konten kanonik = HTML TipTap (RenderedContent merender HTML, fallback plain-text = escaped `<p>`), tapi agent menulis Markdown → pipa mentah. DAN editor TipTap tidak punya table extension → tabel HTML pun akan HILANG saat guru mengedit.
- [x] FE: install @tiptap/extension-table{,-row,-header,-cell}@^2.27.2 (via docker exec, volume node_modules); wire ke RichEditor + styling border tabel di editor & RenderedContent.
- [x] Agent: kontrak format baru — skill soal §1b "Format konten (WAJIB)": draft di chat boleh Markdown, payload tool (content/explanation/stimulus) WAJIB HTML sederhana (<p>/<br>/<strong>/<ul>/<table>), matematika tetap $...$, opsi & kunci teks polos; deskripsi parameter content/stimulus_content di write/create/group tools ditegaskan "BUKAN Markdown".
- [x] tsc (dalam container) bersih; backend build+test hijau; deployed healthz 200.
- Catatan: baris lama yang terlanjur berisi Markdown tidak dimigrasi — tulis ulang via magic "Perbaiki redaksi" atau edit manual.

## 2026-07-15 — Magic loader: live reasoning ticker 2 baris
- [x] Footer popover saat running kini menampilkan tail reasoning live (state `reasoningTail`, buffer slice(-360)): jendela fix 2 baris (`h-[2.6em] overflow-hidden`, flex-col justify-end → token terbaru selalu terlihat), tanpa scrollbar; idle/done kembali ke teks statis. tsc bersih.

## 2026-07-15 — Fix: tombol quick-send acak di bawah jawaban chat
- [x] Root cause: `extractSuggestedChatCommands` punya fallback `quotedRe` — SEMBARANG teks berkutip di jawaban asisten (judul, "Pilihan Ganda", nama CP) dijadikan tombol quick-send brand besar yang tidak nyambung. Fix: hanya pola undangan eksplisit (`ketik/balas/klik/ketuk/tekan/pilih: "..."`, max 60 char) yang menjadi tombol; fallback kutipan dihapus. tsc bersih.

## 2026-07-15 — Fix: author tidak bisa hard-delete exam (403 subject gate)
- [x] Root cause rantai: `create_exam` AI me-resolve mapel by name TANPA cek penugasan guru → exam milik author dengan subject yang tidak ditugaskan padanya → SEMUA lifecycle (publish/archive/hard-delete/restore) 403 "You can only author exams for subjects assigned to you" (RequireExamWriteAccess) — author terkunci dari exam-nya sendiri. Diverifikasi di DB pada exam cacc8f87 (assigned=f).
- [x] Fix 1 — owner bypass: helper baru `RequireExamLifecycleAccess` (access.go): pemilik exam SELALU boleh lifecycle (lifecycle mengelola milik sendiri, bukan mengklaim mapel baru; penugasan bisa dicabut belakangan — exam tidak boleh terdampar). Non-owner tetap lewat subject gate. Dipasang di 4 handler lifecycle.
- [x] Fix 2 — create_exam AI: `SubjectAllowed` (delegasi ke `TeacherSubjectAllowed`, ekstraksi dari CheckTeacherSubjectAccess) — mapel yang tidak ditugaskan TIDAK dilampirkan; ujian dibuat tanpa mapel + note "(kamu tidak ditugaskan pada mapel X...)". Gate create/update (klaim mapel) tidak diubah.
- [x] Test baru TestCreateExamUnassignedSubjectCreatesWithoutSubject; build+vet+test hijau; deployed healthz 200. Exam cacc8f87 kini bisa dihapus pemiliknya.

## 2026-07-15 — Fix: agent buta identitas exam aktif
- [x] Root cause: ActiveContext hanya memuat `examId` (UUID opak) — model tidak tahu judul/mapel/kelas exam aktif, jadi bertanya "mapel apa? kelas berapa?" padahal halaman sudah jelas.
- [x] `enrichMagicFocus` diperluas (jalan untuk SEMUA turn, chat & magic): bila ada exam aktif, embed `examTitle`/`examSubject`/`examGradeLevel`/`examStatus`/`examUsesKisiKisi` ke ActiveContext (query tenant-scoped LEFT JOIN subjects).
- [x] Skill: soal §1 & kisi_kisi §2 — JANGAN menanyakan mapel/kelas yang sudah ada di ActiveContext; fase diturunkan dari kelas.
- [x] Build+test hijau; backend recreated, healthz 200.

## 2026-07-15 — Fix: grouping deadlock + agent bikin kisi-kisi padahal diminta tanpa
- [x] **Bug 1 (guard saya sendiri terlalu keras)**: model menulis stimulus lewat field `stimulus` item pertama lalu memanggil `group_questions` → ditolak (XOR stimulus/grup) → model TIDAK punya tool untuk melepas stimulus → halusinasi `update_question` (tool tidak ada) → hasil akhir: 3 soal tidak ter-grup, stimulus nyangkut di soal pertama. Fix akar: `GroupQuestionsByAI` kini MENYERAP stimulus per-soal anggota (`SET group_id=$1, stimulus_id=NULL`) alih-alih menolak; mengembalikan `absorbed` count; tool melaporkan "N stimulus per-soal digantikan". Guard XOR tetap utuh untuk jalur lain (write_questions ke baris ber-grup, MoveQuestion) — diverifikasi live.
- [x] **Bug 2**: guru minta "tanpa kisi-kisi" tapi agent tetap `create_blueprint_slots` + menampilkan tabel kisi (diperparah `examUsesKisiKisi` yang baru saya tambahkan ke ActiveContext). Fix skill soal §1: permintaan eksplisit guru MENANG atas flag; "tanpa kisi-kisi" → `create_questions` saja, dilarang memanggil create_blueprint_slots/menampilkan tabel kisi.
- [x] Skill §7 grouping: urutan wajib 2 langkah — buat/isi anggota TANPA field stimulus, lalu `group_questions` bawa stimulus bersama; disebutkan absorb otomatis bila terlanjur.
- [x] Test: `TestGroupQuestionsAbsorbsPerItemStimulus` (gantikan test penolakan); smoke live diperluas (absorb + move-conflict pada baris standalone ber-stimulus) — PASS; build+vet+gofmt+suite hijau; deployed healthz 200.

## 2026-07-15 — Hapus soal TIDAK lagi menghapus kisi-kisinya
- [x] Perubahan perilaku `DELETE /api/v1/questions/{id}` (`DeleteQuestionContent`): baris BER-SPEK kisi-kisi → hanya konten yang dibuang (content='', hash/norm/explanation/correct_answer/rubric NULL, options dihapus; correct_count kembali 0 via trigger) → nomor, poin, dan spek tetap sebagai slot kosong siap ditulis ulang; respons `{"status":"content_cleared"}` + audit `questions.content_cleared`. Baris TANPA spek (soal polos) → row dihapus seperti semula (`{"status":"deleted"}`).
- [x] Menghapus NOMOR tetap eksplisit & terpisah: tab kisi-kisi / `delete_blueprint_slot` (deskripsi tool dipertegas: hapus spek+soal sekaligus; jangan dipakai bila guru hanya ingin isi soal dibuang). Skill soal §8: ganti isi soal = write_questions overwrite, bukan delete.
- [x] Konsistensi: konstanta kanonik baru `blueprints.HasKisiSpec` (pola ItemOrderBy) menggantikan 3 predikat duplikat (IsTemplateSlotLocked, FindExams kisi-count, toggle warning update_handler); kolomnya DISAMAKAN dengan proyeksi `slot` di questions_read_handler (cp_element_id/elemen_cp/TP/materi_pokok/indikator_soal/cognitive_level/competency_code) supaya UI dan semantik hapus tidak bisa berbeda; FE memakai sinyal yang sama (`q.slot`).
- [x] FE: dialog canvas kini "Hapus isi soal ini?" + penjelasan nomor & kisi-kisi tetap ada (dan tetap "Hapus soal?" untuk soal tanpa kisi); toast menyesuaikan.
- [x] Smoke live baru `TestLiveSmokeDeleteQuestionKeepsKisiKisiSlot` (spek tetap, konten+opsi bersih, correct_count 0) + jalur spek-less delete — PASS; build+vet+gofmt+suite+tsc hijau; deployed healthz 200.

## 2026-07-15 — Deep inspect exams+blueprints: 8 perbaikan
- [x] **Totals drift (bug nyata, terverifikasi di DB: stored 8 vs aktual 5)**: `LoadExamBlueprint` kini menghitung totalSlots/totalPoints LIVE dari exam_questions (subquery) — kolom cache `total_slots/total_points` tak bisa lagi bohong; writer yang lupa recompute (create/delete soal polos, AI create_questions) tidak berdampak. Recompute-writer lama dibiarkan (harmless).
- [x] **Export template**: baris TANPA spek ikut terekspor jadi slot kosong + posisi pakai sort_order mentah (tidak unik, salah urut multi-section) → kini filter `HasKisiSpec` + `row_number() OVER (ItemOrderBy) - 1`.
- [x] **Status efektif locked**: `ResolveExamBlueprint`/`ResolveExamSlotParent` melaporkan 'locked' bila exam non-draft (published ATAU archived) — menutup celah exam yang diarsipkan dari draft (blueprint masih 'draft') tetap bisa dimutasi via rute slot & tools AI; semua consumer kebagian tanpa ubah call site. `EnsureExamBlueprintWithTitle` menolak membuat blueprint baru pada exam non-draft (celah ensureWritableBlueprint).
- [x] **Gate struktural draft-only**: hapus soal (`exam_responses` CASCADE!) + hapus opsi + tambah soal + tambah opsi kini `RequireDraftExam` — exam published/archived 409. Edit redaksi (PATCH content/opsi) SENGAJA tetap boleh (belum ada unpublish; jangan sandera guru dari typo) — garis kebijakan: struktur beku setelah publish, redaksi tetap bisa.
- [x] **Restore membuka kunci blueprint**: published→archived→restore dulu meninggalkan blueprint 'locked' selamanya (kisi draft tak bisa diedit lagi) → restore kini set blueprint 'draft'.
- [x] **Allocator display_order grup**: cabang fallback (tanpa sectionId eksplisit) dulu pakai MAX exam-wide khusus grup → bentrok dengan posisi soal standalone di section; kini kedua cabang `NextSectionPosition(sectionID)`.
- [x] Diperiksa aman/deliberate: section delete (reassign+tx, benar), option post-state validation, slot routes tenant scoping, publish gate dgn baris cleared (blokir, benar), template handlers, stimuli master edit (wording), move sortOrder negatif (kosmetik). Deferred tetap: unifikasi allocator sort_order (drag-reorder), FE double-fetch, batching INSERT.
- [x] Build+vet+gofmt+suite+smoke live hijau; deployed healthz 200.

## 2026-07-15 — Sebaran level kognitif adaptif per fase
- [x] Sebelumnya: satu distribusi statis (C1–C2 30–40% / C3–C4 40–50% / C5–C6 10–20%) untuk SEMUA fase di kisi_kisi §3; soal.md tanpa aturan sebaran set.
- [x] kisi_kisi §3: tabel adaptif Fase A→F (A: 60–70% C1–C2, 0% C5–C6 … E–F: 20–30% C1–C2, 20–30% C5–C6); penyesuaian diagnostik/formatif (geser 10–15% ke C1–C3); permintaan eksplisit guru menang; batasan bentuk §4 tetap. Frasa "C1–C2 30–40%" dipertahankan di baris Fase D (dipin skills_test.go).
- [x] soal §1: set baru tanpa distribusi guru mengikuti tabel yang sama; fase diturunkan dari examGradeLevel. Test skills hijau; deployed.

## 2026-07-17 — Fix: konten HTML campuran tampil sebagai tag mentah di editor/preview
- [x] Root cause: heuristik `isHtmlContent`/`looksLikeHtml` hanya cek karakter pertama `<` — konten AI yang diawali prosa lalu `<br>/<em>` di-escape penuh sehingga tag tampil literal.
- [x] Fix di satu titik: `isHtmlContent` (rendered-content.tsx) kini juga match tag HTML nyata di mana pun (`<\/?[a-z]...>`; "a < b" tetap plain text); duplikat `looksLikeHtml` di rich-editor.tsx dihapus, delegasi ke isHtmlContent. Menutup ketiga konsumen (RenderedContent, RichEditor, rich-text.ts) + memperbaiki tampilan baris yang sudah tersimpan.
- [x] tsc bersih (container); FE hot-reload, tanpa rebuild.

## 2026-07-17 — Courses module wave 1 (materi + kelulusan LearnDash + sisi siswa pertama)
- [x] Migrasi 000042: course_lessons + completion_mode(manual/timer/video_end)/min_view_minutes/hide_video_controls, content_type +'assignment'; tabel course_assignment_submissions (history rows, partial unique 1 pending per siswa+lesson).
- [x] Storage: r2.go digeneralisasi (UploadToR2 + cacheControl param; CourseObjectKey/SubmissionObjectKey via crypto/rand hex; allowlist document/video/submission). deps.UploadObject di modul courses. HTTP_READ_TIMEOUT_SECONDS=900 (upload video 1GB proxied).
- [x] Builder API guru: GET /courses/{id} full tree; modules/lessons/resources CRUD; PATCH /courses/{id}/reorder (satu tx, EXISTS guard anti-hijack lesson lintas course); POST /courses/{id}/uploads?kind=document|video (MaxBytesReader 50MB/1GB, tanpa DB write).
- [x] Programs: GET/POST /programs/{id}/assignments + DELETE soft-end (enrollment FK tanpa ON DELETE) → withdraw enrollment; materialisasi enrollment satu tx; ON CONFLICT revive enrollment withdrawn (bug ditemukan saat smoke: re-assign tidak menghidupkan enrollment lama).
- [x] API siswa /my/*: lazy enrollment sync idempotent (siswa masuk kelas belakangan), reachableCourseCondition = SATU gate (published + program_items + enrollment aktif); complete lesson (tolak assignment); submission multipart 20MB (double-pending → 400 dari partial unique). Review guru: approve → course_progress complete SATU TX.
- [x] FE: courses/[id] builder (pola exams/[id]: PageShell+tab Materi/Pengumpulan, tree modul/lesson panah reorder — ponytail: dnd-kit menyusul; lesson-editor per tipe + aturan kelulusan + upload), programs AssignSheet, learn/ (Kursus Saya grid progress) + learn/[courseId] player (lesson-video: YouTube IFrame API ENDED + native video + embed fallback; complete-button timer countdown; assignment pane submit/reject-note/resubmit), layout gating siswa (nav minimal Kursus Saya).
- [x] Verifikasi live curl E2E penuh: course→modul→lesson→upload pdf nyata ke R2 (assets.morfosis.web.id 200)→publish→program→item→assign kelas→siswa lihat→complete→submit→double-submit 400→reject→resubmit→approve→progress 2/2→unassign hilang→re-assign muncul lagi progress utuh. tsc bersih; route FE compile 200.
- Catatan: guru TIDAK punya programs:write (by design — assign program = school/academic admin). Fixture smoke di tenant demo: kelas "Smoke X-1" + profil siswa utk student@morfoschools.local + course "Smoke Course Wave1" + program — dibiarkan untuk testing manual.

## 2026-07-17 — Teacher-owned Programs + Course builder UI reset
- [x] Guru mendapat programs:write; program punya owner_user_id NOT NULL (backfill created_by); teacher list/mutate hanya program sendiri, master/school/academic admin emergency-manage tenant-wide.
- [x] Program access gate tunggal untuk program/section/item/assignment; structure draft-only; publish gate minimal section+item+published refs; same-tenant item validation + duplicate rejection.
- [x] Enrollment target all_students + partial active uniqueness; program_enrollment_sources junction menjaga overlap direct/class/all. Ending satu source tidak withdraw bila source lain masih aktif; lazy sync mencakup all_students dan program published.
- [x] Programs teacher UI: list selaras token Exams/Courses; /app/programs/[id] tabs Structure/Settings/Enrollment; ordered sections/items, sequential/always_open, course/exam picker, item setup, enroll semua/kelas/siswa.
- [x] Courses teacher UI: permanent split-pane dihapus; full-width curriculum modules dengan editor inline tepat di bawah lesson; nested card dikurangi; RightPullSheet dipindah portal z70/backdrop/Escape.
- [x] Video R2 upload dimatikan di backend + dihapus dari editor; YouTube/URL saja. Document R2 upload tetap.
- [x] Build/vet/internal tests/tsc hijau; migration 000043 deployed; owner NOT NULL, source backfill, teacher programs:write terverifikasi DB; management routes compile 200.
- Deferred: student Program runtime/step lock engine; collaboration/owner transfer; drag-drop; raw config; academic-year/semester metadata.

## 2026-07-18 — Programs = orkestrasi, Courses/Exams = pemilik outcome (audit + rebuild connector)
- [x] Audit menemukan flow rapuh: `passing_grade`/`max_attempts`/`due_at`/`config` di program_items ambigu (kelulusan seharusnya milik course/exam), tidak ada tabel outcome kanonik, tidak ada writer program_item_progress, enrollment 'completed' malah kehilangan akses, unlock sequential tidak ditegakkan.
- [x] Migrasi 000044: drop kolom policy ambigu + program_sections.is_required + tabel program_exam_attempts; tabel `course_completions` (terminal, unik per siswa+course, backfill dari course_progress lengkap); program_item_progress + `course_completion_id`/`exam_attempt_id` (provenance); unique index 1 course/exam per program.
- [x] Connector Course live (completion.go): complete lesson / approve tugas → course_completions (advisory lock anti-race last-lesson) → proyeksi ke SEMUA enrollment aktif berisi course → recompute enrollment completed/passed saat semua required item selesai. Enrollment baru meng-hydrate completion lama (assignments + lazy sync).
- [x] Unlock engine di SATU gate SQL (reachableCourseCondition): + program_sections join; sequential = item terbuka setelah semua required item sebelumnya di section selesai; always_open bebas; enrollment completed tetap bisa review (bug: recompute→completed tadinya menghilangkan akses).
- [x] Rekonsiliasi lazy: pindah kelas → source class yang tak cocok dihapus, enrollment aktif tanpa source di-withdraw (invariant: enrollment aktif ⇔ ≥1 source; DB diverifikasi 0 pelanggaran sebelum enforce). 'cancelled' kini terminal (tidak pernah auto-revive).
- [x] Lifecycle hardening: update metadata program draft-only (freeze setelah publish); archive program ditolak selama masih ada assignment aktif; archive course/exam ditolak selama dirujuk program published.
- [x] Exam connector STAGED (ADR di DECISIONS.md): exams sudah punya passing_score + passing_score_snapshot per attempt; kolom exam_attempt_id siap; saat runtime siswa dibangun, grading memproyeksikan passed/failed persis seperti projectCourseCompletion. Tidak ada policy exam di Programs.
- [x] FE sudah selaras (ItemSettings tinggal Required; tanpa passingGrade/maxAttempts/dueAt).
- [x] Verifikasi: build+vet+gofmt+internal tests hijau; tsc bersih; migrasi 000044 deployed (kolom drop + tabel terverifikasi DB); live smoke baru `courses/outcome_smoke_live_test.go` (gated AISMOKE_DSN) PASS: lock sequential → complete A → proyeksi + evidence id → B terbuka → complete B → enrollment completed/passed → tetap reviewable → hydrate ke program kedua; scratch bersih 0 sisa.
- Deferred: runtime exam siswa + proyeksinya; UI siswa untuk step terkunci (item terkunci kini disembunyikan oleh gate); manual override guru atas item progress.

## 2026-07-18 — Re-audit connector flow: 3 lubang ditutup
- [x] Exam HARD DELETE tidak di-guard (archive di-guard → hard delete jadi jalan pintas meninggalkan dangling item di program published) → guard EXISTS yang sama dengan archive. Course tidak punya endpoint hard delete (aman); program juga tidak (aman).
- [x] Program all-optional = "selesai instan" saat recompute pertama → publish gate baru: minimal satu item required.
- [x] recomputeStudentProgramOutcomes menyetempel started_at + bisa menyelesaikan enrollment program yang belum tersentuh → kini hanya menyentuh enrollment yang punya ≥1 baris program_item_progress.
- [x] Diperiksa aman: delete lesson/module draft-gated; backfill 000044 = 0 baris itu BENAR (siswa smoke 2/3 lesson — lesson ke-3 ditambah belakangan, tidak layak completion terminal); tidak ada suspend endpoint; struktur program terkunci non-draft di semua rute nested.
- [x] Build+vet+gofmt+tests hijau; redeployed healthz 200; live smoke connector rerun PASS.
- Known ceiling (sengaja, menunggu wave runtime exam siswa): item exam required di section sequential memblokir item berikutnya selamanya karena siswa belum bisa mengerjakan exam; connector-nya sudah distage, runtime = wave berikutnya.

## 2026-07-18 — Enrollment jadi access gate (predefined permission, lazy materialization)
- [x] Model dibalik sesuai arahan: program_assignments = GRANT akses yang bisa di-set guru SEJAK DRAFT (siswa/kelas/semua siswa, kini multi-target sekali submit via targetIds[]); enrollment = materialisasi lazy per siswa saat kunjungan pertama (bukan bulk insert saat assign/publish).
- [x] Backend: create assignment tidak lagi menuntut published (hanya menolak archived, re-check status dalam tx anti-race); duplikat target aktif di-skip idempoten ({ids, skipped}); validasi UUID/target per baris; eager createAssignmentWithEnrollments DIHAPUS (granting all_students di sekolah ribuan siswa = O(1) insert).
- [x] syncStudentEnrollments (rename dari syncClassEnrollments): kini mencakup target 'student' juga; predikat match satu konstanta SQL dipakai fast-path & materializer (tidak bisa saling beda); FAST PATH baca-saja — steady state page load siswa = 1 query (~0.12ms terukur EXPLAIN ANALYZE), tx tulis hanya saat ada grant baru/drift kelas/enrollment tanpa source.
- [x] Security diverifikasi live: grant pada program draft TIDAK membuat enrollment dan TIDAK reachable (leak test); publish → kunjungan pertama materialize 1 enrollment+source (idempoten dipanggil 2x); revoke → withdraw hanya bila source habis; grant all_students merevive enrollment withdrawn. Semua di smoke `TestLiveSmokeAccessGateLazyEnrollment` — PASS.
- [x] FE: tab Enrollment → "Akses"; bisa diatur saat draft (banner "berlaku saat publish"); multi-select checkbox kelas/siswa + cari siswa; toast "N baru, M sudah aktif".
- [x] Build+vet+gofmt+tests+tsc hijau; deployed healthz 200; kedua live smoke PASS; scratch 0 sisa.
- Catatan best-practice (jawaban pertanyaan user): enroll-on-first-visit dipilih vs bulk-on-publish karena publish jadi O(1), beban tersebar alami mengikuti kedatangan siswa, siswa baru/pindah kelas otomatis tercakup tanpa job rekonsiliasi, dan progress tidak pernah dibuat untuk siswa yang tak pernah datang.

## 2026-07-18 — Grade tidak pernah diketik manual + polish UI programs
- [x] Toggle Required inline di row item Structure (ToggleSwitch + label "Required", simpan langsung); sheet ItemSettings dihapus.
- [x] Tab Akses distandarkan: list "Akses aktif (N)" + empty state sebagai konten, tombol "+ Buka akses" membuka RightPullSheet berisi form target (pola morfoschools).
- [x] Grade/kelas SELALU select dari profil pendidikan tenant: helper baru `gradeSelectOptions()` di lib/grade-options.ts (label "Kelas 10 · Fase E", opsi "" = Tanpa kelas); dipakai form create/edit Programs + tab Settings program. Exams/blueprints/classes sudah select sejak dulu — kini seragam.
- [x] Server-side: programs Deps + `ValidateGradeLevel` (closure tenancy yang sama dengan exams/classes) dipanggil di create & update program — grade di luar fase tenant ditolak 422 meski request langsung ke API.
- [x] Build+vet+tsc hijau; deployed healthz 200; route programs compile 200.

## 2026-07-18 — Courses: unpublish + Resources jadi tab; Program gate terjadwal
- [x] **Unpublish course**: PATCH /courses/{id}/unpublish (published→draft, published_at NULL); ditolak 409 bila course dirujuk program published (guard sama dengan archive); FE tombol Unpublish + ConfirmDialog di header (muncul saat published). Menutup kebingungan "struktur locked tapi tidak ada jalan kembali ke draft".
- [x] **Rekonsiliasi completion saat publish**: siklus draft bisa menghapus lesson → siswa bisa diam-diam 100%; publish kini memberi course_completions + proyeksi program untuk siswa yang coverage-nya sudah penuh (reconcileCourseCompletions; juga menyembuhkan data lama).
- [x] **Resources pindah dari header ke tab**: tab strip Materi | Resources | Pengumpulan Tugas; ResourcesSheet→ResourcesPanel flat card + kalimat penjelas; header kini murni lifecycle (Publish/Unpublish). Publish gate courses ternyata sudah lengkap (modul kosong, konten per tipe, timer/video_end) — tidak diubah.
- [x] **Scheduled gate** (schema starts_at/ends_at sudah ada — tanpa migrasi): grant bisa dijadwalkan per target, mis. X-1 Senin 10.00, X-2 Selasa 10.00, individu kapanpun. `assignmentMatchesStudent` kini menghormati window (starts_at<=now<ends_at); `sourceIsStale` (predikat shared) mencabut source saat grant berakhir/kadaluarsa/kelas pindah. Lazy sync = tanpa cron: kunjungan siswa pertama setelah jam buka yang mematerialisasi.
- [x] FE: DateTimePicker "Dibuka mulai (opsional)" di sheet Buka akses; badge "Dibuka {tanggal jam}" pada grant terjadwal di list.
- [x] Live smoke diperluas: window tutup → withdrawn lazily; grant jadwal depan tetap dorman; window terbuka → aktif di kunjungan berikutnya — PASS. Build+vet+tests+tsc hijau; deployed healthz 200; unauth unpublish 403; scratch 0 sisa.

## 2026-07-18 — Tab Akses dilengkapi + toggle Wajib berlabel
- [x] Info per grant dilengkapi: `targetCount` (ukuran target: siswa aktif kelas/tenant) + `enrolledCount` (yang sudah masuk via sources) di list API; row menampilkan "Kelas · 12/32 siswa masuk · dibuat 18 Jul", ikon Clock/Check, badge "Dibuka {waktu}" vs "Terbuka".
- [x] Edit jadwal: PATCH /program-assignments/{id} {startsAt|null} (hanya grant aktif; null = buka sekarang); sheet "Ubah jadwal" dengan DateTimePicker + tombol Kosongkan. Edit hanya untuk grant yang masih terjadwal — grant terbuka tidak bisa ditarik mundur, hanya diakhiri.
- [x] "Buka sekarang" per grant + "Buka semua sekarang" (POST /programs/{id}/assignments/open-now, satu UPDATE atomik untuk semua jadwal masa depan, respons {opened}).
- [x] Toggle Wajib: badge diganti pill switch berlabel-di-dalam (RequiredToggle: thumb + teks "Wajib"/"Opsional" di dalam track, role=switch; disabled saat published) — feedback UX user.
- [x] Build+vet+tsc hijau; deployed healthz 200; endpoint baru unauth 403; route FE compile 200.

## 2026-07-18 — Confirm buka-semua + preview YouTube fancy di lesson editor
- [x] "Buka semua sekarang" kini lewat ConfirmDialog (menyebut jumlah akses terjadwal + jadwal akan dihapus).
- [x] Proxy metadata video baru GET /api/v1/video-meta?url= (courses:read + tenant): judul/channel/thumbnail via YouTube oEmbed + durasi via scrape lengthSeconds watch page — server-side (tanpa CORS, tanpa API key); hanya video ID hasil regex yang diinterpolasi ke URL keluar (tanpa SSRF). Sanity dari host: oEmbed + lengthSeconds OK.
- [x] Lesson editor video: komponen VideoSource — URL tersimpan → kartu preview (thumbnail 16:9 + tombol play → embed youtube-nocookie inline, badge durasi di thumbnail, baris meta ikon YouTube merah · judul · channel · durasi, link buka tab baru); edit disembunyikan di tombol "Ubah video" (input + Terapkan/Batal). Non-YouTube URL → <video> native + label "Video langsung dari URL".
- [x] Import updateProgramSection yang tak terpakai dibersihkan. Build+vet+tsc hijau; deployed healthz 200; video-meta unauth 401; route courses/programs compile 200.

## 2026-07-18 — In-portal reader untuk PDF/DOCX/PPTX/XLSX
- [x] Komponen shared `DocumentViewer` (components/courses/document-viewer.tsx): PDF → iframe native browser; docx/pptx/xlsx → Microsoft Office Online embed viewer (lebih andal dari gview; file R2 public unguessable-key, kelas eksposur sama dengan direct link); lainnya → fallback gview. Toolbar: label jenis (PDF/Word/PowerPoint/Excel), muat ulang viewer (gview/office kadang blank), buka tab baru/unduh.
- [x] Dipakai di player siswa (DocumentPane → DocumentViewer, gantikan iframe+gview lama) dan preview inline di lesson editor guru (tipe dokumen, 420px, muncul saat URL terisi).
- [x] tsc bersih; route learn + course builder compile 200. FE-only, hot reload.
- Catatan: viewer Office/gview butuh file publicly reachable — URL R2 kita memenuhi; file eksternal ber-auth tidak akan tampil (tetap ada tombol unduh).

## 2026-07-18 — Preventif: builder course readonly di luar draft
- [x] Root cause 409 saat upload: FE `canWrite = status !== "archived"` padahal SEMUA mutasi builder (modul/lesson/resource/upload/reorder/PATCH course) draft-only di server. Fix: `canWrite = status === "draft"` — published/archived = readonly penuh (tombol tambah/hapus/panah/upload hilang, semua field disabled).
- [x] Banner penjelas di builder saat terkunci: published → arahkan ke Unpublish; archived → hanya baca.
- [x] Field editor yang bolong disabled dilengkapi: Tipe konten, Mode penyelesaian, menit minimum.
- [x] List courses: aksi "Edit" kini draft-only (published sebelumnya menawarkan Edit → 409 yang sama).
- [x] tsc bersih; route compile 200. FE-only.

## 2026-07-18 — Mode "baca sampai selesai" (read_through) dengan pelacakan scroll PDF
- [x] Kejujuran teknis: scroll di viewer eksternal (iframe PDF native/Office Online/gview) TIDAK bisa diamati (cross-origin). Solusi: render PDF di DOM sendiri via pdf.js → scroll/dwell terlacak. PPTX/DOCX tidak bisa dilacak — jalur produk: guru konversi ke PDF (validasi menegakkan).
- [x] Migrasi 000045: completion_mode + 'read_through'. Publish gate: read_through wajib content_type=document + content_url .pdf. validCompletionMode diperluas.
- [x] Proxy dokumen GET /api/v1/my/lessons/{id}/document (siswa, lessonReachable): stream file R2 (assets domain tanpa header CORS → pdf.js butuh same-origin/CORS-allowed). HANYA URL di bawah AssetsBaseURL yang diproxy (bukan open proxy); unauth 401.
- [x] FE PdfReader (pdfjs-dist, dep baru): render halaman ke canvas dalam scroll container sendiri; IntersectionObserver + tick 1s menghitung dwell per halaman (pause saat tab hidden); halaman "terbaca" setelah ≥4 dtk terlihat (ponytail: konstanta, knob per-lesson menyusul jika diminta); scroll ngebut = dwell kurang = tidak selesai; header progress "Terbaca N/M halaman" + bar; selesai semua → CompleteButton terbuka (pesan gate baru). Sumber dicoba berurutan: proxy → URL langsung; gagal semua → fallback DocumentViewer + degrade ke manual (siswa tidak pernah terkunci mati).
- [x] Editor: opsi mode "Baca sampai selesai (PDF)" untuk lesson dokumen + warning inline bila URL bukan PDF; reset mode saat ganti tipe konten.
- [x] Build/vet/test/tsc hijau; migrasi 000045 deployed; unauth doc-proxy 401; route learn+builder compile 200.

## 2026-07-18 — Editor lesson dokumen: tabs Upload/URL, ModeList, smart scroll opsi PDF-only
- [x] Tanpa konversi di sisi kita (keputusan user): guru konversi PPT/DOCX ke PDF sendiri; docx/pptx tetap dilayani apa adanya via Office viewer.
- [x] Mode penyelesaian kini LIST kartu radio selalu terlihat (ModeList: label + deskripsi + dot aktif), bukan dropdown — semua opsi & yang aktif terlihat tanpa membuka apa pun. Deskripsi "Smart scroll detector — baca sampai selesai" menjelaskan mekanismenya; opsi HANYA muncul saat file PDF (hilang untuk pptx/docx; useEffect menormalkan state legacy read_through non-PDF → manual, juga saat re-upload ganti file).
- [x] Sumber dokumen jadi komponen DocumentSource: tabs eksklusif "Upload file" | "URL langsung" (pilih satu, UI lain tidak tampil); setelah dokumen ada → collapse jadi preview (DocumentViewer 420px + nama file + buka tab baru) dengan tombol Edit → kembali ke tabs (re-upload / ubah URL) + Batal.
- [x] Validasi aksesibilitas: URL langsung dicek dulu via GET /api/v1/document-check (courses:write; probe server-side Range bytes=0-0; SSRF-guard: dialer menolak IP loopback/private/link-local hasil resolve — mencakup redirect & DNS rebinding) — gagal → toast + REVERT ke URL sebelumnya. Hasil upload dianggap accessible by construction (R2 kita).
- [x] Build/vet/tsc hijau; deployed healthz 200; document-check unauth 401; route builder compile 200.

## 2026-07-18 — Reorder drag-and-drop di builder Courses & Programs
- [x] Scaffolding shared `components/ui/tree-dnd.tsx` (dnd-kit yang sudah terpasang, pola exam canvas versi ramping): TreeDnd (sensors PointerSensor distance-5, closestCorners; cross-container move live di onDragOver, urutan final + commit di onDragEnd), SortableItems, SortableNode (handle GripVertical; aktivasi hanya dari handle → klik row/tombol tetap normal).
- [x] Courses Materi: panah Naik/Turun modul & lesson diganti drag handle; lesson bisa diseret lintas modul; commit via PATCH /courses/{id}/reorder yang sudah ada (no-op drag tidak memanggil API). Programs Structure: sama — section & step drag, step lintas section (reorderProgram sudah re-parent).
- [x] Render mengikuti state tree lokal (sinkron dari props; lookup by id), draft/canWrite=false → handle hilang & DnD mati; komit gagal → toast + reload mengembalikan urutan server.
- [x] tsc bersih; kedua route compile 200. FE-only.

## 2026-07-18 — Perbaikan hasil audit (security + perf + struktur)
- [x] **[Security-Sedang] URL scheme validation**: `validPublicURL` (http/https + host wajib) di update lesson content_url + create resource — `javascript:` dkk tidak bisa lagi tersimpan lalu dirender sebagai href/src ke siswa. Pesan validasi "URL harus http atau https".
- [x] **[Security-Rendah] Rate limit fetch-keluar**: `outboundFetchAllowed` fixed-window 20/menit per user, dipakai video-meta + document-check → 429. Cache video-meta juga mengurangi kebutuhan fetch.
- [x] **[Perf-Sedang] PdfReader lazy render + release**: pass metadata dulu (placeholder tinggi fix → scrollbar & dwell benar sejak awal, dokumen besar tampil instan), canvas dirender serial hanya ±900px dari viewport dan DILEPAS (width=0) saat menjauh — puncak memori konstan berapa pun jumlah halaman (sebelumnya ~3-4MB/halaman semua dirender). MAX_PAGES naik 300→500.
- [x] **[Perf-Rendah] Cache video-meta**: sync.Map per videoID, TTL 6 jam, cap 2048 entri (hanya lookup sukses); menghilangkan 2 fetch eksternal per buka preview video yang sama.
- [x] **[Struktur] Dedupe guard exams**: requireExamNotInPublishedProgram dipakai archive + hard delete (2 blok EXISTS identik → 1).
- [x] **[Struktur] Ekstraksi komponen**: SubmissionsPanel + ResourcesPanel keluar dari courses/[id]/page.tsx (610→~350 baris) ke components/courses/; IconButton naik ke components/ui/ (dipakai lintas file).
- [x] **[Kosmetik] React.FormEvent deprecated** → React.SubmitEvent di 24 file (46 usage, semua handler onSubmit) — diagnostics bersih.
- Tidak dikerjakan (sengaja): split http_modules_academic.go (wiring 638 baris masih terorganisir per-komentar; pecah saat tumbuh), pemindahan query programs dari courses/student_repository (menunggu konsumen ketiga), CORS bucket R2 untuk direct-CDN pdf.js (config infra Cloudflare, di luar repo).
- [x] Build+vet+seluruh test+kedua live smoke+tsc hijau; deployed healthz 200; 6 route FE compile 200.

## 2026-07-19 — AI agent: course-builder + program-builder
- [x] Guru bisa merencanakan & membuat course/program dari chatbot, pola exam agent (dua lapis: app ToolRegistry + module *ByAI transaksional; idempotensi+audit gratis via auditedToolRegistry pada tool Mutating). Draft-only; publish tetap manusia di UI.
- [x] Fase 0: ekstraksi `platform/aiaudit` (Audit + Insert) dari blueprints; `blueprintsmodule.AIAudit` jadi alias → nol churn exams/app.
- [x] Fase 1: migrasi 000046 (ai_sessions.ai_target_course_id/ai_target_program_id, FK ON DELETE SET NULL); `airuntime/target_course_program.go` (Load/Save target course/program, cermin target_exam.go, kolom whitelist konstanta).
- [x] Fase 2: `courses/ai_mutations.go` (CreateCourseByAI/CreateModulesByAI/CreateLessonsByAI/UpdateLessonByAI; draft re-check FOR UPDATE → ErrCourseNotDraft; validator diexport ValidContentType/ValidCompletionMode/ValidPublicURL). `programs/ai_mutations.go` (CreateProgramByAI/CreateSectionsByAI/AddItemsByAI; owner-only+draft FOR UPDATE → ErrProgramNotOwned/ErrProgramNotDraft; item re-validate in-tx missing/archived/duplikat → ErrItemInvalid). Audit in-tx actor_type='ai_agent'.
- [x] Fase 3: `http_ai_chat_course_tools.go` (6 tool: find/create/outline/modules/lessons/update; validasi lesson CERMIN publish gate → rejected tanpa store call; module_position 1-based; merged-state validation di update). `http_ai_chat_program_tools.go` (5 tool: find/create/structure/sections/add_items; resolusi item via judul 2 tahap exact→substring, 0/>1 → rejected + kandidat verbatim; grade via tenancy validator; kind dinormalisasi). Kedua diregistrasi di NewCompositeRegistry; deriveAIScopeKey + course:/program:; enrichCourseFocus/enrichProgramFocus; FE deriveScopeKey +2 baris.
- [x] Fase 4: skills `course-builder` + `program-builder` (frontmatter tools + body: alur target→outline→mutasi 1-based, pedagogi, aturan konten/completion, sequential vs always_open, resolusi judul retry loop, draft-only+syarat publish).
- [x] Fase 5: fake-store tests kedua registry (specs hidden tanpa izin, target fallback, abaikan ID model, tiap validasi→rejected tanpa store, judul exact-beats-substring/0/2-match, kind normalize, grade reject, non-draft/non-owner); deriveAIScopeKey course/program + prioritas; skills pinned-phrase; live smoke `courses/ai_smoke_live_test.go` + `programs/ai_smoke_live_test.go` (AISMOKE_DSN) — rantai create + audit_events ai_agent + non-draft/owner/duplikat/archived reject.
- [x] Verifikasi: gofmt/build/vet/seluruh test hijau; tsc bersih; migrasi 000046 deployed (kolom terverifikasi); kedua live smoke AI PASS; tidak ada tabrakan nama tool; healthz 200. Live chat via LLM tidak dijalankan (kendala materialisasi cookie sesi) — digantikan verifikasi unit+modul-live+struktural.
- Eksklusi v1: tanpa delete/reorder/publish/enrollment tool; tanpa proposal-confirm; admin edit program orang lain tetap UI (AI owner-only).

## 2026-07-19 — Course agent: placeholder video/document + data outline lebih lengkap
- [x] Batasan lama terlalu ketat: agent MENOLAK lesson video tanpa URL → guru tak bisa "buat dulu, isi URL belakangan". Diperbaiki: validasi lesson dipisah STRUKTURAL/keamanan (tetap ditolak: enum salah, mode↔tipe tak cocok video_end/read_through, URL provided non-http, timer/read_through provided-but-wrong) vs KELENGKAPAN (konten/URL/menit kosong = boleh, ditandai). Aturan: tolak nilai SALAH, izinkan yang ABSEN. `validateLessonState`→`validateLessonStructure` (minutes *int; absen≠0).
- [x] `get_course_outline` diperkaya: per lesson tampilkan url aktual / "url: belum diisi" / "konten: ada|kosong", menit timer, dan tanda **BELUM LENGKAP: <apa>** (lessonPublishGap). Agent kini melihat data lengkap tiap lesson.
- [x] `create_course_lessons` sukses kini melaporkan lesson mana yang masih "perlu URL video / perlu URL / perlu konten / perlu menit timer / perlu URL PDF" (pendingLessonInput) → agent bisa langsung menanyakan detail ke guru. Deskripsi param content/content_url diperbarui (boleh kosong dulu, isi via update).
- [x] update_course_lesson: merged-state kini hanya menegakkan struktural (ganti tipe→video tanpa URL = placeholder yang sah, bukan ditolak).
- [x] Skill course.md: §1 sub "Memetakan 'pelajaran X' ke posisi" (panggil get_course_outline dulu → module/lesson_position → update); §3 pola "placeholder + isi belakangan" + WAJIB tanya URL saat lesson video; laporkan lesson BELUM LENGKAP.
- [x] Tests: struktural-rejection (javascript/video_end-non-video/read_through-non-document/read_through-non-pdf/timer-zero/posisi) + placeholder-allowed (video tanpa URL diterima, hasil sebut "perlu URL video") + update merged struktural vs placeholder allowed; skills pinned phrases baru (TANYAKAN URL/placeholder/BELUM LENGKAP/memetakan). go suite+tsc hijau; deployed healthz 200; course live smoke PASS.
- [x] Sample exams + program assignment seed (`backend/scripts/seed_sample_exams.sql`, idempotent): 4 exam berkualitas (PTS PPKn midterm, UH Teks LHO daily, UH Pengukuran & Besaran quiz, UH Interaksi Sosial quiz) @100 poin (10 MCQ×5 + 5 essay×10), authored oleh real teacher demo (Tia Pratiwi, Dedi Kurniawan, Sri Wahyuni, Bayu Saputra), published; 4 program baru per mapel + program_item exam + assignment aktif ke kelas X-A. Diverifikasi idempotent (re-run tanpa duplikat).
