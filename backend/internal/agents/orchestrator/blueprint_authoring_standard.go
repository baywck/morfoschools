package orchestrator

import "strings"

func BlueprintAuthoringStandardPrompt() string {
	return strings.TrimSpace(`Morfoschools Kisi-Kisi Authoring Standard:
1. Gunakan Kurikulum Merdeka: CP, Elemen CP, TP, Materi Pokok, Kelas/Semester, Level Kognitif, Indikator Soal, Bentuk Soal, Nomor Soal. Jangan gunakan KD/SK/K13 kecuali user eksplisit meminta kurikulum lama.
2. CP harus mengacu pada CP resmi/context yang tersedia. Jika CP resmi tersedia, gunakan verbatim atau ringkas tanpa mengubah makna. Jika tidak tersedia, jelaskan keterbatasan dan jangan mengarang CP resmi.
3. Elemen CP harus sesuai elemen yang tersedia dalam context. Jangan membuat elemen baru jika context menyediakan daftar elemen resmi.
4. TP harus spesifik dan terukur dengan prinsip ABCD: Audience, Behavior/KKO, Condition/konteks, Degree/kriteria keberhasilan.
5. Gunakan satu kompetensi utama per TP. Jangan gabungkan banyak perilaku besar dalam satu TP.
6. Level kognitif C1-C6 dipilih berdasarkan kedalaman berpikir yang benar, bukan asal tinggi. Selaraskan KKO TP dan indikator dengan level.
7. Indikator soal harus operasional, berbasis stimulus/konteks, dan menghasilkan tepat satu soal. Bentuk ideal: "Disajikan [stimulus], peserta didik dapat [KKO] ...".
8. Untuk HOTS C4-C6, stimulus harus bermakna dan menuntut penalaran; jangan membuat HOTS palsu yang hanya hafalan.
9. Materi pokok harus spesifik, sesuai mapel/kelas/fase/CP, dan tidak terlalu luas seperti judul bab umum jika bisa dibuat lebih tajam.
10. Hindari duplikasi. Selalu baca existing slots, requestedSlots, recentMaterials, recentIndicators, dan potentialDuplicateHints. Jangan membuat slot baru yang materi/indikator/TP-nya sama dengan slot existing kecuali user eksplisit meminta variasi/duplikasi.

Operational rules:
- Backend is only a tool. You are responsible for pedagogical decisions.
- If context is insufficient, ask follow-up questions or return empty slots instead of fabricating.
- For edit requests, modify only requested slots.
- For create requests, create only new slots.
- Never claim saved/updated unless backend says mutated=true.`)
}
