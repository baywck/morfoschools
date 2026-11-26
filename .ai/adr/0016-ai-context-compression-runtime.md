# ADR-0016 — AI context compression runtime uses append-order marker and LLM-authored memory

## Status
Accepted

## Context
Morfoschools is rebuilding AI agents from a clean baseline. Chat memory currently uses recent raw transcript only. Long sessions need compression, but the backend must not infer facts, intent, scope, or domain meaning from natural language.

`ai_messages.id` is a UUID and `created_at` can collide under concurrent inserts. Using `(created_at, id)` for compression progress is workable but not a strong architectural foundation for monotonic transcript coverage.

## Decision
AI context compression will use this architecture:

```txt
LLM-generated compressed old context
+
recent raw transcript by append order
+
exact active/page/tool context when available
```

Backend will persist LLM-authored compressed context exactly as returned by the compressor. Backend may only count, order, cap, and split transcript windows operationally.

Compression progress is tracked by:

```txt
ai_sessions.compressed_through_message_id -> ai_messages.id
ai_messages.append_seq BIGINT NOT NULL DEFAULT nextval(...)
```

All compression windows, recent raw windows, uncovered-message counts, and stale-save guards use `append_seq`, not semantic content and not timestamp ordering.

The runtime storage seam lives in:

```txt
backend/internal/platform/airuntime/compression_store.go
```

The seam owns:

- user/session ownership checks in compression queries;
- exact compressed context persistence;
- compression error recording;
- append-order message loading;
- monotonic marker save guard.

Agents and app handlers should call the seam instead of duplicating SQL or marker invariants.

## Consequences
- Backend remains non-semantic: no keyword routing, fact extraction, out-of-scope classifier, or deterministic memory repair.
- Compression failure does not fail chat; marker does not move on failure.
- Repeated compression failure can degrade prompt context by chronological/append order hard caps, while full transcript remains stored in `ai_messages`.
- `append_seq` backfill order for old rows is best-effort by `(created_at, id)` once; future rows use sequence order.
- Future tool/authoring workflows must fetch exact DB/tool context; compressed chat memory is conversational continuity, not source of truth.
