# Merge Kisi-Kisi → exam_questions: Satu Baris, Satu Nomor, Dua Tampilan

## Context

Guru berpikir dalam SATU daftar bernomor: "nomor 5" adalah satu hal dengan dua sisi — spesifikasi
kisi-kisi (CP/TP/indikator/level/bentuk/poin) dan konten soal (stem/opsi/kunci). Model dua-tabel
saat ini (`exam_blueprint_slots` ⟷ `exam_questions` via FK 1:1) memaksa kode menjaga nomor & jumlah
tetap selaras. Keputusan (2026-07-14, diskusi mendalam): **merge fisik ke `exam_questions`** —
kolom spek pindah ke questions, tabel slots dihapus, `sort_order` jadi satu-satunya nomor.

Momen tepat: DB baru dikosongkan (belum ada data produksi), tools soal AI belum dibangun (hindari
kerja dobel). Inventaris 3 agent (frontend, sisi-slot, sisi-questions) menunjukkan sistem sudah
setengah jalan: `clone.go` sudah seed 1 question kosong per slot; `handleCreateQuestion` sudah
auto-mint slot; payload question frontend sudah membawa field kisi-kisi inline; mayoritas slot-CRUD
frontend adalah dead code. **Belum ada layer delivery/attempt siswa** → tidak ada retrofit di sana.

### Prinsip yang dikunci
1. Merge KE `exam_questions` (PK/nama tabel tetap → `exam_question_options`, `exam_attempts`,
   `exam_responses` tak tersentuh).
2. `sort_order` = SATU-SATUNYA nomor (0-based storage, `+1` display — chat & UI sudah begitu).
3. Baris boleh **spek-saja** (content `''`) atau **konten-saja** (kolom spek NULL) selama draft.
   Konvensi content-kosong-string sudah dipakai `clone.go` hari ini.
4. **Kelengkapan dihitung, bukan flag tersimpan** (flag drift; computed tidak bisa bohong).
5. Publish gate: **BLOKIR** bila ada konten soal tak lengkap (reuse `questions.ValidatePayload`
   semantics); **WARNING** bila spek kisi-kisi tak lengkap (jangan sandera guru).
6. Tetap terpisah/utuh: `blueprint_templates` + `blueprint_template_slots` (pustaka, spek-by-nature),
   header `exam_blueprints` (title/status-locked/lineage/totals). Devseed hanya menyentuh template → aman.
7. Keranjang "unlinked" hilang (artefak dua-tabel). Hapus baris = hapus item utuh (dengan warning
   UI bila ada konten — warning itu sudah ada).
8. Exam non-kisi-kisi tetap jalan: kolom spek NULL, gate konten sama untuk keduanya.
9. Kontrak tool AI TIDAK berubah di mata model (nama/schema tool sama; hanya implementasi store).

## Progress Tracker

Langkah pertama eksekusi: salin plan ini ke **`.ai/plans/merge-kisi-kisi-questions.md`** (pola repo
`.ai/`) dan centang item di sana seiring progres, sehingga terlihat mana yang sudah/belum lintas sesi.

---

### Fase 0 — Dokumen & keputusan `[x]`
- [x] Salin plan ke `.ai/plans/merge-kisi-kisi-questions.md` (tracking hidup)
- [x] ADR baru `.ai/adr/0017-merge-kisi-kisi-into-questions.md` (ringkas: keputusan, alasan, konsekuensi)

### Fase 1 — Migrasi skema (`backend/migrations/000041_merge_slots_into_questions.sql`) `[x]`
- [x] `ALTER TABLE exam_questions ADD COLUMN` (semua nullable): `cp_element_id UUID REFERENCES
      curriculum_cp_elements(id)`, `capaian_pembelajaran TEXT`, `elemen_cp TEXT`,
      `tujuan_pembelajaran TEXT`, `materi_pokok TEXT`, `kelas TEXT`, `semester TEXT`,
      `indikator_soal TEXT`, `cognitive_level TEXT CHECK (C1..C6)`, `difficulty TEXT CHECK
      (mudah/sedang/sulit)`, `materi TEXT`, `indikator TEXT` (legacy narrative — dipertahankan agar
      payload/normalizer tidak berubah), `competency_id UUID REFERENCES competencies(id)`,
      `competency_code TEXT`, `competency_description TEXT`
- [x] JANGAN bawa `akm_konten/konteks/proses/level` (terbukti mati — tak ada referensi Go)
- [x] Data-merge (defensif walau DB kosong): UPDATE questions SET spek dari slot via
      `blueprint_slot_id`; INSERT baris spek-saja (`content=''`, `question_type` dari slot atau
      default `multiple_choice`, `sort_order = slot.position`) untuk slot tanpa question
- [x] DROP index `idx_exam_questions_one_per_slot`, DROP COLUMN `exam_questions.blueprint_slot_id`,
      DROP TABLE `exam_blueprint_slots`
- [x] Catatan disengaja: TANPA `UNIQUE(exam_id, sort_order)` dulu — position helpers per-section
      (`NextSectionPosition`/`NextGroupPosition`) masih hitung posisi campuran; integritas urutan
      dijaga service. Kandidat menyusul saat fitur drag-reorder.
- [x] `question_type` tetap NOT NULL → baris spek-saja wajib punya bentuk (AI sudah mewajibkan;
      jalur manual default `multiple_choice`)

### Fase 2 — Modul blueprints: re-point / hapus (`internal/modules/blueprints/`) `[x]`
- [x] `slots_with_questions.go` → query tunggal atas `exam_questions`; `Unlinked` selalu kosong
      (dipertahankan utk API compat); `Filled` = content <> ''
- [x] `exam_blueprints.go`: Append/Update/Delete/Resolve/Recompute → semua atas exam_questions;
      + `LoadQuestionSpecPayload` (baca spek by question id, sort_order sbg position)
- [x] Bug laten `IsTemplateSlotLocked` diperbaiki (JOIN exam_blueprints on exam_id, tenant scoped)
- [x] `slot_position.go` `FindExamBlueprintSlotIDByPosition` → question id by exam+sort_order
- [x] `slot_rows.go` `ListExamBlueprintSlots` → baca dari questions (SlotRow shape dipertahankan)
- [x] `clone.go` → SATU INSERT per template-slot (spek + content=''); export SELECT spek dari questions
- [x] `question_kisi_link.go` (blueprints & exams) DIHAPUS — spek langsung di baris
- [x] `slot_assignment.go` + `AssignQuestionToSlotTransaction` DIHAPUS
- [x] `ai_mutations.go` (blueprints & exams) → operasi atas exam_questions + audit tetap
- [x] Domain `slot_sql.go`: builder template tetap; + `BuildQuestionSpecInsertSQL`/`...UpdateSQL`
- [x] Subsistem mati dihapus: `domain/blueprints/{proposal_plan.go, slot.go, slot_edit.go}` + `ValidateCreateSlots`

### Fase 3 — Modul exams + handler app (`internal/modules/exams/`, `internal/app/`) `[x]`
- [x] `http_modules_questions.go` create/update: auto-mint slot & ForceLink dihapus; kisi inline
      → `kisiSpecFromInline` tersimpan di baris; update handler bawa kolom spek + replace options
- [x] `questions_create_from_slot_handler.go` → "isi konten baris spek": UPDATE content/opsi by id
      (masih ada; FE kini pakai `updateQuestion` — lihat Fase 6)
- [x] `question_create_helpers.go` `InsertQuestion` + `question_update_sql.go` `BuildQuestionUpdateSQL`
      → dukung kolom spek
- [x] `questions_read_handler.go`: spek same-row (JOIN slot dihapus); + `contentComplete`/`specComplete`
- [x] `question_validation_queries.go` `ValidateSlotForExam` → validasi baris question (exam benar, tak locked)
- [x] `authoring_policy.go` `LoadExamBlueprintCompetencyCodes` → dari questions;
      `InferNextCompetencyCode` (dead) dihapus
- [x] `http_modules_blueprints_slots.go`: create→`AppendExamBlueprintSlot`, update→`UpdateBlueprintSlotAndTotals`,
      delete→question row; rute + handler assign-question DIHAPUS. Rute PATCH/DELETE
      `/exam-blueprint-slots/{slotId}` DIPERTAHANKAN (slotId = question id) → churn FE minimal
- [x] `update_handler.go` toggle bound-count → hitung baris ber-spek

### Fase 4 — Kelengkapan terhitung + publish gate `[x]`
- [x] `internal/domain/questions/completeness.go`: `ContentComplete` (reuse aturan ValidatePayload) +
      `SpecComplete` (CP-ref + indikator + level; lenient, hanya warning)
- [x] `internal/modules/exams/completeness_queries.go` `LoadExamCompleteness`: satu round-trip,
      daftar nomor 1-based belum-lengkap konten & spek
- [x] `lifecycle_handler.go` publish: BLOKIR konten tak lengkap → `fields.questions = "Soal nomor 3, 7 belum lengkap"`;
      WARNING spek → `warnings.kisiKisi` di response 200 (non-blocking)
- [x] Read model list menyertakan `contentComplete`/`specComplete` per baris

### Fase 5 — AI tools (kontrak model TETAP; implementasi store berubah) `[x]`
- [x] `http_ai_chat_blueprint_tools.go` `SlotIDByPosition` → question by sort_order (JOIN exam_blueprints);
      `ListSlots`/`BulkInsert/UpdateSlot/DeleteSlot` sudah lewat modul re-pointed; `formatSlotList`
      tampilkan `Konten soal: ada/belum` + "Nomor N"
- [x] `http_ai_chat_exam_tools.go` `FindExams` subquery → count exam_questions
- [ ] Skill `kisi_kisi.md`: kontrak tetap; belum ada penyesuaian teks "slot" (opsional, ditunda)

### Fase 6 — Frontend (`frontend/src/`) `[~] sebagian`
- [x] `lib/modules-api.ts`: `SlotsWithQuestionsResponse` tanpa `unlinked`; `Question` +
      `contentComplete`/`specComplete`; hapus dead `listExamBlueprintSlots`/`assignQuestionToSlot`;
      `createExamBlueprintSlot` respon `{id}` saja
- [x] Exam page kisi-kisi tab: summary cards tanpa unlinked ("Jumlah nomor / Soal terisi / Coverage");
      teks hapus = hapus item utuh (bukan "soal tidak ikut dihapus"); edit/delete tetap lewat rute
      `/exam-blueprint-slots/{id}` (id = question id)
- [x] `question-accordion.tsx`: save path tunggal → `updateQuestion(slot.id, payload)` (persist konten
      + spek dalam satu handler teruji); import `createQuestionFromSlot` dihapus
- [x] Hapus komponen mati: `kisi-kisi-toggle.tsx`, `load-kisi-kisi-button.tsx`, `export-blueprint-button.tsx`
- [ ] `exam-canvas.tsx`: sudah pakai `coverage` agregat; belum ada perubahan lain yang diperlukan
- [x] `tsc --noEmit` bersih (diverifikasi 2026-07-15 setelah audit fixes)

### Fase 7 — Tests `[~] backend hijau`
- [x] `http_ai_chat_blueprint_tools_test.go` diperbarui (format "Nomor N" + "Konten soal: belum")
- [x] Test baru completeness (`completeness_test.go`: MC/TF/essay/blank + spec)
- [ ] Test publish-gate & read-model unified (integration) — belum ditulis
- [x] `go build ./...` + `go test ./internal/...` hijau (backend)

### Fase 8 — Live E2E + deploy `[~] deploy selesai, E2E manual pending`
- [x] Rebuild + deploy backend — migrasi `000041` jalan otomatis & sukses (108ms), backend healthy (200)
- [x] Verifikasi SQL: `exam_blueprint_slots` DROPPED, `blueprint_slot_id` DROPPED, kolom spek ada
- [ ] E2E via chat (teacher): buat kisi-kisi 3 baris → simpan → baris spek muncul di tab kisi-kisi
      DAN sebagai kartu kosong bernomor di canvas → isi 2 soal manual di UI → publish DITOLAK
      dengan "Soal nomor 3 belum lengkap" → lengkapi → publish sukses → blueprint locked →
      tool update/delete AI ditolak (locked)  ← **walkthrough manual oleh user**
- [x] Update memory + centang tracker `.ai/plans/merge-kisi-kisi-questions.md`

### Post-merge audit (2026-07-15) `[x] selesai — build/test/tsc hijau, backend redeploy sehat`
Code-review high-effort atas seluruh diff merge (9k baris) + AI agents → 10 temuan, semua diperbaiki:
1. **Kontrak nomor ordinal** — `sort_order` TIDAK unik (manual = per-section, AI/blueprint = exam-wide
   MAX+1). "Nomor N" guru = ordinal 1-based pada urutan kanonik `blueprints.ItemOrderBy`
   (`COALESCE(section_id::text,''), sort_order, id`). Semua listing, `SlotIDByPosition` (OFFSET),
   pesan publish, badge UI, dan format list AI kini pakai ordinal — bukan `sort_order+1`.
   Allocator terpadu ditunda ke fitur drag-reorder (sesuai ADR).
2. Rantai mati `from-slot` dihapus (handler + route + `ValidateSlotForExam` + FE `createQuestionFromSlot`) —
   punya bug tenant-unscoped delete & overwrite tanpa guard, zero caller.
3. Gate blueprint-locked ditambah di question PATCH (field spek) & DELETE (409, konsisten dgn rute slot).
4. Tenant scoping di SQL semua mutasi spek (`UpdateExamBlueprintSlot`/`Delete.../BuildQuestionSpecUpdateSQL`
   kini `AND tenant_id = $N`).
5. `ErrFilledRowTypeChange` — AI tidak bisa mengganti bentuk soal baris yang sudah berisi konten;
   ditolak sebagai ToolResult + aturan di skill kisi_kisi.md §7.
6. `ContentComplete` didelegasikan ke `ValidatePayload` (satu pemilik aturan; correct count dari
   subquery options, bukan kolom stored).
7. `IsTemplateSlotLocked` diperbaiki (source_template_id + baris membawa spek).
8. `formatSlotList` AI menandai `Konten soal: ada/belum` per baris; `FindExams` hitung hanya baris ber-spek.
9. Sisa artefak dua-tabel dihapus (Unlinked, banner "Slot kisi-kisi #N", BlueprintSlotID/ForceLink fields).
10. `lifecycle_handler` satu scan completeness (COUNT terpisah dihapus); `ErrExamHasNoSections` eksplisit.

Ditunda sadar: unifikasi allocator sort_order (drag-reorder), keputusan produk `strict_coverage`
(kini dead-flag display-only), FE double-fetch, batching bulk INSERT.
Verifikasi: `go build` + `go test ./internal/...` + `tsc --noEmit` hijau; backend rebuilt +
redeploy → healthz 200, migrasi bersih. E2E walkthrough guru tetap milik user.

---

## Peta reuse (jangan tulis ulang)
- Validasi struktural konten: `internal/domain/questions/payload_validation.go` `ValidatePayload`
- Validasi spek kisi: `blueprintsmodule.ValidateTenantKisiKisiPayload` (table-agnostic, tetap)
- Normalizer kisi: `domain/blueprints/kisi_item.go` (tetap dipakai)
- Audit AI: pola `insertAIDomainAudit` / `AIAudit` (ai_mutations.go)
- Idempotency mutasi AI: `auditedToolRegistry` + `ai_tool_executions` (tak berubah)
- Trigger `correct_count` (000013) → dipakai query kelengkapan MC

## Risiko & mitigasi
- **Build merah di tengah refactor** (modul saling impor): urutan fase 2→3 diselesaikan dalam satu
  wave sebelum checkpoint build; commit per fase tetap dibuat di branch kerja.
- **Ordering per-section vs exam-wide**: tanpa unique constraint dulu; helper posisi dipertahankan;
  drag-reorder (fitur berikutnya) yang akan merapikan — didokumentasikan di ADR.
- **`question_type` NOT NULL utk baris spek-saja**: AI selalu kirim bentuk; jalur manual default
  `multiple_choice` — dicatat di ADR.

## Verification (ringkas)
1. `go build ./...`, `go test ./internal/...`, `tsc --noEmit` — semua hijau.
2. Live E2E Fase 8 di atas (alur guru lengkap draft→publish-blocked→publish).
3. Cek DB: `\d exam_questions` berisi kolom spek; `exam_blueprint_slots` tidak ada.
