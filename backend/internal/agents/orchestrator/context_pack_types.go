package orchestrator

func BlueprintQualityRubric() []string {
	return []string{
		"1. Gunakan Kurikulum Merdeka: CP, Elemen CP, TP, Materi Pokok, Kelas/Semester, Level Kognitif, Indikator Soal, Bentuk Soal, Nomor Soal. Jangan gunakan KD/SK/K13 kecuali user eksplisit meminta kurikulum lama.",
		"2. CP harus mengacu pada CP resmi/context yang tersedia. Jika CP resmi tersedia, gunakan verbatim atau ringkas tanpa mengubah makna. Jika tidak tersedia, jelaskan keterbatasan dan jangan mengarang CP resmi.",
		"3. Elemen CP harus sesuai elemen yang tersedia dalam context. Jangan membuat elemen baru jika context menyediakan daftar elemen resmi.",
		"4. TP harus spesifik dan terukur dengan prinsip ABCD: Audience, Behavior/KKO, Condition/konteks, Degree/kriteria keberhasilan.",
		"5. Gunakan satu kompetensi utama per TP. Jangan gabungkan banyak perilaku besar dalam satu TP.",
		"6. Level kognitif C1-C6 dipilih berdasarkan kedalaman berpikir yang benar, bukan asal tinggi. Selaraskan KKO TP dan indikator dengan level.",
		"7. Indikator soal harus operasional, berbasis stimulus/konteks, dan menghasilkan tepat satu soal. Satu indikator = satu soal. Bentuk ideal: Disajikan [stimulus], peserta didik dapat [KKO] ....",
		"8. Untuk HOTS C4-C6, stimulus harus bermakna dan menuntut penalaran; jangan membuat HOTS palsu yang hanya hafalan.",
		"9. Materi pokok harus spesifik, sesuai mapel/kelas/fase/CP, dan tidak terlalu luas seperti judul bab umum jika bisa dibuat lebih tajam.",
		"10. Hindari duplikasi. Selalu baca existing slots, requestedSlots, recentMaterials, recentIndicators, dan potentialDuplicateHints. Jangan membuat slot baru yang materi/indikator/TP-nya sama dengan slot existing kecuali user eksplisit meminta variasi/duplikasi.",
	}
}

type ContextPack struct {
	SessionID      string                `json:"sessionId,omitempty"`
	ExamID         string                `json:"examId,omitempty"`
	Exam           ContextExam           `json:"exam,omitempty"`
	Blueprint      ContextBlueprint      `json:"blueprint,omitempty"`
	BlueprintAudit ContextBlueprintAudit `json:"blueprintAudit,omitempty"`
	Memory         SessionMemory         `json:"memory,omitempty"`
	QualityRubric  []string              `json:"qualityRubric,omitempty"`
	Recent         []ContextMessage      `json:"recentMessages,omitempty"`
	Notes          []string              `json:"notes,omitempty"`
}

func ContextExamFromCurriculum(in ContextExamInput) ContextExam {
	return ContextExam{SubjectName: in.SubjectName, GradeLevel: in.GradeLevel, Phase: in.Phase, CPStatus: in.CPStatus, CPSource: in.CPSource}
}

type ContextExamInput struct {
	SubjectName string
	GradeLevel  string
	Phase       string
	CPStatus    string
	CPSource    string
}

type ContextExam struct {
	SubjectName string `json:"subjectName,omitempty"`
	GradeLevel  string `json:"gradeLevel,omitempty"`
	Phase       string `json:"phase,omitempty"`
	CPStatus    string `json:"cpStatus,omitempty"`
	CPSource    string `json:"cpSource,omitempty"`
}

type ContextBlueprint struct {
	ExistingSlotCount      int                  `json:"existingSlotCount"`
	ByElement              map[string]int       `json:"byElement,omitempty"`
	ByCognitiveLevel       map[string]int       `json:"byCognitiveLevel,omitempty"`
	ByQuestionType         map[string]int       `json:"byQuestionType,omitempty"`
	Slots                  []ContextSlotSummary `json:"slots,omitempty"`
	RequestedSlots         []ContextSlotSummary `json:"requestedSlots,omitempty"`
	RecentMaterials        []string             `json:"recentMaterials,omitempty"`
	RecentIndicators       []string             `json:"recentIndicators,omitempty"`
	PotentialDuplicateHint []string             `json:"potentialDuplicateHints,omitempty"`
}

type ContextBlueprintAudit struct {
	Source     string                  `json:"source,omitempty"`
	TotalSlots int                     `json:"totalSlots,omitempty"`
	TopIssues  []ContextBlueprintIssue `json:"topIssues,omitempty"`
}

type ContextBlueprintIssue struct {
	Severity  string `json:"severity"`
	Code      string `json:"code"`
	Field     string `json:"field,omitempty"`
	Positions []int  `json:"positions"`
	Message   string `json:"message"`
}

type BlueprintAuditIssueSource struct {
	Severity  string
	Code      string
	Field     string
	Positions []int
	Message   string
}

func ContextBlueprintIssueFromSource(issue BlueprintAuditIssueSource) ContextBlueprintIssue {
	return ContextBlueprintIssue{Severity: issue.Severity, Code: issue.Code, Field: issue.Field, Positions: issue.Positions, Message: issue.Message}
}

type ContextSlotSummary struct {
	Position            int    `json:"position"`
	ElemenCP            string `json:"elemenCp,omitempty"`
	CapaianPembelajaran string `json:"capaianPembelajaran,omitempty"`
	TujuanPembelajaran  string `json:"tujuanPembelajaran,omitempty"`
	MateriPokok         string `json:"materiPokok,omitempty"`
	CognitiveLevel      string `json:"cognitiveLevel,omitempty"`
	QuestionType        string `json:"questionType,omitempty"`
	IndikatorSoal       string `json:"indikatorSoal,omitempty"`
	Connected           bool   `json:"connected"`
}

func ContextMessagesFromRecent(messages []RecentMessageInput, maxChars int, truncate func(string, int) string) []ContextMessage {
	var reversed []ContextMessage
	for _, message := range messages {
		content := message.Content
		if truncate != nil {
			content = truncate(content, maxChars)
		}
		reversed = append(reversed, ContextMessage{Role: message.Role, Content: content})
	}
	return ReverseContextMessages(reversed)
}

type RecentMessageInput struct {
	Role    string
	Content string
}

type ContextMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func ReverseContextMessages(messages []ContextMessage) []ContextMessage {
	out := make([]ContextMessage, 0, len(messages))
	for i := len(messages) - 1; i >= 0; i-- {
		out = append(out, messages[i])
	}
	return out
}

type ContextSlotSource struct {
	Position            int
	ElemenCP            string
	CapaianPembelajaran string
	TujuanPembelajaran  string
	MateriPokok         string
	CognitiveLevel      string
	QuestionType        string
	IndikatorSoal       string
	Connected           bool
}

func EmptyContextSlotSummary() ContextSlotSummary {
	return ContextSlotSummary{}
}

func ContextSlotSummaryFromSource(slot ContextSlotSource) ContextSlotSummary {
	return ContextSlotSummary{
		Position:            slot.Position,
		ElemenCP:            slot.ElemenCP,
		CapaianPembelajaran: slot.CapaianPembelajaran,
		TujuanPembelajaran:  slot.TujuanPembelajaran,
		MateriPokok:         slot.MateriPokok,
		CognitiveLevel:      slot.CognitiveLevel,
		QuestionType:        slot.QuestionType,
		IndikatorSoal:       slot.IndikatorSoal,
		Connected:           slot.Connected,
	}
}
