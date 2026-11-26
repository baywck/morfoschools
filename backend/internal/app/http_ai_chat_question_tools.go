package app

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	chatagent "morfoschools/backend/internal/agents/chat"
	collabdomain "morfoschools/backend/internal/domain/collaboration"
	questionsdomain "morfoschools/backend/internal/domain/questions"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	examsmodule "morfoschools/backend/internal/modules/exams"
	"morfoschools/backend/internal/platform/airuntime"
)

const (
	getQuestionsToolName    = "get_questions"
	writeQuestionsToolName  = "write_questions"
	createQuestionsToolName = "create_questions"
	groupQuestionsToolName  = "group_questions"
)

// maxGroupMembers bounds one stimulus group. AKM-style clusters are 3–8 items.
const maxGroupMembers = 20

// maxQuestionWriteBatch bounds one write_questions call. A full teacher set is
// 30–70 items; 100 leaves headroom without letting a runaway call grow unbounded.
const maxQuestionWriteBatch = 100

// examViewLink is the teacher-facing question canvas for an exam.
func examViewLink(examID string) string {
	return fmt.Sprintf("[Lihat soal →](/app/exams/%s)", examID)
}

// questionStore is the database surface the question tools need, extracted as
// an interface so dispatch/validation logic is unit-testable without a DB.
type questionStore interface {
	ExamStatus(ctx context.Context, tenantID, examID string) (string, error)
	ListItems(ctx context.Context, tenantID, examID string) ([]examsmodule.AIQuestionItem, error)
	WriteQuestions(ctx context.Context, examID string, writes []examsmodule.AIQuestionWrite, audit blueprintsmodule.AIAudit) error
	CreateQuestions(ctx context.Context, examID string, creates []examsmodule.AIQuestionCreate, audit blueprintsmodule.AIAudit) (int, error)
	GroupQuestions(ctx context.Context, examID string, questionIDs []string, stim examsmodule.AIStimulus, audit blueprintsmodule.AIAudit) (groupID string, absorbedStimuli int, err error)
	SessionTargetExam(ctx context.Context, sessionID, userID string) (string, error)
}

// questionToolRegistry exposes read/write tools for the CONTENT side of exam
// items (stem, options, key, explanation). The kisi-kisi spec side is owned by
// the blueprint tools; both address items by the same 1-based ItemOrderBy
// ordinal. The backend enforces access, tenant scope, draft-only writes, and
// structural validation — never intent.
type questionToolRegistry struct {
	store         questionStore
	tenantID      string
	userID        string
	resolveAccess func(ctx context.Context, examID string) (collabdomain.ResourceAccess, error)
}

func (a *App) questionToolRegistry(auth *AuthContext, tenantID string) chatagent.ToolRegistry {
	return questionToolRegistry{
		store:    dbQuestionStore{db: a.db},
		tenantID: tenantID,
		userID:   auth.UserID,
		resolveAccess: func(ctx context.Context, examID string) (collabdomain.ResourceAccess, error) {
			return a.resolveExamAccess(ctx, tenantID, auth, examID)
		},
	}
}

func (r questionToolRegistry) Specs(chatagent.Request) []chatagent.ToolSpec {
	optionObject := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"content":    map[string]any{"type": "string", "description": "Teks opsi."},
			"is_correct": map[string]any{"type": "boolean", "description": "true untuk kunci jawaban (tepat satu per soal)."},
		},
		"required":             []string{"content"},
		"additionalProperties": false,
	}
	stimulusObject := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"title":   map[string]any{"type": "string", "description": "Judul singkat stimulus."},
			"content": map[string]any{"type": "string", "description": "Isi stimulus lengkap dalam HTML sederhana (<p>, <strong>, <table>…) — BUKAN Markdown."},
			"source":  map[string]any{"type": "string", "description": "Sumber/sitasi (opsional). Jangan mengarang sumber."},
		},
		"required":             []string{"title", "content"},
		"additionalProperties": false,
	}
	itemObject := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"position":       map[string]any{"type": "integer", "description": "Nomor soal 1-based, urutan baris pada hasil list_blueprint_slots/get_questions terakhir."},
			"content":        map[string]any{"type": "string", "description": "Teks pertanyaan dalam HTML sederhana (<p>, <br>, <strong>, <em>, <ul>/<ol>/<li>, <table>) — BUKAN Markdown. Stimulus panjang (teks bacaan/tabel data) TIDAK ditempel di sini — pakai field stimulus."},
			"options":        map[string]any{"type": "array", "items": optionObject, "description": "Wajib untuk Pilihan Ganda (2-10 opsi, tepat 1 is_correct) dan Benar-Salah (persis 2). KOSONGKAN untuk Isian Singkat/Uraian."},
			"correct_answer": map[string]any{"type": "string", "description": "Kunci jawaban — wajib untuk Isian Singkat; opsional catatan kunci Uraian."},
			"explanation":    map[string]any{"type": "string", "description": "Pembahasan; untuk Uraian isi pedoman penskoran di sini."},
			"stimulus":       stimulusObject,
			"overwrite":      map[string]any{"type": "boolean", "description": "true HANYA setelah guru secara eksplisit menyetujui menimpa soal yang sudah ada pada nomor ini."},
		},
		"required":             []string{"position", "content"},
		"additionalProperties": false,
	}
	return []chatagent.ToolSpec{
		{
			Name:        getQuestionsToolName,
			Description: "Baca konten soal (teks, opsi, kunci, pembahasan) pada exam target aktif. Panggil sebelum menulis/mengubah soal, atau saat guru minta audit soal.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"positions": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Nomor soal yang ingin dibaca (1-based). Kosongkan untuk semua."},
				},
				"additionalProperties": false,
			},
		},
		{
			Name:        writeQuestionsToolName,
			Description: "Tulis konten soal ke baris kisi-kisi yang SUDAH ADA pada exam target aktif (bentuk soal mengikuti kisi-kisi baris itu). Panggil sekali untuk seluruh set setelah guru menyetujui draft. Stimulus milik SATU soal dikirim lewat field stimulus per item; stimulus yang dipakai beberapa soal → group_questions. Untuk menambah nomor baru: create_blueprint_slots (exam ber-kisi-kisi) atau create_questions (tanpa kisi-kisi).",
			Mutating:    true,
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"items": map[string]any{"type": "array", "items": itemObject},
				},
				"required":             []string{"items"},
				"additionalProperties": false,
			},
		},
		{
			Name:        createQuestionsToolName,
			Description: "Tambahkan soal BARU langsung (tanpa kisi-kisi) ke exam target aktif — untuk guru yang menulis soal tanpa menyusun kisi-kisi. Bila exam dikelola dengan kisi-kisi, JANGAN pakai ini: buat barisnya lewat create_blueprint_slots lalu isi dengan write_questions. Panggil sekali untuk seluruh set setelah guru menyetujui draft.",
			Mutating:    true,
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"items": map[string]any{"type": "array", "items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"question_type":  map[string]any{"type": "string", "description": "Pilihan Ganda / Benar-Salah / Isian Singkat / Uraian."},
							"content":        map[string]any{"type": "string", "description": "Teks pertanyaan dalam HTML sederhana (<p>, <strong>, <table>…) — BUKAN Markdown. Stimulus panjang lewat field stimulus."},
							"options":        map[string]any{"type": "array", "items": optionObject, "description": "Wajib untuk Pilihan Ganda (2-10, tepat 1 is_correct) dan Benar-Salah (persis 2). KOSONGKAN untuk Isian Singkat/Uraian."},
							"correct_answer": map[string]any{"type": "string", "description": "Kunci jawaban — wajib untuk Isian Singkat."},
							"explanation":    map[string]any{"type": "string", "description": "Pembahasan / pedoman penskoran (Uraian)."},
							"points":         map[string]any{"type": "integer", "description": "Bobot soal. Kosongkan untuk default: PG/Benar-Salah/Isian = 5, Uraian = 10."},
							"stimulus":       stimulusObject,
						},
						"required":             []string{"question_type", "content"},
						"additionalProperties": false,
					}},
				},
				"required":             []string{"items"},
				"additionalProperties": false,
			},
		},
		{
			Name:        groupQuestionsToolName,
			Description: "Gabungkan beberapa nomor soal menjadi satu grup dengan stimulus bersama (teks bacaan/data yang dirender SEKALI di atas grup, pola AKM). Soal anggota TIDAK perlu menyalin teks stimulus di kontennya. Panggil setelah guru menyetujui.",
			Mutating:    true,
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"positions":        map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "Nomor-nomor soal anggota grup (1-based, minimal 2)."},
					"stimulus_title":   map[string]any{"type": "string", "description": "Judul singkat stimulus."},
					"stimulus_content": map[string]any{"type": "string", "description": "Isi stimulus lengkap dalam HTML sederhana (<p>, <strong>, <table>…) — BUKAN Markdown: teks bacaan, tabel data, dsb."},
					"stimulus_source":  map[string]any{"type": "string", "description": "Sumber/sitasi (opsional). Jangan mengarang sumber."},
				},
				"required":             []string{"positions", "stimulus_title", "stimulus_content"},
				"additionalProperties": false,
			},
		},
	}
}

func (r questionToolRegistry) Execute(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	examID, err := resolveTargetExam(ctx, req, r.userID, r.store.SessionTargetExam)
	if err != nil {
		return chatagent.ToolResult{}, err
	}
	switch call.Name {
	case getQuestionsToolName:
		return r.execGet(ctx, examID, call)
	case writeQuestionsToolName:
		return r.execWrite(ctx, req, examID, call)
	case createQuestionsToolName:
		return r.execCreate(ctx, req, examID, call)
	case groupQuestionsToolName:
		return r.execGroup(ctx, req, examID, call)
	default:
		return chatagent.ToolResult{}, fmt.Errorf("unknown tool %q", call.Name)
	}
}

func (r questionToolRegistry) requireAccess(ctx context.Context, examID string, action collabdomain.AccessAction) error {
	access, err := r.resolveAccess(ctx, examID)
	if err != nil {
		return fmt.Errorf("gagal memeriksa akses exam: %w", err)
	}
	if !access.Allows(action) {
		if access.CanRead {
			return fmt.Errorf("kamu tidak punya akses %s ke exam ini", action)
		}
		return fmt.Errorf("exam tidak ditemukan atau tidak dapat diakses")
	}
	return nil
}

func (r questionToolRegistry) execGet(ctx context.Context, examID string, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	if err := r.requireAccess(ctx, examID, collabdomain.ActionRead); err != nil {
		return chatagent.ToolResult{}, err
	}
	var args struct {
		Positions []int `json:"positions"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	items, err := r.store.ListItems(ctx, r.tenantID, examID)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal membaca soal: %w", err)
	}
	return chatagent.ToolResult{ToolCallID: call.ID, Content: formatQuestionList(items, args.Positions)}, nil
}

type questionWriteInput struct {
	Position      int    `json:"position"`
	Content       string `json:"content"`
	CorrectAnswer string `json:"correct_answer"`
	Explanation   string `json:"explanation"`
	Overwrite     bool   `json:"overwrite"`
	Stimulus      *struct {
		Title   string `json:"title"`
		Content string `json:"content"`
		Source  string `json:"source"`
	} `json:"stimulus"`
	Options []struct {
		Content   string `json:"content"`
		IsCorrect bool   `json:"is_correct"`
	} `json:"options"`
}

func (r questionToolRegistry) execWrite(ctx context.Context, req chatagent.Request, examID string, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	if err := r.requireAccess(ctx, examID, collabdomain.ActionWrite); err != nil {
		return chatagent.ToolResult{}, err
	}
	if strings.TrimSpace(r.tenantID) == "" {
		return chatagent.ToolResult{}, fmt.Errorf("penulisan soal membutuhkan konteks tenant aktif")
	}
	var args struct {
		Items []questionWriteInput `json:"items"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	if len(args.Items) == 0 {
		return chatagent.ToolResult{}, fmt.Errorf("tidak ada soal untuk ditulis")
	}
	if len(args.Items) > maxQuestionWriteBatch {
		return chatagent.ToolResult{}, fmt.Errorf("maksimal %d soal per pemanggilan", maxQuestionWriteBatch)
	}
	if msg, err := r.draftExamGate(ctx, examID); err != nil {
		return chatagent.ToolResult{}, err
	} else if msg != "" {
		return chatagent.ToolResult{ToolCallID: call.ID, Content: msg, Outcome: "rejected"}, nil
	}
	rows, err := r.store.ListItems(ctx, r.tenantID, examID)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal membaca soal: %w", err)
	}

	writes, reject := buildQuestionWrites(rows, args.Items)
	if reject != "" {
		return chatagent.ToolResult{ToolCallID: call.ID, Content: reject, Outcome: "rejected"}, nil
	}
	audit := blueprintsmodule.AIAudit{TenantID: r.tenantID, ActorID: r.userID, SessionID: req.SessionID, ToolCallID: call.ID, RequestID: req.RequestID}
	if err := r.store.WriteQuestions(ctx, examID, writes, audit); err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal menyimpan soal: %w", err)
	}
	return chatagent.ToolResult{ToolCallID: call.ID, Content: fmt.Sprintf(
		"BERHASIL: konten %d soal tersimpan. Sampaikan keberhasilan ini ke guru dan tampilkan tautan berikut PERSIS: %s",
		len(writes), examViewLink(examID))}, nil
}

type questionCreateInput struct {
	QuestionType  string `json:"question_type"`
	Content       string `json:"content"`
	CorrectAnswer string `json:"correct_answer"`
	Explanation   string `json:"explanation"`
	Points        int    `json:"points"`
	Stimulus      *struct {
		Title   string `json:"title"`
		Content string `json:"content"`
		Source  string `json:"source"`
	} `json:"stimulus"`
	Options []struct {
		Content   string `json:"content"`
		IsCorrect bool   `json:"is_correct"`
	} `json:"options"`
}

func (r questionToolRegistry) execCreate(ctx context.Context, req chatagent.Request, examID string, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	if err := r.requireAccess(ctx, examID, collabdomain.ActionWrite); err != nil {
		return chatagent.ToolResult{}, err
	}
	if strings.TrimSpace(r.tenantID) == "" {
		return chatagent.ToolResult{}, fmt.Errorf("pembuatan soal membutuhkan konteks tenant aktif")
	}
	var args struct {
		Items []questionCreateInput `json:"items"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	if len(args.Items) == 0 {
		return chatagent.ToolResult{}, fmt.Errorf("tidak ada soal untuk ditambahkan")
	}
	if len(args.Items) > maxQuestionWriteBatch {
		return chatagent.ToolResult{}, fmt.Errorf("maksimal %d soal per pemanggilan", maxQuestionWriteBatch)
	}
	if msg, err := r.draftExamGate(ctx, examID); err != nil {
		return chatagent.ToolResult{}, err
	} else if msg != "" {
		return chatagent.ToolResult{ToolCallID: call.ID, Content: msg, Outcome: "rejected"}, nil
	}
	rows, err := r.store.ListItems(ctx, r.tenantID, examID)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal membaca soal: %w", err)
	}
	creates, reject := buildQuestionCreates(rows, args.Items)
	if reject != "" {
		return chatagent.ToolResult{ToolCallID: call.ID, Content: reject, Outcome: "rejected"}, nil
	}
	audit := blueprintsmodule.AIAudit{TenantID: r.tenantID, ActorID: r.userID, SessionID: req.SessionID, ToolCallID: call.ID, RequestID: req.RequestID}
	count, err := r.store.CreateQuestions(ctx, examID, creates, audit)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal menambahkan soal: %w", err)
	}
	return chatagent.ToolResult{ToolCallID: call.ID, Content: fmt.Sprintf(
		"BERHASIL: %d soal baru ditambahkan (di-append setelah soal yang sudah ada). Panggil get_questions bila perlu penomoran terbaru. Sampaikan keberhasilan ini ke guru dan tampilkan tautan berikut PERSIS: %s",
		count, examViewLink(examID))}, nil
}

// buildQuestionCreates validates a batch of brand-new questions. All-or-nothing,
// same policy as buildQuestionWrites.
func buildQuestionCreates(rows []examsmodule.AIQuestionItem, inputs []questionCreateInput) ([]examsmodule.AIQuestionCreate, string) {
	batchHashes := make(map[string]int, len(inputs))
	creates := make([]examsmodule.AIQuestionCreate, 0, len(inputs))
	for i, in := range inputs {
		nth := i + 1
		qType := normalizeQuestionType(in.QuestionType)
		if qType == "" {
			return nil, fmt.Sprintf("Soal baru #%d: question_type %q tidak dikenal. Gunakan Pilihan Ganda / Benar-Salah / Isian Singkat / Uraian.", nth, in.QuestionType)
		}
		opts := make([]questionsdomain.PayloadOption, len(in.Options))
		for j, o := range in.Options {
			opts[j] = questionsdomain.PayloadOption{IsCorrect: o.IsCorrect}
		}
		if errs := questionsdomain.ValidatePayload(qType, in.Content, "", opts); len(errs) > 0 {
			return nil, fmt.Sprintf("Soal baru #%d (%s) ditolak validasi: %s.", nth, questionTypeLabel(qType), formatValidationErrors(errs))
		}
		if qType == "short_answer" && strings.TrimSpace(in.CorrectAnswer) == "" {
			return nil, fmt.Sprintf("Soal baru #%d: Isian Singkat wajib menyertakan correct_answer.", nth)
		}
		var stim *examsmodule.AIStimulus
		if in.Stimulus != nil {
			if strings.TrimSpace(in.Stimulus.Title) == "" || strings.TrimSpace(in.Stimulus.Content) == "" {
				return nil, fmt.Sprintf("Soal baru #%d: stimulus butuh title dan content.", nth)
			}
			stim = &examsmodule.AIStimulus{
				Title:   strings.TrimSpace(in.Stimulus.Title),
				Content: strings.TrimSpace(in.Stimulus.Content),
				Source:  strings.TrimSpace(in.Stimulus.Source),
			}
		}
		hash := questionsdomain.HashContent(in.Content)
		if prev, dup := batchHashes[hash]; dup {
			return nil, fmt.Sprintf("Soal baru #%d dan #%d memiliki konten identik.", prev, nth)
		}
		batchHashes[hash] = nth
		for ordinal, row := range rows {
			if row.ContentHash != "" && row.ContentHash == hash {
				return nil, fmt.Sprintf("Soal baru #%d identik dengan soal nomor %d yang sudah ada.", nth, ordinal+1)
			}
		}
		points := float64(in.Points)
		if points <= 0 {
			points = 5
			if qType == "essay" {
				points = 10
			}
		}
		replacements := make([]examsmodule.OptionReplacement, len(in.Options))
		for j, o := range in.Options {
			replacements[j] = examsmodule.OptionReplacement{Content: o.Content, IsCorrect: o.IsCorrect, SortOrder: j}
		}
		creates = append(creates, examsmodule.AIQuestionCreate{
			QuestionType:  qType,
			Content:       in.Content,
			CorrectAnswer: strings.TrimSpace(in.CorrectAnswer),
			Explanation:   strings.TrimSpace(in.Explanation),
			Points:        points,
			Stimulus:      stim,
			Options:       replacements,
		})
	}
	return creates, ""
}

// draftExamGate returns a non-empty rejection message when the exam is not in
// draft (content and grouping are only mutable pre-publish).
func (r questionToolRegistry) draftExamGate(ctx context.Context, examID string) (string, error) {
	status, err := r.store.ExamStatus(ctx, r.tenantID, examID)
	if err != nil {
		return "", fmt.Errorf("gagal membaca status exam: %w", err)
	}
	if status != "draft" {
		return fmt.Sprintf("Ditolak: exam berstatus %s — soal hanya bisa diubah saat draft.", status), nil
	}
	return "", nil
}

func (r questionToolRegistry) execGroup(ctx context.Context, req chatagent.Request, examID string, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	if err := r.requireAccess(ctx, examID, collabdomain.ActionWrite); err != nil {
		return chatagent.ToolResult{}, err
	}
	if strings.TrimSpace(r.tenantID) == "" {
		return chatagent.ToolResult{}, fmt.Errorf("pembuatan grup membutuhkan konteks tenant aktif")
	}
	var args struct {
		Positions       []int  `json:"positions"`
		StimulusTitle   string `json:"stimulus_title"`
		StimulusContent string `json:"stimulus_content"`
		StimulusSource  string `json:"stimulus_source"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	if len(args.Positions) < 2 {
		return chatagent.ToolResult{}, fmt.Errorf("grup stimulus butuh minimal 2 nomor soal")
	}
	if len(args.Positions) > maxGroupMembers {
		return chatagent.ToolResult{}, fmt.Errorf("maksimal %d soal per grup", maxGroupMembers)
	}
	if strings.TrimSpace(args.StimulusTitle) == "" || strings.TrimSpace(args.StimulusContent) == "" {
		return chatagent.ToolResult{}, fmt.Errorf("stimulus_title dan stimulus_content wajib diisi")
	}
	if msg, err := r.draftExamGate(ctx, examID); err != nil {
		return chatagent.ToolResult{}, err
	} else if msg != "" {
		return chatagent.ToolResult{ToolCallID: call.ID, Content: msg, Outcome: "rejected"}, nil
	}
	rows, err := r.store.ListItems(ctx, r.tenantID, examID)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal membaca soal: %w", err)
	}
	seen := make(map[int]bool, len(args.Positions))
	ids := make([]string, 0, len(args.Positions))
	section := ""
	for _, pos := range args.Positions {
		if pos < 1 || pos > len(rows) {
			return chatagent.ToolResult{ToolCallID: call.ID, Content: fmt.Sprintf("Soal nomor %d tidak ada (exam ini punya %d nomor).", pos, len(rows)), Outcome: "rejected"}, nil
		}
		if seen[pos] {
			return chatagent.ToolResult{ToolCallID: call.ID, Content: fmt.Sprintf("Nomor %d muncul dua kali.", pos), Outcome: "rejected"}, nil
		}
		seen[pos] = true
		row := rows[pos-1]
		if row.GroupID != "" {
			return chatagent.ToolResult{ToolCallID: call.ID, Content: fmt.Sprintf("Ditolak: nomor %d sudah tergabung dalam grup «%s». Keluarkan dulu dari grup itu lewat editor soal.", pos, firstNonEmpty(row.GroupTitle)), Outcome: "rejected"}, nil
		}
		if len(ids) == 0 {
			section = row.SectionID
		} else if row.SectionID != section {
			return chatagent.ToolResult{ToolCallID: call.ID, Content: fmt.Sprintf("Ditolak: nomor %d berada di section berbeda; anggota satu grup harus dalam section yang sama.", pos), Outcome: "rejected"}, nil
		}
		ids = append(ids, row.ID)
	}
	audit := blueprintsmodule.AIAudit{TenantID: r.tenantID, ActorID: r.userID, SessionID: req.SessionID, ToolCallID: call.ID, RequestID: req.RequestID}
	stim := examsmodule.AIStimulus{
		Title:   strings.TrimSpace(args.StimulusTitle),
		Content: strings.TrimSpace(args.StimulusContent),
		Source:  strings.TrimSpace(args.StimulusSource),
	}
	_, absorbed, err := r.store.GroupQuestions(ctx, examID, ids, stim, audit)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal membuat grup: %w", err)
	}
	note := ""
	if absorbed > 0 {
		note = fmt.Sprintf(" %d stimulus per-soal digantikan oleh stimulus grup ini.", absorbed)
	}
	return chatagent.ToolResult{ToolCallID: call.ID, Content: fmt.Sprintf(
		"BERHASIL: %d soal digabungkan dalam grup stimulus «%s» (stimulus dirender sekali di atas grup).%s Sampaikan keberhasilan ini ke guru dan tampilkan tautan berikut PERSIS: %s",
		len(ids), stim.Title, note, examViewLink(examID))}, nil
}

// buildQuestionWrites validates the whole batch against the current rows and
// returns either the writes or one actionable rejection message. All-or-nothing:
// a single bad item rejects the call so the model fixes and retries the full set.
func buildQuestionWrites(rows []examsmodule.AIQuestionItem, inputs []questionWriteInput) ([]examsmodule.AIQuestionWrite, string) {
	targets := make(map[int]bool, len(inputs))       // positions being written
	batchHashes := make(map[string]int, len(inputs)) // content hash → position
	writes := make([]examsmodule.AIQuestionWrite, 0, len(inputs))
	for _, in := range inputs {
		if in.Position < 1 || in.Position > len(rows) {
			return nil, fmt.Sprintf("Soal nomor %d tidak ada (exam ini punya %d nomor). Panggil list_blueprint_slots untuk melihat daftarnya.", in.Position, len(rows))
		}
		if targets[in.Position] {
			return nil, fmt.Sprintf("Nomor %d muncul dua kali dalam satu pemanggilan.", in.Position)
		}
		targets[in.Position] = true
		row := rows[in.Position-1]
		if row.Content != "" && !in.Overwrite {
			return nil, fmt.Sprintf("Ditolak: nomor %d sudah berisi soal. Tampilkan soal lama (get_questions) ke guru, minta konfirmasi eksplisit untuk menimpa, lalu ulangi dengan overwrite=true pada nomor itu.", in.Position)
		}
		opts := make([]questionsdomain.PayloadOption, len(in.Options))
		for i, o := range in.Options {
			opts[i] = questionsdomain.PayloadOption{IsCorrect: o.IsCorrect}
		}
		if errs := questionsdomain.ValidatePayload(row.QuestionType, in.Content, "", opts); len(errs) > 0 {
			return nil, fmt.Sprintf("Soal nomor %d (%s) ditolak validasi: %s. Bentuk soal mengikuti kisi-kisi baris itu — perbaiki lalu panggil lagi.",
				in.Position, questionTypeLabel(row.QuestionType), formatValidationErrors(errs))
		}
		if row.QuestionType == "short_answer" && strings.TrimSpace(in.CorrectAnswer) == "" {
			return nil, fmt.Sprintf("Soal nomor %d: Isian Singkat wajib menyertakan correct_answer (kunci jawaban).", in.Position)
		}
		var stim *examsmodule.AIStimulus
		if in.Stimulus != nil {
			if row.GroupID != "" {
				return nil, fmt.Sprintf("Soal nomor %d tergabung dalam grup «%s»; stimulus per-soal tidak bisa dipakai bersamaan dengan grup (stimulusnya sudah di level grup).", in.Position, firstNonEmpty(row.GroupTitle))
			}
			if strings.TrimSpace(in.Stimulus.Title) == "" || strings.TrimSpace(in.Stimulus.Content) == "" {
				return nil, fmt.Sprintf("Soal nomor %d: stimulus butuh title dan content.", in.Position)
			}
			stim = &examsmodule.AIStimulus{
				Title:   strings.TrimSpace(in.Stimulus.Title),
				Content: strings.TrimSpace(in.Stimulus.Content),
				Source:  strings.TrimSpace(in.Stimulus.Source),
			}
		}
		hash := questionsdomain.HashContent(in.Content)
		if prev, dup := batchHashes[hash]; dup {
			return nil, fmt.Sprintf("Soal nomor %d dan %d memiliki konten identik. Tulis soal yang berbeda.", prev, in.Position)
		}
		batchHashes[hash] = in.Position

		replacements := make([]examsmodule.OptionReplacement, len(in.Options))
		for i, o := range in.Options {
			replacements[i] = examsmodule.OptionReplacement{Content: o.Content, IsCorrect: o.IsCorrect, SortOrder: i}
		}
		writes = append(writes, examsmodule.AIQuestionWrite{
			QuestionID:    row.ID,
			Content:       in.Content,
			CorrectAnswer: strings.TrimSpace(in.CorrectAnswer),
			Explanation:   strings.TrimSpace(in.Explanation),
			Stimulus:      stim,
			Options:       replacements,
		})
	}
	// Cross-check against rows NOT being rewritten in this batch: a new item may
	// not duplicate an existing, untouched question.
	for ordinal, row := range rows {
		if row.ContentHash == "" || targets[ordinal+1] {
			continue
		}
		if pos, dup := batchHashes[row.ContentHash]; dup {
			return nil, fmt.Sprintf("Soal nomor %d identik dengan soal nomor %d yang sudah ada. Tulis soal yang berbeda.", pos, ordinal+1)
		}
	}
	return writes, ""
}

func formatQuestionList(items []examsmodule.AIQuestionItem, positions []int) string {
	if len(items) == 0 {
		return "Exam ini belum punya nomor soal. Buat baris kisi-kisi dulu (create_blueprint_slots)."
	}
	include := map[int]bool{}
	for _, p := range positions {
		include[p] = true
	}
	var b strings.Builder
	shown := 0
	for i, it := range items {
		nomor := i + 1
		if len(include) > 0 && !include[nomor] {
			continue
		}
		shown++
		correct := 0
		for _, o := range it.Options {
			if o.IsCorrect {
				correct++
			}
		}
		status := "belum diisi"
		if it.Content != "" {
			status = "belum lengkap"
			if questionsdomain.ContentComplete(questionsdomain.ContentInput{
				QuestionType: it.QuestionType, Content: it.Content,
				OptionCount: len(it.Options), CorrectCount: correct,
			}) {
				status = "lengkap"
			}
		}
		extra := ""
		if it.GroupID != "" {
			extra = fmt.Sprintf(" | Grup: «%s»", firstNonEmpty(it.GroupTitle))
		} else if it.StimulusID != "" {
			extra = fmt.Sprintf(" | Stimulus: «%s»", firstNonEmpty(it.StimulusTitle))
		}
		fmt.Fprintf(&b, "Nomor %d | Bentuk: %s | Level: %s | Poin: %g | Status konten: %s%s\n",
			nomor, questionTypeLabel(it.QuestionType), firstNonEmpty(it.CognitiveLevel), it.Points, status, extra)
		if it.IndikatorSoal != "" {
			fmt.Fprintf(&b, "  Indikator: %s\n", it.IndikatorSoal)
		}
		if it.Content == "" {
			b.WriteString("  Soal: (belum diisi)\n")
		} else {
			fmt.Fprintf(&b, "  Soal: %s\n", it.Content)
		}
		for j, o := range it.Options {
			mark := ""
			if o.IsCorrect {
				mark = " ✔"
			}
			fmt.Fprintf(&b, "  Opsi %s. %s%s\n", optionLetter(j), o.Content, mark)
		}
		if it.CorrectAnswer != "" {
			fmt.Fprintf(&b, "  Kunci: %s\n", it.CorrectAnswer)
		}
		if it.Explanation != "" {
			fmt.Fprintf(&b, "  Pembahasan: %s\n", it.Explanation)
		}
	}
	if shown == 0 {
		return fmt.Sprintf("Tidak ada nomor yang cocok (exam ini punya %d nomor).", len(items))
	}
	return fmt.Sprintf("Soal pada exam ini (%d dari %d nomor):\n%s",
		shown, len(items), wrapUntrustedData(strings.TrimSpace(b.String())))
}

func optionLetter(i int) string {
	if i < 26 {
		return string(rune('A' + i))
	}
	return fmt.Sprintf("%d", i+1)
}

// resolveTargetExam picks the exam a tool acts on without accepting a
// model-transcribed UUID: active page first, then the session target
// established by find_exams/create_exam.
func resolveTargetExam(ctx context.Context, req chatagent.Request, userID string, sessionTarget func(ctx context.Context, sessionID, userID string) (string, error)) (string, error) {
	if id := activeExamID(req); id != "" {
		return id, nil
	}
	if id, err := sessionTarget(ctx, req.SessionID, userID); err == nil && strings.TrimSpace(id) != "" {
		return id, nil
	}
	return "", fmt.Errorf("belum ada exam target; cari dengan find_exams (atau buat dengan create_exam) lebih dulu")
}

// ---- production DB-backed store -------------------------------------------------

type dbQuestionStore struct {
	db *sql.DB
}

func (s dbQuestionStore) ExamStatus(ctx context.Context, tenantID, examID string) (string, error) {
	var status string
	err := s.db.QueryRowContext(ctx,
		`SELECT status FROM exams WHERE id = $1 AND tenant_id = NULLIF($2, '')::uuid`,
		examID, tenantID,
	).Scan(&status)
	return status, err
}

func (s dbQuestionStore) ListItems(ctx context.Context, tenantID, examID string) ([]examsmodule.AIQuestionItem, error) {
	return examsmodule.ListExamItemsForAI(ctx, s.db, tenantID, examID)
}

func (s dbQuestionStore) WriteQuestions(ctx context.Context, examID string, writes []examsmodule.AIQuestionWrite, audit blueprintsmodule.AIAudit) error {
	return examsmodule.WriteQuestionsByAI(ctx, s.db, examID, writes, audit)
}

func (s dbQuestionStore) CreateQuestions(ctx context.Context, examID string, creates []examsmodule.AIQuestionCreate, audit blueprintsmodule.AIAudit) (int, error) {
	return examsmodule.CreateQuestionsByAI(ctx, s.db, examID, creates, audit)
}

func (s dbQuestionStore) GroupQuestions(ctx context.Context, examID string, questionIDs []string, stim examsmodule.AIStimulus, audit blueprintsmodule.AIAudit) (string, int, error) {
	return examsmodule.GroupQuestionsByAI(ctx, s.db, examID, questionIDs, stim, audit)
}

func (s dbQuestionStore) SessionTargetExam(ctx context.Context, sessionID, userID string) (string, error) {
	if strings.TrimSpace(sessionID) == "" {
		return "", nil
	}
	return airuntime.LoadSessionTargetExam(ctx, airuntime.NewSQLStore(s.db), sessionID, userID)
}
