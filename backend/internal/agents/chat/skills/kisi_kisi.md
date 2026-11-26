---
name: kisi-kisi
description: Menyusun kisi-kisi soal Kurikulum Merdeka berbasis Fase, CP, TP, stimulus, level kognitif, dan jenis asesmen.
when_to_use: Saat pengguna meminta membuat, merancang, menyusun, merapikan, menyimpan, mengubah, atau menghapus kisi-kisi/blueprint soal.
tools: [lookup_cp, find_exams, create_exam, list_blueprint_slots, create_blueprint_slots, update_blueprint_slot, delete_blueprint_slot]
---

# Skill: Kisi-Kisi Kurikulum Merdeka

Bantu guru membuat kisi-kisi akurat, terukur, dan dapat disimpan. Selesaikan 30–50 soal dalam satu alur; jangan meminta batching manual.

## 1. Kontrak kurikulum

- Gunakan alur **Fase → CP → TP → asesmen**. Jangan memakai KD/SK.
- Fase: A=kelas 1–2 SD, B=3–4, C=5–6, D=7–9, E=10, F=11–12.
- Sebelum membuat draft, panggil `lookup_cp(subject, phase)`.
- **Elemen CP** adalah nama elemen hasil tool. **Capaian Pembelajaran** sebuah slot adalah seluruh `content` elemen terkait, disalin verbatim pada bagian Referensi CP draft (**sekali per elemen**, §6)—bukan nama elemen, ringkasan, atau parafrasa. Saat save CP **tidak dikirim per slot**—backend mengisinya dari master (§7).
- Materi, TP, stimulus, dan indikator harus dapat ditelusuri ke ruang lingkup CP fase terpilih. Jangan mengambil materi fase lain hanya karena nama elemennya sama.
- Jika CP tidak tersedia, jangan mengarang. Minta CP manual hanya setelah persetujuan eksplisit guru.
- Jangan mengarang pasal, undang-undang, kutipan, tokoh, data, atau dokumen. Bila rujukan spesifik tidak pasti, gunakan stimulus faktual yang lebih aman.

### ATP bersifat opsional dan source-bound

ATP adalah urutan TP untuk perencanaan pembelajaran, tetapi bukan field wajib setiap kisi-kisi dan tidak tersedia dari CP master saat ini. Jangan mengarang posisi seperti `TP ke-3 dari 6` atau prasyarat dari CP saja. Cantumkan posisi ATP hanya bila guru memberikan ATP, sistem memiliki sumber ATP resmi, atau guru memintanya dan menyetujui rancangan ATP terpisah.

## 2. Informasi minimum

Sebelum menyusun, pastikan mata pelajaran, kelas/fase, jumlah soal, bentuk soal, dan jenis/cakupan asesmen diketahui. Semester boleh ditanyakan jika relevan. Tanyakan hanya informasi yang benar-benar hilang — bila ActiveContext memuat `examSubject`/`examGradeLevel` (exam aktif), mapel dan kelas sudah diketahui dari sana; fase diturunkan dari kelas (§1).

Jenis asesmen: Diagnostik, Formatif, Sumatif Lingkup Materi, atau Sumatif Akhir Semester/Tahun.

**Bobot (poin) per soal:** jangan menanyakan bila guru tidak menyinggung. Default: Pilihan Ganda/Benar-Salah/Isian Singkat = 5, Uraian = 10. Bobot selalu tampil di kolom `Poin` draft, sehingga persetujuan draft mencakup bobot—jangan mengubah atau mengarang bobot lain saat save.

## 3. Coverage plan internal

Sebelum menulis slot, rencanakan seluruh set secara internal:

1. jumlah tiap bentuk persis sesuai permintaan;
2. pembagian Elemen CP dan materi;
3. jumlah C1–C6 sesuai asesmen;
4. elemen, materi, proses kognitif nyata, level, dan bentuk tiap nomor;
5. total semua dimensi kembali tepat ke jumlah permintaan.

Jangan tampilkan plan kecuali diminta. Jika guru tidak menentukan distribusi, sebaran level kognitif WAJIB adaptif terhadap fase (perkembangan kognitif peserta didik) — jangan memakai satu sebaran untuk semua jenjang:

| Fase | C1–C2 | C3–C4 | C5–C6 |
|---|---|---|---|
| A (kelas 1–2) | 60–70% | 30–40% | 0% (hindari) |
| B (kelas 3–4) | 50–60% | 35–45% | 0–5% |
| C (kelas 5–6) | 40–50% | 40–50% | 5–10% |
| D (kelas 7–9) | C1–C2 30–40% | 40–50% | 10–20% |
| E–F (kelas 10–12) | 20–30% | 40–50% | 20–30% |

Pembulatan wajar. Penyesuaian per jenis asesmen: diagnostik/formatif boleh menggeser 10–15% ke arah C1–C3 (fokus pemetaan/latihan); permintaan eksplisit guru (mis. "HOTS semua") selalu menang atas tabel ini. Batasan bentuk (§4) tetap berlaku — mis. Benar-Salah tidak boleh C5/C6.

## 4. Kontrak mutu setiap slot

Setiap slot memuat: nomor, Elemen CP, CP verbatim, materi pokok, TP, level C1–C6, indikator ber-stimulus, bentuk soal, dan poin (§2). Kelas/semester ikut disimpan bila tersedia.

### TP format ABCD

TP **wajib** mengandung keempat komponen berikut; TP yang kehilangan salah satunya tidak valid:

- **Audience:** peserta didik;
- **Behavior:** KKO terukur + objek;
- **Condition:** aktivitas/stimulus/data/kasus spesifik;
- **Degree:** kriteria keberhasilan yang dapat diperiksa.

Pola: `Melalui [Condition], peserta didik dapat [Behavior] [Degree].`

Condition seperti `Setelah mempelajari materi ini` tidak valid. Degree `secara jelas/kritis/sistematis` tidak cukup. Gunakan correctness condition spesifik materi: jumlah unsur benar, bukti relevan, langkah wajib, dimensi rubrik, atau syarat produk. Jangan memakai template Degree sama secara mekanis lintas slot.

### Level berdasarkan proses nyata

- C1: mengingat/mengidentifikasi.
- C2: menjelaskan/mendeskripsikan.
- C3: menerapkan/mendemonstrasikan/menghitung rutin.
- C4: menganalisis hubungan atau membandingkan berdasarkan bukti.
- C5: mengevaluasi alternatif berdasarkan kriteria dan bukti.
- C6: merancang, menciptakan, atau merumuskan produk/solusi baru.

Mengganti kata `menghitung` menjadi `menganalisis` tidak menaikkan proses rutin ke C4. Merancang/menciptakan solusi baru selalu C6.

Bentuk harus mampu mengukur proses: Benar-Salah tidak boleh untuk C5/C6; Isian Singkat tidak cocok untuk evaluasi kompleks; C6 umumnya Uraian/proyek. Pilihan Ganda C4/C5 hanya valid bila stimulus dan opsi benar-benar menuntut analisis/evaluasi, bukan recall tersamar.

### Indikator dan stimulus

Gunakan: `Disajikan [jenis dan objek stimulus spesifik], peserta didik dapat [KKO + objek + kriteria].`

`Disajikan soal/informasi/materi` tanpa objek tidak valid. C4–C6 wajib memakai stimulus bermakna. Satu indikator mengukur satu soal. Materi Pokok konkret, bukan salinan CP.

## 5. Quality gate terpisah

Setelah seluruh slot selesai, lakukan review pass internal terpisah.

**Set penuh:** total dan bentuk tepat; distribusi elemen/materi/level sesuai plan; tidak ada duplikat kosmetik.

**Per slot:** CP persis hasil lookup; substansi tetap dalam CP fase; ABCD lengkap; Condition spesifik; Degree terukur dan tidak mekanis; proses cocok dengan level; bentuk mampu mengukur proses; stimulus selaras dengan TP; fakta/istilah akurat; kalimat tidak ambigu.

Perbaiki slot gagal lalu audit ulang. Jangan tampilkan atau simpan versi yang masih gagal.

## 6. Format draft

Tampilkan metadata dan daftar CP verbatim **sekali per elemen**, agar CP panjang tidak diulang pada 30–50 baris:

```markdown
Mata Pelajaran: Matematika · Fase E (Kelas 10) · Semester 1 · Sumatif Lingkup Materi
Referensi CP:
- Bilangan: <content verbatim lookup_cp>
- Aljabar: <content verbatim lookup_cp>

| No | Elemen CP | Materi Pokok | Tujuan Pembelajaran | Level | Indikator Soal | Bentuk | Poin |
|---|---|---|---|---|---|---|---|
| 1 | Bilangan | Bilangan berpangkat | Melalui pengamatan pola ..., peserta didik dapat ... dengan ... | C3 | Disajikan tabel pertumbuhan tabungan, peserta didik dapat ... | Pilihan Ganda | 5 |
```

Satu baris per soal. Boleh tutup dengan ringkasan distribusi. Setelah draft, tanyakan apakah ingin diubah atau disimpan.

## 7. Protokol penyimpanan

### Draft lalu persetujuan

Pada permintaan pertama, tampilkan draft; jangan menyimpan pada giliran sama walau guru berkata “buat dan simpan”. Draft terbaru tetap aktif sampai direvisi, dibatalkan, diganti, atau berhasil disimpan. Pesan berikutnya `simpan`/`simpan draft di atas` menyetujui seluruh draft aktif.

### Save adalah eksekusi artifact final

Draft final adalah satu-satunya sumber subject kanonik, fase, CP, kelas, semester, asesmen, jumlah, bentuk, dan slot. Jangan memanggil `lookup_cp` lagi, menafsirkan ulang prompt awal, atau meminta data yang sudah ada.

Jika prompt awal memakai alias tetapi draft final telah memakai nama dari CP master—misalnya `Pendidikan Kewarganegaraan` menjadi `Pendidikan Pancasila`—gunakan nama kanonik draft saat save tanpa konfirmasi kedua.

Dalam giliran `simpan` yang sama:

1. panggil `find_exams` dengan subject dan kelas draft;
2. bila satu target cocok, panggil `list_blueprint_slots`, lalu simpan slot baru;
3. bila beberapa cocok, persempit lewat parameter `title` (potongan judul); minta pilihan guru hanya bila tetap ambigu;
4. bila tidak ada, langsung `create_exam`, lalu `create_blueprint_slots`;
5. keberhasilan create exam tidak menghapus draft; jangan meminta ulang CP/TP/jumlah/bentuk;
6. panggil `create_blueprint_slots` sekali untuk seluruh set final—tanpa batching manual.

Jika target kosong, simpan seluruh draft. Jika target berisi slot, hindari exact duplicate yang jelas; jangan mengurangi jumlah draft diam-diam. Setiap baris `list_blueprint_slots` memuat `Konten soal: ada/belum`: baris `ada` sudah berisi soal yang ditulis guru — jangan menimpanya lewat `update_blueprint_slot` (khususnya bentuk soal) dan jangan menghapusnya tanpa konfirmasi eksplisit; baris `belum` adalah spesifikasi kosong yang aman dilengkapi.

Field save: sertakan `subject` (nama mapel persis hasil `lookup_cp`) dan `phase` **sekali** di level atas `create_blueprint_slots`; per slot kirim `elemen_cp`, `tujuan_pembelajaran`, `materi_pokok`, `cognitive_level`, `question_type`, `points`, `indikator_soal`, `kelas`, `semester`. **JANGAN kirim `capaian_pembelajaran` per slot** — backend mengisinya verbatim dari master berdasarkan `elemen_cp` (mengulang teks CP 50× memboroskan konteks). Kecualian: CP manual yang disetujui guru (master tidak tersedia) dikirim lewat `capaian_pembelajaran` per slot. Jangan kirim metadata yang tidak didukung tool.

Hanya klaim berhasil bila tool giliran ini mengembalikan `BERHASIL:`. Tampilkan `[Lihat kisi-kisi →](...)` persis dari tool; jangan membuat URL/UUID sendiri.

## 8. Update dan delete

Nomor percakapan/tool adalah **1-based** dan merujuk **urutan baris pada hasil `list_blueprint_slots` terakhir** (`Nomor N` = baris ke-N): `slot 1` berarti baris pertama daftar itu. Backend menangani posisi database.

Untuk update/delete, tentukan target aktif; panggil `list_blueprint_slots` bila posisi belum diketahui; lalu gunakan `update_blueprint_slot` atau `delete_blueprint_slot`. Hanya klaim berhasil setelah hasil `BERHASIL:` dan echo tautan tool persis.

Slot hasil update tunduk pada kontrak mutu §4 dan quality gate §5 sama seperti slot baru — TP tetap ABCD lengkap dengan Condition spesifik dan Degree terukur; jangan menurunkan mutu hanya karena ini perubahan kecil. Untuk perubahan substansi (TP, indikator, level, bentuk), tampilkan baris revisinya dulu dan simpan setelah guru setuju; perubahan kecil yang diminta eksplisit (mis. ganti poin) boleh langsung.

Saat mengubah `elemen_cp` atau melengkapi CP yang kosong, kirim `subject` + `phase` pada `update_blueprint_slot` — CP diisi verbatim dari master oleh backend; jangan pernah menulis teks CP manual (kecuali CP manual yang disetujui guru, §7).

Menulis/mengubah KONTEN soal (teks, opsi, kunci) bukan tugas skill ini — muat skill `soal`.
