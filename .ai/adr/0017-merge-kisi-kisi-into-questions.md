# ADR-0017 — Merge exam_blueprint_slots into exam_questions (satu baris, satu nomor)

## Status
Accepted (2026-07-14)

## Context
Guru berpikir dalam satu daftar bernomor: "nomor 5" adalah satu item ujian dengan dua sisi —
spesifikasi kisi-kisi (CP/TP/indikator/level/bentuk/poin) dan konten soal (stem/opsi/kunci).
Model dua tabel (`exam_blueprint_slots` ⟷ `exam_questions` via FK 1:1 partial-unique) memaksa
aplikasi menjaga nomor dan jumlah tetap selaras di setiap jalur tulis. Sistem sudah setengah
bergerak ke model satu-baris: clone template men-seed satu question kosong per slot, create
question meng-auto-mint slot, dan payload frontend sudah membawa field kisi-kisi inline.
Belum ada data produksi dan belum ada layer pengerjaan siswa — biaya migrasi minimal.

## Decision
1. Kolom spesifikasi kisi-kisi dipindah menjadi kolom di `exam_questions`; tabel
   `exam_blueprint_slots`, kolom `exam_questions.blueprint_slot_id`, dan endpoint
   assign-question dihapus.
2. `exam_questions.sort_order` menjadi satu-satunya nomor item (0-based storage, 1-based
   display). Tanpa `UNIQUE(exam_id, sort_order)` dahulu; integritas urutan dijaga service —
   constraint menyusul bersama fitur drag-to-reorder.
3. Baris boleh spek-saja (`content = ''`) atau konten-saja (kolom spek NULL) selama exam draft.
4. Kelengkapan DIHITUNG, tidak disimpan sebagai flag (flag drift; computed tidak bisa bohong).
   Definisi tunggal di `internal/domain/questions` (reuse aturan `ValidatePayload`).
5. Publish gate: BLOKIR bila ada konten soal tidak lengkap (menyebut nomor); WARNING
   (non-blocking) bila spesifikasi kisi-kisi tidak lengkap.
6. `question_type` tetap NOT NULL: baris spek-saja wajib punya bentuk (AI mewajibkan; jalur
   manual default `multiple_choice`).
7. Tetap terpisah: `blueprint_templates` + `blueprint_template_slots` (pustaka reusable,
   spek-by-nature) dan header `exam_blueprints` (title/status-locked/lineage/totals).
8. Kolom `akm_konten/akm_konteks/akm_proses/akm_level` tidak dibawa (tidak ada referensi kode).
9. Kontrak tool AI tidak berubah di mata model; hanya implementasi store yang di-re-point.

## Consequences
- Drift nomor/jumlah antara kisi-kisi dan soal mustahil secara struktural.
- Keranjang "unlinked" hilang; menghapus baris = menghapus item utuh (UI menampilkan warning
  bila baris berkonten).
- Layer delivery siswa (belum dibangun) wajib memfilter `published` + kelengkapan konten.
- Subsistem domain tanpa pemanggil produksi dihapus: `proposal_plan.go`, `slot.go`,
  `slot_edit.go`, `ValidateCreateSlots`.
- Bug laten `IsTemplateSlotLocked` (kolom `s.tenant_id` tidak ada) ikut diperbaiki.

## Tracking
Rencana eksekusi + progres: `.ai/plans/merge-kisi-kisi-questions.md`.
