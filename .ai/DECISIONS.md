# Lightweight Decisions

## 2026-05-25 — CP master vs kisi-kisi grade scope

- CP master data is official/canonical by phase (A-F) and subject from Kemendikdasmen.
- Kisi-kisi templates are teacher/exam artifacts and must be per class/grade, not just per phase.
- Tenant available grades are inferred from active `class_sections.grade_level` for now; a future tenant setting may formalize grade range.
- CP seed/import UI should seed only phases relevant to tenant grade range by default. It should not blindly fetch A-F for SMA tenants.
- Blueprints UI is finalized for Kurikulum Merdeka only: CP, Elemen CP, TP, Materi Pokok, Kelas/Semester, Level Kognitif, Indikator Soal, Bentuk Soal/Nomor via position.
- K13/AKM DB compatibility remains for old data, but new blueprint templates should use `curriculumCode=merdeka` and `blueprintType=reguler`.

## 2026-06-08 — AI chat authenticated actor context

- AI chat must receive verified logged-in actor facts from auth/session/DB: user identity, tenant, roles, and active teacher subject/teaching assignments when applicable.
- This is allowed backend behavior because it is factual runtime context and access scope, not semantic memory extraction or deterministic intent thinking.
- LLM remains responsible for using those facts conversationally.

## 2026-06-08 — Empty AI provider responses are transient runtime failures

- Some OpenAI-compatible providers can return 2xx responses with an empty body, whitespace-only `choices[0].message.content`, or an SSE stream with no emitted content before `[DONE]`.
- Treat these as `ErrEmptyProviderResponse` and retry briefly in the provider runtime layer.
- Do not turn this into semantic fallback text in chat; if all retries fail, surface the provider outage cleanly.

## 2026-07-13 — AI chat output cap and semantic boundary

- `AI_CHAT_MAX_OUTPUT_TOKENS=0` is intentional. Morfoschools delegates output ceiling to selected provider/model so inexpensive models can complete long educational artifacts without an application-imposed truncation.
- LLM remains sole semantic decision maker for skill and tool selection. Backend must not infer intent or consent using regex, keywords, or deterministic semantic classifiers.
- Backend may use static tool metadata and typed tool calls for deterministic authz, validation, idempotency, transactions, and audit logging.

## 2026-07-18 — Programs orchestrate, Courses/Exams own outcomes

- A Program item carries composition only (order, section, required). It has NO grading policy: `passing_grade`, `max_attempts`, `due_at`, `config` were dropped (000044). Passing is decided by the source domain — a Course is complete when all its lessons are complete (assignment lessons via teacher approval), an Exam passes via `exams.passing_score` (snapshotted per attempt as `passing_score_snapshot`).
- Canonical evidence tables: `course_completions` (terminal, one row per student+course, reusable across Programs) and, in the future, graded `exam_attempts`. `program_item_progress` is a projection of that evidence, never a source; it stores `course_completion_id` / `exam_attempt_id` as provenance.
- Course connector is live: lesson completion / submission approval → `course_completions` → projected into every active enrollment containing the course → enrollment flips to completed/passed when all required items are done. New enrollments hydrate existing completions.
- Exam connector is STAGED only: the `exam_attempt_id` column and `result` values exist, but there is no student exam runtime yet. When it lands, grading finalization must project `passed/failed` from `score >= passing_score_snapshot` the same way `projectCourseCompletion` does. Do not add exam policy to Programs instead.
- Availability is one SQL gate (`reachableCourseCondition`): published course + published program + enrollment active/completed + section unlock (`always_open`, or `sequential` with all earlier required items in the section completed).
- Lifecycle: published Program metadata/structure frozen; archive blocked while enrollment targets are active; Course/Exam archive blocked while referenced by a published Program; enrollment `cancelled` is terminal (never auto-revived); active enrollment ⇔ ≥1 assignment source (`program_enrollment_sources`), lazily reconciled on class change.

## 2026-07-29 — Exam delivery: paper snapshot, freeze-and-release, proctor duty

- Exam connector is now LIVE, closing the item staged on 2026-07-18. `gradeAndFinalize` projects `passed/failed` into `program_item_progress` with `exam_attempt_id` provenance, exactly mirroring `projectCourseCompletion`. `recomputeStudentProgramOutcomes` moved out of courses into `programs.RecomputeStudentOutcomes` — it writes `program_enrollments`, so Programs owns it, and both source domains now call the one copy.
- Availability reuses the same one-SQL-gate shape: `reachableExamCondition` is the structural twin of `reachableCourseCondition` with `item_type='exam'`. Exams deliberately have NO schedule columns of their own; "the exam opens at 08:00" is `program_assignments.starts_at/ends_at` plus lazy enrollment materialization.
- **Paper snapshot is mandatory, not an optimization.** `exam_attempts.paper` freezes what one student sees at start. Published exams remain editable by their author, so without it a mid-session edit rewrites the paper underneath a student. It also turns resume/refresh into a single-row read instead of a four-table join — the property that makes a thousand concurrent students affordable. The answer key (`is_correct`, `correct_answer`, `explanation`, `points_weight`) must never enter it; `TestPaperNeverLeaksAnswerKey` asserts that against the marshalled JSON, not the struct.
- Shuffling is deterministic from the attempt id, and scoped: options within a question, questions within a group, groups within a section. A stimulus and the questions reading from it are never torn apart.
- **Violations are counted server-side only.** The browser reporting misconduct is the thing being policed, so the client only reports; the increment-and-freeze decision is one atomic UPDATE against `exams.max_violations`. `max_violations = 0` means record-and-warn, never freeze.
- Freezing is `status='in_progress' AND frozen_at IS NOT NULL` rather than a new status value — the CHECK constraint stays untouched and "is this attempt live" remains one predicate. Release shifts `deadline_at` by exactly the frozen duration: no time lost waiting, no free time gained by triggering a freeze. Every release writes an `unlocked` integrity event carrying the proctor's note (berita acara).
- **Proctor duty is its own assignment** (`exam_proctors`, per exam × class, NULL class = all classes). Exam write access is deliberately NOT the rule: the teacher watching a room is usually not the subject teacher, and authoring questions should not by itself grant the power to release a frozen student. `CanProctor` is the single definition, used by both monitoring and unlock.
- Essays keep an attempt at `submitted` and UNPROJECTED. An ungraded exam has no outcome, and claiming one would corrupt program progress; only `finalizeAttemptScores` (teacher) or a fully auto-gradable paper reaches `graded`.
- No devtools detection, no webcam/screen recording: unreliable, false-positive prone on small screens, and an unwinnable arms race. Fullscreen/copy blocking is a convenience barrier, not a security guarantee.
