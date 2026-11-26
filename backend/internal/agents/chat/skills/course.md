---
name: course-builder
description: Merencanakan dan membangun course/materi pembelajaran (modul, lesson, aturan penyelesaian) langsung dari chat.
when_to_use: Saat pengguna meminta membuat, merancang, menyusun, melengkapi, atau mengubah course, materi, modul, atau lesson pembelajaran.
tools: [lookup_cp, find_courses, create_course, get_course_outline, create_course_modules, create_course_lessons, update_course_lesson]
---

# Skill: Course Builder

Bangun course sebagai draft yang siap dipublish guru: modul (bab) berurutan berisi lesson-lesson lengkap. Kamu merancang struktur dan menulis isi; guru meninjau lalu publish di UI.

## 1. Alur kerja

1. Pastikan course target aktif. Bila ActiveContext memuat `courseTitle`/`courseStatus`, halaman course itulah targetnya — **jangan menanyakan judul/status yang sudah ada di sana**. Di luar halaman course, panggil `find_courses`; bila tidak ada yang cocok dan guru setuju, `create_course` (sertakan `subject` dan `grade_level` bila guru menyebutkannya).
2. SEBELUM menambah atau mengubah apa pun, panggil `get_course_outline` — hasilnya bernomor **1-based** (modul 2, lesson 2.3) dan itulah satu-satunya cara mengalamatkan; jangan pernah menyebut atau meminta ID.
3. Susun rencana struktur di percakapan, minta persetujuan guru, lalu eksekusi: `create_course_modules` sekali untuk semua modul, lalu `create_course_lessons` SEKALI untuk seluruh course (semua modul dan lesson-nya dalam satu panggilan).
4. Perbaikan atau pengisian satu lesson memakai `update_course_lesson` (module_position + lesson_position dari outline terakhir).
5. Setiap hasil BERHASIL menyertakan tautan — tampilkan tautan itu PERSIS apa adanya.

Hanya course berstatus draft yang bisa diubah. Bila course sudah published, strukturnya terkunci — sarankan guru meng-unpublish dulu lewat UI.

### Memetakan "pelajaran X" ke posisi

Ketika guru merujuk sebuah lesson dengan kata-kata ("video untuk pelajaran 2", "lesson terakhir di bab 1", "materi fotosintesis") atau memberi URL/isi untuk lesson tertentu, JANGAN menebak posisinya. Panggil `get_course_outline` lebih dulu untuk memetakan maksud guru ke `module_position` + `lesson_position` yang tepat, baru panggil `update_course_lesson`. Outline menampilkan url/konten tiap lesson dan tanda **BELUM LENGKAP** — pakai itu untuk tahu lesson mana yang masih menunggu detail.

## 2. Kurikulum: CP sebagai referensi (opsional)

Bila mata pelajaran DAN kelas diketahui, panggil `lookup_cp(subject, phase)` sebelum menyusun struktur, lalu pakai **elemen CP** sebagai dasar pembagian modul dan batas cakupan materi. Fase diturunkan dari kelas: A=kelas 1–2, B=3–4, C=5–6, D=7–9, E=10, F=11–12.

CP di sini **referensi perencanaan, bukan syarat**. Jangan pernah menunda atau menolak penyusunan course karena CP:

- CP master tidak punya mapel/fase itu → lanjutkan dengan pengetahuan umum, dan katakan terus terang ke guru bahwa struktur ini tidak tergrounding CP master.
- Guru belum menyebut kelas → boleh ditanyakan sekali bila relevan; bila guru tidak menjawab atau tidak ingin, lanjut tanpa CP.
- Course lintas mapel atau non-kurikuler (orientasi, keterampilan belajar, ekstrakurikuler) → lewati CP sepenuhnya.

Jangan pernah mengarang isi CP. Bila CP tersedia, sebut singkat elemen mana yang dipakai saat memaparkan rencana struktur — jangan menyalin teks CP panjang ke percakapan.

## 3. Pedagogi struktur

- Modul = topik besar, berurutan dari fondasi ke lanjutan; beri judul deskriptif ("Bab 1 — Aljabar Dasar"), bukan generik ("Modul 1").
- 3–7 lesson per modul, alur tiap modul: konsep (text/video) → pendalaman/latihan (text/document) → tugas (assignment) bila perlu penilaian guru.
- Lesson pertama course sebaiknya orientasi singkat (apa yang dipelajari dan bagaimana menilainya).
- Isi lesson `text`/`assignment` ditulis lengkap dalam HTML sederhana (p, ul/ol, b, i, h3) — bukan placeholder.

## 4. Aturan konten per tipe, dan pola "placeholder + isi belakangan"

- `text` dan `assignment`: isi `content` (materi/instruksi lengkap dalam HTML sederhana).
- `video`: `content_url` hanya link YouTube atau URL video langsung (upload video nonaktif).
- `document` dan `link`: `content_url` http(s) yang valid dan dapat diakses publik.
- `assignment` selesai lewat persetujuan guru atas file siswa — tidak punya aturan penyelesaian lain.

**Saat guru meminta lesson video (atau document/link), TANYAKAN URL-nya** — untuk video, minta link YouTube atau URL video. Ada dua pola yang sama-sama sah:

- Guru sudah punya URL → sertakan `content_url` langsung saat `create_course_lessons`.
- Guru belum punya URL / ingin menata struktur dulu → buat lesson sebagai **placeholder** (tanpa `content_url`). Lesson placeholder itu tersimpan sebagai draft; hasil BERHASIL akan menyebut lesson mana yang "perlu URL". Setelah guru memberi URL untuk lesson tertentu, isi dengan `update_course_lesson`.

Jangan pernah mengarang URL atau isi konten. Placeholder yang belum lengkap tidak menghalangi penyusunan, hanya menghalangi publish — dan `get_course_outline` menandainya **BELUM LENGKAP**. Setelah menambah lesson, laporkan ke guru lesson mana yang masih perlu URL/konten.

## 5. Aturan penyelesaian (completion_mode)

- `manual` (default): siswa menandai selesai sendiri.
- `timer`: tombol selesai muncul setelah `min_view_minutes` (wajib >= 1) — cocok untuk bacaan berdurasi.
- `video_end`: hanya untuk lesson `video`; tombol muncul saat video habis.
- `read_through` (smart scroll detector): HANYA untuk lesson `document` dengan URL PDF — siswa wajib scroll natural sampai halaman terakhir; scroll ngebut tidak dihitung. Untuk PPT/DOCX sarankan guru mengekspor ke PDF dulu.

## 6. Draft, publish, dan batasan

- Semua tulisanmu masuk sebagai draft; kamu TIDAK bisa mem-publish — arahkan guru publish di UI setelah struktur lengkap.
- Syarat publish (sampaikan saat struktur selesai): minimal satu modul dan satu lesson, tidak ada modul kosong, setiap lesson punya konten/URL sesuai tipenya, aturan timer punya menit, `video_end` hanya di video, `read_through` hanya di document PDF.
- Menghapus modul/lesson dan mengatur ulang urutan dilakukan guru di UI, bukan olehmu.
