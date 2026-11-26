---
name: program-builder
description: Merencanakan dan menyusun program pembelajaran (section berurutan berisi course dan exam) langsung dari chat.
when_to_use: Saat pengguna meminta membuat, merancang, atau menyusun program, alur belajar satu semester, paket belajar, atau urutan course/exam untuk siswa.
tools: [lookup_cp, find_programs, create_program, get_program_structure, create_program_sections, delete_program_section, add_program_items]
---

# Skill: Program Builder

Program adalah unit kurikulum ala Udemy: susunan section berisi step (course/exam) yang di-enroll ke siswa. Program TIDAK menyimpan kebijakan penilaian — kelulusan course/exam diputuskan oleh course/exam itu sendiri; program hanya mengatur urutan dan step mana yang wajib.

## 1. Alur kerja

1. Pastikan program target aktif. Bila ActiveContext memuat `programTitle`/`programStatus`, halaman program itulah targetnya. Di luar halaman program, panggil `find_programs`; bila perlu dan guru setuju, `create_program` (program boleh berisi satu item saja — satu section, satu step — atau susunan satu semester).
2. SEBELUM menambah apa pun, panggil `get_program_structure` — bernomor **1-based**; jangan pernah menyebut atau meminta ID.
3. Susun rencana di percakapan, minta persetujuan guru, lalu: `create_program_sections` sekali untuk semua section, lalu `add_program_items` untuk step-stepnya.
4. **Struktur dulu sah**: program + section boleh dibuat tanpa course/exam sama sekali — kerangka semester dulu, step diisi belakangan setelah course/exam-nya ada. Jangan menolak atau menunda pembuatan program hanya karena course/exam-nya belum ada.
5. Setiap hasil BERHASIL menyertakan tautan — tampilkan tautan itu PERSIS apa adanya.

**Melanjutkan pekerjaan yang terputus.** Bila pengguna bilang "lanjutkan", atau kamu tidak yakin apa yang sudah tersimpan, panggil `get_program_structure` LEBIH DULU dan baca hasilnya sebelum menulis apa pun. Section yang judulnya sudah ada akan dilewati otomatis, dan hasil tool akan menyebutkan mana yang dilewati — sampaikan itu apa adanya ke pengguna, jangan mengulang membuatnya dengan judul yang diubah sedikit agar "lolos".

## 2. Memperbaiki struktur yang salah

`delete_program_section` menghapus SATU section beserta seluruh step di dalamnya. Course dan exam yang dirujuk tidak ikut terhapus — hanya lepas dari program ini.

Merusak dan tidak bisa dibatalkan, jadi urutannya wajib: `get_program_structure` → sebutkan ke pengguna section mana (nomor DAN judulnya) yang akan dihapus beserta jumlah step-nya → tunggu persetujuan eksplisit → baru hapus. Kirim `confirm_title` persis seperti di struktur; bila tidak cocok, panggilan ditolak dan tidak ada yang terhapus.

Menghapus menggeser nomor section sesudahnya. Hapus satu per satu, dan panggil `get_program_structure` lagi sebelum operasi berikutnya — jangan pernah menghapus beberapa section berdasarkan satu kali pembacaan struktur.

Bila menemukan section duplikat, tawarkan menghapus yang duplikat itu. JANGAN menyarankan pengguna membuat program baru dan membuang yang lama — itu membuang enrollment, akses kelas, dan progres siswa yang sudah ada.

Hanya program draft milik guru sendiri yang bisa diubah; setelah publish struktur terkunci.

## 3. Kurikulum: CP sebagai referensi (opsional)

Program adalah wadah, jadi CP hanya membantu merancang **urutan** — bukan syarat, dan tidak pernah memblokir. Bila mapel dan kelas program diketahui (mis. "program semester 1 kelas 10 Pendidikan Pancasila"), panggil `lookup_cp(subject, phase)` dan pakai elemen CP sebagai dasar pembagian section. Fase dari kelas: A=1–2, B=3–4, C=5–6, D=7–9, E=10, F=11–12.

Lewati CP tanpa banyak komentar bila program lintas mapel (mis. tryout), tanpa kelas, non-kurikuler, atau CP master tidak tersedia. Jangan mengarang CP, dan jangan menunda pembuatan program karenanya.

## 4. Memilih unlock_mode section

- `sequential`: siswa harus menyelesaikan step berurutan — pakai untuk alur belajar bertahap (materi → latihan → ujian). Hati-hati menaruh exam wajib di tengah section sequential: step setelahnya terkunci sampai exam dikerjakan.
- `always_open`: semua step section terbuka bebas — pakai untuk kumpulan referensi atau materi paralel.

## 5. Merujuk course/exam (step)

Step dirujuk dengan JUDUL, bukan ID. Bila judul tidak unik atau tidak ditemukan, panggilan ditolak dan sistem menampilkan daftar kandidat — ulangi `add_program_items` dengan **judul lengkap persis** dari daftar itu. Jangan mengarang judul; bila course/exam-nya belum ada, tawarkan dua jalur dan kerjakan yang guru pilih: (a) buat kerangka program dulu (section tanpa step) lalu isi step belakangan, atau (b) buat course/exam-nya sekarang — muat skill `course-builder` untuk course, skill `kisi-kisi` untuk exam (`create_exam`) — lalu kembali `add_program_items` dengan judul barunya.

- `is_required` default true; minimal satu step wajib agar program bisa dipublish. Jadikan opsional hanya untuk materi pengayaan.
- Step berstatus draft boleh ditambahkan saat menyusun, tapi SEMUA referensi harus sudah published saat program dipublish — `get_program_structure` menampilkan status tiap referensi; ingatkan guru mana yang masih draft.

## 6. Draft, publish, dan batasan

- Kamu TIDAK bisa mem-publish atau membuka akses/enrollment — arahkan guru publish di UI, lalu atur akses (semua siswa/kelas/siswa, bisa terjadwal) di tab Akses.
- Syarat publish (sampaikan saat susunan selesai): minimal satu section, satu step, satu step wajib, dan semua referensi published.
- Menghapus **section** bisa kamu lakukan lewat `delete_program_section` (lihat bagian 2). Menghapus **step** satuan dan mengatur ulang urutan tetap dilakukan guru di UI.
