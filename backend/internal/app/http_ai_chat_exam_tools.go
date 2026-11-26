package app

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	chatagent "morfoschools/backend/internal/agents/chat"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	examsmodule "morfoschools/backend/internal/modules/exams"
	"morfoschools/backend/internal/platform/airuntime"
)

const (
	findExamsToolName  = "find_exams"
	createExamToolName = "create_exam"
)

// examMatch is a candidate exam the agent can save a kisi-kisi to.
type examMatch struct {
	ID          string
	Title       string
	Status      string
	GradeLevel  string
	SubjectName string
	SlotCount   int
}

type createExamInput struct {
	Title      string
	SubjectID  string // resolved subject id, may be empty
	GradeLevel string
	ExamType   string
}

// examToolStore is the DB surface the exam discovery/creation tools need,
// extracted as an interface so tool dispatch is unit-testable without a DB.
type examToolStore interface {
	FindExams(ctx context.Context, tenantID, userID, subject, gradeLevel, title string, limit int) ([]examMatch, error)
	ResolveSubjectID(ctx context.Context, tenantID, subjectName string) (id, name string, found bool, err error)
	// SubjectAllowed reports whether the user may author for the subject
	// (active teachers need an active teacher_subjects assignment).
	SubjectAllowed(ctx context.Context, tenantID, userID, subjectID string) bool
	CreateExamWithBlueprint(ctx context.Context, tenantID, userID string, in createExamInput, req chatagent.Request, call chatagent.ToolCall) (string, error)
	// SetSessionTarget records the exam a kisi-kisi will be saved to, so the
	// save tools never need the LLM to transcribe the exam UUID.
	SetSessionTarget(ctx context.Context, sessionID, userID, examID string) error
}

// examToolRegistry lets the agent discover existing exams to save a kisi-kisi
// to (find_exams) and create a new one when none fits (create_exam). Both set
// the session's "active target exam" as a side effect, so the save tools can
// resolve the target without the model handling a raw exam id.
type examToolRegistry struct {
	store     examToolStore
	tenantID  string
	userID    string
	canCreate bool
}

func (a *App) examToolRegistry(auth *AuthContext, tenantID string) chatagent.ToolRegistry {
	return examToolRegistry{
		store:     dbExamToolStore{db: a.db},
		tenantID:  tenantID,
		userID:    auth.UserID,
		canCreate: hasPermission(auth, "exams:write"),
	}
}

func (r examToolRegistry) Specs(chatagent.Request) []chatagent.ToolSpec {
	specs := []chatagent.ToolSpec{{
		Name:        findExamsToolName,
		Description: "Cari ujian milik guru untuk menentukan ke ujian mana kisi-kisi disimpan. Bila cocok tepat satu, ujian itu otomatis menjadi target simpan aktif. Panggil ini sebelum menyimpan.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"subject":     map[string]any{"type": "string", "description": "Nama mata pelajaran (opsional)."},
				"grade_level": map[string]any{"type": "string", "description": "Kelas, mis. '11' (opsional)."},
				"title":       map[string]any{"type": "string", "description": "Potongan judul ujian untuk mempersempit bila ada beberapa ujian yang cocok (opsional)."},
			},
		},
	}}
	if r.canCreate {
		specs = append(specs, chatagent.ToolSpec{
			Name:        createExamToolName,
			Description: "Buat ujian baru (beserta section default dan wadah kisi-kisi kosong) ketika guru sudah menyetujui penyimpanan dan find_exams tidak menemukan ujian yang cocok — persetujuan simpan mencakup pembuatan ujian wadah. Ujian baru otomatis menjadi target simpan aktif. Jangan panggil sebelum guru menyetujui penyimpanan.",
			Mutating:    true,
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title":       map[string]any{"type": "string", "description": "Judul ujian, mis. 'UAS Pendidikan Pancasila Kelas 11 Semester 2'."},
					"subject":     map[string]any{"type": "string", "description": "Nama mata pelajaran (opsional)."},
					"grade_level": map[string]any{"type": "string", "description": "Kelas 1-12 (opsional)."},
					"exam_type":   map[string]any{"type": "string", "enum": []string{"quiz", "midterm", "final", "tryout", "daily"}, "description": "UAS/PAS = final, UTS/PTS = midterm."},
				},
				"required":             []string{"title"},
				"additionalProperties": false,
			},
		})
	}
	return specs
}

func (r examToolRegistry) Execute(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	switch call.Name {
	case findExamsToolName:
		return r.execFind(ctx, req, call)
	case createExamToolName:
		return r.execCreate(ctx, req, call)
	default:
		return chatagent.ToolResult{}, fmt.Errorf("unknown tool %q", call.Name)
	}
}

func (r examToolRegistry) execFind(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	var args struct {
		Subject    string `json:"subject"`
		GradeLevel string `json:"grade_level"`
		Title      string `json:"title"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	matches, err := r.store.FindExams(ctx, r.tenantID, r.userID,
		strings.TrimSpace(args.Subject), strings.TrimSpace(args.GradeLevel), strings.TrimSpace(args.Title), 10)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal mencari ujian: %w", err)
	}

	// Exactly one match → make it the active save target so the save tool needs
	// no exam id from the model.
	if len(matches) == 1 {
		if err := r.store.SetSessionTarget(ctx, req.SessionID, r.userID, matches[0].ID); err != nil {
			return chatagent.ToolResult{}, fmt.Errorf("gagal menetapkan target: %w", err)
		}
	}
	return chatagent.ToolResult{ToolCallID: call.ID, Content: formatExamMatches(matches, args.Subject, args.GradeLevel)}, nil
}

func (r examToolRegistry) execCreate(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	if !r.canCreate {
		return chatagent.ToolResult{}, fmt.Errorf("kamu tidak punya izin membuat ujian")
	}
	var args struct {
		Title      string `json:"title"`
		Subject    string `json:"subject"`
		GradeLevel string `json:"grade_level"`
		ExamType   string `json:"exam_type"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	title := strings.TrimSpace(args.Title)
	if title == "" {
		return chatagent.ToolResult{}, fmt.Errorf("judul ujian wajib diisi")
	}

	subjectID := ""
	subjectNote := ""
	if s := strings.TrimSpace(args.Subject); s != "" {
		id, canonical, found, err := r.store.ResolveSubjectID(ctx, r.tenantID, s)
		if err != nil {
			return chatagent.ToolResult{}, fmt.Errorf("gagal mencocokkan mata pelajaran: %w", err)
		}
		switch {
		case found && r.store.SubjectAllowed(ctx, r.tenantID, r.userID, id):
			subjectID = id
			subjectNote = fmt.Sprintf(" (mapel: %s)", canonical)
		case found:
			// Attaching an unassigned subject would create an exam its own
			// author can't edit (subject gate on updates) — link nothing instead.
			subjectNote = fmt.Sprintf(" (kamu tidak ditugaskan pada mapel %s, ujian dibuat tanpa mapel)", canonical)
		default:
			subjectNote = fmt.Sprintf(" (mapel %q belum terdaftar, dibuat tanpa mapel)", s)
		}
	}

	examID, err := r.store.CreateExamWithBlueprint(ctx, r.tenantID, r.userID, createExamInput{
		Title:      title,
		SubjectID:  subjectID,
		GradeLevel: strings.TrimSpace(args.GradeLevel),
		ExamType:   normalizeExamType(args.ExamType),
	}, req, call)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal membuat ujian: %w", err)
	}
	if err := r.store.SetSessionTarget(ctx, req.SessionID, r.userID, examID); err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal menetapkan target: %w", err)
	}
	return chatagent.ToolResult{
		ToolCallID: call.ID,
		Content:    fmt.Sprintf("Ujian baru \"%s\"%s dibuat dan menjadi target simpan aktif. Panggil create_blueprint_slots (tanpa exam_id) untuk menyimpan kisi-kisi ke ujian ini.", title, subjectNote),
	}, nil
}

func normalizeExamType(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "quiz", "midterm", "final", "tryout", "daily":
		return strings.ToLower(strings.TrimSpace(s))
	case "uas", "pas", "ukk":
		return "final"
	case "uts", "pts":
		return "midterm"
	default:
		return "final"
	}
}

func formatExamMatches(matches []examMatch, subject, gradeLevel string) string {
	scope := strings.TrimSpace(strings.TrimSpace(subject) + " " + strings.TrimSpace(gradeLevel))
	if scope == "" {
		scope = "kriteria tersebut"
	}
	switch len(matches) {
	case 0:
		return fmt.Sprintf("Tidak ada ujian milikmu yang cocok dengan %s. Tawarkan ke guru untuk membuat ujian baru (create_exam) sebagai wadah kisi-kisi.", scope)
	case 1:
		m := matches[0]
		return fmt.Sprintf("Ditemukan tepat satu ujian:\n%s\nUjian ini sudah menjadi **target simpan aktif** — panggil create_blueprint_slots (tanpa exam_id) untuk menyimpan ke sini. Konfirmasikan dulu ke guru bila perlu.",
			wrapUntrustedData(fmt.Sprintf("judul: %q | kelas: %s | slot kisi-kisi ada: %d", m.Title, orDash(m.GradeLevel), m.SlotCount)))
	default:
		var b strings.Builder
		for i, m := range matches {
			fmt.Fprintf(&b, "%d. %q (kelas: %s, %d slot)\n", i+1, m.Title, orDash(m.GradeLevel), m.SlotCount)
		}
		return fmt.Sprintf("Ada %d ujian yang cocok — belum dijadikan target. Minta guru pilih, lalu panggil find_exams lagi dengan parameter `title` (potongan judul) agar menyisakan satu:\n%s",
			len(matches), wrapUntrustedData(strings.TrimSpace(b.String())))
	}
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

// ---- production DB-backed store -------------------------------------------------

type dbExamToolStore struct {
	db *sql.DB
}

func (s dbExamToolStore) FindExams(ctx context.Context, tenantID, userID, subject, gradeLevel, title string, limit int) ([]examMatch, error) {
	// An exam is a save candidate when the teacher owns it OR is an editor
	// collaborator on it (viewers can't write, so they're excluded here; the
	// actual write is still authorization-checked per exam at save time).
	query := `
		SELECT e.id::text, e.title, e.status, COALESCE(e.grade_level, ''), COALESCE(sub.name, ''),
		       -- kisi-kisi rows only (spec-bearing), not plain content questions:
		       -- the model uses this count for duplicate-avoidance of kisi-kisi.
		       (SELECT count(*) FROM exam_questions q
		         WHERE q.exam_id = e.id AND ` + blueprintsmodule.HasKisiSpec + `)
		  FROM exams e
		  LEFT JOIN subjects sub ON sub.id = e.subject_id
		 WHERE e.tenant_id = $1
		   AND e.status <> 'archived'
		   AND (e.owner_user_id = $2 OR e.created_by = $2
		        OR EXISTS (SELECT 1 FROM exam_collaborators c
		                    WHERE c.exam_id = e.id AND c.user_id = $2 AND c.role = 'editor'))`
	args := []any{tenantID, userID}
	idx := 3
	if subject != "" {
		query += fmt.Sprintf(" AND (sub.name ILIKE $%d OR e.title ILIKE $%d)", idx, idx)
		args = append(args, "%"+subject+"%")
		idx++
	}
	if gradeLevel != "" {
		query += fmt.Sprintf(" AND e.grade_level = $%d", idx)
		args = append(args, gradeLevel)
		idx++
	}
	if title != "" {
		query += fmt.Sprintf(" AND e.title ILIKE $%d", idx)
		args = append(args, "%"+title+"%")
		idx++
	}
	query += fmt.Sprintf(" ORDER BY e.created_at DESC LIMIT $%d", idx)
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []examMatch{}
	for rows.Next() {
		var m examMatch
		if err := rows.Scan(&m.ID, &m.Title, &m.Status, &m.GradeLevel, &m.SubjectName, &m.SlotCount); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s dbExamToolStore) SubjectAllowed(ctx context.Context, tenantID, userID, subjectID string) bool {
	return examsmodule.TeacherSubjectAllowed(ctx, s.db, tenantID, userID, subjectID)
}

func (s dbExamToolStore) ResolveSubjectID(ctx context.Context, tenantID, subjectName string) (string, string, bool, error) {
	subjectName = strings.TrimSpace(subjectName)
	if subjectName == "" {
		return "", "", false, nil
	}
	var id, name string
	err := s.db.QueryRowContext(ctx, `
		SELECT id::text, name FROM subjects
		 WHERE tenant_id = $1 AND (name ILIKE $2 OR code ILIKE $2)
		 ORDER BY (name ILIKE $2) DESC
		 LIMIT 1`, tenantID, subjectName).Scan(&id, &name)
	if err == sql.ErrNoRows {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return id, name, true, nil
}

func (s dbExamToolStore) CreateExamWithBlueprint(ctx context.Context, tenantID, userID string, in createExamInput, req chatagent.Request, call chatagent.ToolCall) (string, error) {
	return examsmodule.CreateExamByAI(ctx, s.db, examsmodule.AICreateExamInput{
		TenantID: tenantID, ActorID: userID, Title: in.Title, SubjectID: in.SubjectID,
		GradeLevel: in.GradeLevel, ExamType: in.ExamType, SessionID: req.SessionID,
		ToolCallID: call.ID, RequestID: req.RequestID,
	})
}

func (s dbExamToolStore) SetSessionTarget(ctx context.Context, sessionID, userID, examID string) error {
	if strings.TrimSpace(sessionID) == "" {
		return nil
	}
	return airuntime.SaveSessionTargetExam(ctx, airuntime.NewSQLStore(s.db), sessionID, userID, examID)
}
