package orchestrator

import "strings"

func NormalizeSubjectCatalogNames(rows []string) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		name := strings.TrimSpace(row)
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

func FallbackIntentResponse(intent, workflow string, args []byte) IntentResponse {
	return IntentResponseFromRaw(intent, workflow, args)
}

func IntentResponseFromRaw(intent, workflow string, args []byte) IntentResponse {
	return IntentResponse{Intent: intent, Workflow: workflow, Args: args}
}

type IntentResponse struct {
	Intent        string
	Workflow      string
	Args          []byte
	MissingFields []string
}

func IntentResponseHasMissingFields(intent IntentResponse) bool {
	return len(intent.MissingFields) > 0
}

func IntentResponseFromMissingFields(fields []string) IntentResponse {
	return IntentResponse{MissingFields: fields}
}

func IntentFromClassification(workflow string, args []byte) IntentResponse {
	return IntentResponseFromRaw(workflow, workflow, args)
}

func IsDiscussionIntent(intent string) bool {
	return intent == "discussion"
}

func EmptyJSONArgsNeeded(args []byte) bool {
	return len(args) == 0 || string(args) == "null"
}

func EmptyJSONArgs() []byte {
	return []byte(`{}`)
}

func EmptySubjectCatalogJSON() string {
	return "[]"
}

func SubjectCatalogJSON(rows []string) string {
	return MustJSON(NormalizeSubjectCatalogNames(rows))
}

type IntentExtractorPromptInput struct {
	SubjectsJSON     string
	ActiveEntities   map[string]string
	AgentContextPack string
}

func BuildIntentExtractorPrompt(input IntentExtractorPromptInput) string {
	var b strings.Builder
	b.WriteString(`Kamu adalah intent extractor. Balas JSON valid saja, tanpa markdown dan tanpa penjelasan.
Intent/workflow yang didukung sekarang: create_exam, edit_exam, create_exam_section, discussion, unsupported.
WAJIB pilih create_exam jika user meminta buat/create/bikin exam/ujian/tes/kuis baru.
WAJIB pilih edit_exam jika user meminta ubah/edit/update/ganti detail exam/ujian yang sudah ada.
WAJIB pilih create_exam_section jika user meminta buat/tambah section/bagian/sesi baru pada exam aktif/questions manager.
Untuk create_exam, args boleh berisi: title, description, subjectId, subjectName, gradeLevel, examType, durationMinutes, maxScore, passingScore, usesKisiKisi.
Untuk edit_exam, args boleh berisi: examId, title, description, subjectId, subjectName, gradeLevel, examType, durationMinutes, maxScore, passingScore, shuffleQuestions, shuffleOptions, showResultImmediately, usesKisiKisi.
Untuk create_exam_section, args boleh berisi: examId, title, description, sortOrder.
examType valid: quiz, midterm, final, tryout, daily. UAS/Ujian Akhir Semester => final. UTS => midterm. Kenaikan kelas/semester genap/sumatif akhir tahun => final.
Jika user meminta kisi-kisi aktif, set usesKisiKisi=true. Jika user meminta matikan/nonaktifkan kisi-kisi, set usesKisiKisi=false.
Subject valid tenant: `)
	b.WriteString(input.SubjectsJSON)
	b.WriteString(`
Active entities dari halaman: `)
	b.WriteString(ActiveEntitiesJSON(input.ActiveEntities))
	b.WriteString(`
AgentContextPack JSON (memori kerja + konteks aktif): `)
	b.WriteString(input.AgentContextPack)
	b.WriteString(`
Untuk create_exam lanjutan seperti "buat ujiannya dulu", ambil subject/grade/exam type/title dari konteks percakapan terbaru. Jangan pakai judul generik "Ujian Baru" jika konteks berisi Pendidikan Pancasila/Kelas/UAS/kenaikan kelas.
Untuk edit_exam/create_exam_section, jika activeEntities berisi examId dan user tidak menyebut ID lain, pakai examId aktif itu.
Untuk edit_exam lanjutan seperti "ubah namanya/judulnya jadi ..." setelah exam baru berhasil dibuat, pakai examId dari hasil workflow create_exam terakhir di konteks percakapan terbaru.
Jika user menyebut mapel, pilih subjectName PERSIS dari daftar subject valid. Jangan gabungkan subject dengan kata tambahan judul.
Contoh: "Matematika Disposable Agent Test" => subjectName "Matematika", title boleh memuat "Disposable Agent Test".
Jika create_exam title tidak eksplisit, buat title wajar dari jenis ujian + mapel + kelas, contoh "Ujian Akhir Semester Matematika - 11".
Field wajib create_exam hanya title. Field wajib edit_exam adalah examId dan minimal satu perubahan. Field wajib create_exam_section adalah examId dan title.
missingFields hanya untuk field wajib yang benar-benar tidak bisa disimpulkan.
Output shape: {"intent":"create_exam|edit_exam|create_exam_section|discussion|unsupported","workflow":"create_exam|edit_exam|create_exam_section","args":{},"missingFields":[]}`)
	return b.String()
}
