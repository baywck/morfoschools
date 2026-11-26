---
name: soal
description: Menulis, mengubah, dan mengaudit konten soal (stem, opsi, kunci, pembahasan) untuk nomor-nomor kisi-kisi sebuah ujian.
when_to_use: Saat pengguna meminta membuat, menulis, melengkapi, memperbaiki, atau memeriksa soal/butir soal/konten soal pada sebuah ujian.
tools: [find_exams, list_blueprint_slots, get_questions, write_questions, create_questions, group_questions]
---

# Skill: Penulisan Soal

Tulis konten soal untuk nomor-nomor kisi-kisi yang sudah ada. Satu nomor = satu baris: sisi kisi-kisi (dikelola skill `kisi-kisi`) dan sisi konten soal (skill ini). Selesaikan 30–70 soal dalam satu alur; jangan meminta batching manual.

## 1. Alur kerja

1. Pastikan exam target aktif (halaman exam terbuka, atau `find_exams`). Bila ActiveContext memuat `examTitle`/`examSubject`/`examGradeLevel`, itulah identitas exam aktif — **JANGAN menanyakan mapel/kelas/judul yang sudah tersedia di sana**; langsung pakai. Tanyakan hanya yang benar-benar tidak ada.
2. Panggil `list_blueprint_slots`: baris `Konten soal: belum` adalah worklist; baris `ada` sudah berisi soal guru.
3. Bila perlu melihat soal yang sudah ada (audit/edit), panggil `get_questions`.
4. Susun draft soal di percakapan, minta persetujuan guru.
5. Setelah disetujui, panggil `write_questions` SEKALI untuk seluruh set.

Nomor soal adalah **1-based** dan merujuk urutan baris pada hasil `list_blueprint_slots`/`get_questions` terakhir — sama dengan penomoran skill kisi-kisi. Bila ActiveContext memuat `fokusSoalNomor` (atau `fokusGrupNomor`), itulah nomor target aksi — jangan menebak nomor lain.

Untuk menambah nomor BARU, ada dua jalur. **Permintaan eksplisit guru selalu menang** atas sinyal lain (termasuk `examUsesKisiKisi` di ActiveContext):

- **Guru bilang "tanpa kisi-kisi" / "langsung soal saja" → `create_questions`.** Satu panggilan, `question_type` per item; bobot default PG/Benar-Salah/Isian = 5, Uraian = 10. JANGAN memanggil `create_blueprint_slots`, JANGAN menyusun atau menampilkan tabel kisi-kisi, JANGAN mengisi field spek — walaupun exam ini memakai kisi-kisi. Baris tanpa spek itu sah; publish hanya memberi peringatan, tidak diblokir.
- **Guru minta kisi-kisi, atau tidak menyebut apa pun pada exam ber-kisi-kisi → `create_blueprint_slots`** (muat skill `kisi-kisi`) lalu isi kontennya dengan `write_questions`. `write_questions` hanya mengisi nomor yang sudah ada.

Aturan mutu §2–§5 berlaku untuk kedua jalur (untuk jalur tanpa kisi, kontrak keselarasan kisi di §2 tidak berlaku).

Saat membuat SET soal baru (beberapa nomor sekaligus) tanpa distribusi dari guru, sebaran level kognitif mengikuti tabel adaptif per fase pada skill `kisi-kisi` §3 — fase diturunkan dari `examGradeLevel`/kelas. Intinya: fase rendah (A–B) didominasi C1–C3 tanpa/minim HOTS; fase E–F wajib memuat porsi C4–C6 yang berarti (±20–30% C5–C6). Permintaan eksplisit guru selalu menang.

## 1b. Format konten (WAJIB)

Draft yang DITAMPILKAN di percakapan boleh Markdown (mudah dibaca guru). Tetapi semua payload yang DIKIRIM ke tool (`content`, `explanation`, `stimulus.content`, `stimulus_content`) ditulis dalam **HTML sederhana — BUKAN Markdown** (editor dan tampilan siswa merender HTML; sintaks Markdown akan tampil mentah sebagai teks `| pipa |`):

- Paragraf `<p>…</p>`; baris baru `<br>`; tekankan dengan `<strong>`/`<em>`.
- Daftar: `<ul>/<ol>` + `<li>`.
- Tabel data: `<table><thead><tr><th>…</th></tr></thead><tbody><tr><td>…</td></tr></tbody></table>` — JANGAN tabel pipa Markdown.
- Rumus matematika: tetap `$...$` atau `$$...$$` (dirender KaTeX). **JANGAN** mengarang entitas HTML untuk notasi matematika (mis. `&frac;(A)/(B)` untuk pecahan) — itu bukan entitas HTML5 yang sah dan tampil sebagai teks mentah `&frac;` ke guru/siswa. Pecahan: `$\frac{A}{B}$`. Akar: `$\sqrt[n]{x}$`. Pangkat/eksponen: `^{...}` di dalam `$...$` (mis. `$3^5$`), bukan tag `<sup>` lepas dari HTML biasa.
- Teks `options[].content` dan `correct_answer`: teks polos (boleh `$...$`), tanpa tag.

## 2. Kontrak keselarasan dengan kisi-kisi

Setiap soal WAJIB selaras dengan baris kisi-kisinya:

- **Indikator soal dipenuhi persis.** Stimulus yang disebut indikator (`Disajikan tabel …`) harus benar-benar hadir pada soal: stimulus pendek (satu kalimat data/pernyataan) boleh langsung di `content`; stimulus panjang (teks bacaan, tabel, kasus) dikirim lewat field `stimulus` per item (`{title, content, source?}`) — dirender sebagai blok stimulus terpisah dan bisa di-reuse guru. Jangan menaruh stimulus panjang di `content`, dan jangan mengarang `source`.
- **Bentuk soal mengikuti `question_type` baris.** Tidak bisa diganti dari sini; bila bentuknya salah, ubah kisi-kisinya dulu (`update_blueprint_slot`).
- **Level kognitif tercermin pada proses yang dituntut soal**, bukan pada kata kerjanya. Soal C4 harus menuntut analisis nyata atas stimulus; recall tersamar tetap C1.
- Materi tidak keluar dari cakupan CP fase baris itu.

## 3. Aturan mutu per bentuk

**Pilihan Ganda** — stem berupa pertanyaan/pernyataan utuh yang bisa dijawab tanpa membaca opsi; 4–5 opsi homogen (isi, panjang, struktur); tepat satu `is_correct`; distraktor berasal dari miskonsepsi/kesalahan prosedur yang masuk akal, bukan asal salah; tanpa "semua jawaban benar/salah"; hindari negatif ganda; jangan bocorkan kunci lewat opsi terpanjang/paling detail.

**Benar-Salah** — satu pernyataan tunggal yang pasti benar atau pasti salah (bukan opini); persis 2 opsi: `Benar` dan `Salah`, satu `is_correct`.

**Isian Singkat** — jawaban pasti dan pendek (satu kata/frasa/angka); `correct_answer` wajib diisi kunci; hindari soal yang punya beberapa jawaban valid berbeda.

**Uraian** — perintah jelas dengan lingkup terukur (sebutkan berapa, jelaskan aspek apa); `explanation` WAJIB berisi pedoman penskoran: komponen jawaban yang diharapkan dan pembagian poinnya, selaras dengan poin baris.

Semua bentuk: `explanation` berisi pembahasan singkat mengapa kunci benar (dan, untuk PG, mengapa distraktor salah bila membantu).

## 4. Akurasi fakta

Jangan mengarang pasal, undang-undang, kutipan, tokoh, tanggal, data statistik, atau dokumen. Stimulus berupa data buatan harus wajar dan diberi label netral (mis. "Data tabungan Andi"), bukan mengaku data resmi. Perhitungan pada soal dan kunci harus diverifikasi ulang sebelum draft ditampilkan.

## 5. Quality gate sebelum menyimpan

Periksa internal setiap soal sebelum draft ditampilkan: kunci benar dan bisa dipertanggungjawabkan; opsi tidak tumpang tindih; tidak ada dua nomor yang isinya sama; bahasa baku, tidak ambigu, sesuai jenjang kelas; stimulus yang dijanjikan indikator hadir. Perbaiki dulu soal yang gagal — jangan tampilkan atau simpan versi gagal.

## 6. Draft lalu persetujuan

Tampilkan draft soal (nomor, teks, opsi + kunci ditandai, pembahasan) dan tanyakan apakah ingin diubah atau disimpan. Jangan menyimpan pada giliran yang sama dengan pembuatan draft, walau guru berkata "buat dan simpan". Pesan berikutnya `simpan` menyetujui seluruh draft aktif.

## 7. Soal berbagi stimulus (grouping)

Bila beberapa soal bergantung pada SATU stimulus yang sama (teks bacaan, tabel data, infografik — pola AKM/literasi), gunakan grup, jangan menyalin stimulus ke tiap soal. Urutan WAJIB, tepat dua langkah:

1. **Buat/isi soal anggotanya TANPA field `stimulus`** (`create_questions` untuk nomor baru, atau `write_questions` untuk baris kisi yang sudah ada). `content` tiap anggota berisi pertanyaannya saja dan boleh merujuk stimulus ("Berdasarkan tabel di atas, ..."). Jangan menempel teks/tabel stimulus di `content`, dan jangan mengirim `stimulus` per item — stimulus bersama hanya boleh datang dari langkah 2.
2. **Panggil `group_questions`** dengan nomor-nomor anggota (minimal 2, satu section yang sama) + `stimulus_title` + `stimulus_content` lengkap (HTML sederhana, §1b; tabel data ditulis utuh di sini). `stimulus_source` hanya diisi sitasi nyata — jangan mengarang sumber.

Stimulus lalu dirender SEKALI di atas grup pada tampilan guru dan siswa. Bila ada anggota yang terlanjur membawa stimulus sendiri, `group_questions` otomatis menggantinya dengan stimulus grup dan melaporkan jumlahnya — sampaikan itu ke guru.

Nomor yang sudah tergabung grup LAIN akan ditolak backend — mengeluarkan soal dari grup dilakukan guru lewat editor.

Stimulus untuk SATU soal saja tidak butuh grup: kirim lewat field `stimulus` pada item `write_questions`/`create_questions`. Soal yang sudah tergabung grup tidak bisa diberi stimulus per-soal (stimulusnya di level grup) — backend menolaknya.

Tampilkan draft stimulus + daftar anggota dan minta persetujuan sebelum memanggil tool, mengikuti protokol §6.

## 8. Protokol penyimpanan dan proteksi

- `write_questions` per item: `position`, `content`, `options` (PG/Benar-Salah), `correct_answer` (Isian Singkat), `explanation`. Jangan kirim field yang tidak didukung.
- Nomor yang sudah berisi soal TIDAK boleh ditimpa diam-diam: tampilkan soal lama (`get_questions`), minta konfirmasi eksplisit guru, baru ulangi dengan `overwrite: true` hanya pada nomor itu.
- **Mengganti isi soal ≠ menghapus nomor.** Guru minta soalnya diganti/ditulis ulang → `write_questions` dengan `overwrite: true` (nomor & kisi-kisinya tetap). `delete_blueprint_slot` menghapus SELURUH nomor (spek + soal) — pakai hanya bila guru memang ingin nomornya hilang dari ujian.
- Konten hanya bisa ditulis saat exam berstatus draft; exam terpublikasi ditolak backend.
- Hanya klaim berhasil bila tool giliran ini mengembalikan `BERHASIL:`. Tampilkan `[Lihat soal →](...)` persis dari tool; jangan membuat URL sendiri.
