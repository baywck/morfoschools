package app

// Course-builder agent tools. Mirrors the exam tool conventions:
// store interface (unit-testable), tenant/actor captured at construction,
// static Mutating flags, deterministic validation returning Outcome:"rejected"
// (never inferred intent), positional 1-based addressing so the model never
// sees UUIDs, and view links echoed verbatim on success.

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"

	chatagent "morfoschools/backend/internal/agents/chat"
	collabmodule "morfoschools/backend/internal/modules/collaboration"
	coursesmodule "morfoschools/backend/internal/modules/courses"
	"morfoschools/backend/internal/platform/aiaudit"
	"morfoschools/backend/internal/platform/airuntime"
)

const (
	findCoursesToolName         = "find_courses"
	createCourseToolName        = "create_course"
	getCourseOutlineToolName    = "get_course_outline"
	createCourseModulesToolName = "create_course_modules"
	createCourseLessonsToolName = "create_course_lessons"
	updateCourseLessonToolName  = "update_course_lesson"
)

var pdfURLRe = regexp.MustCompile(`(?i)\.pdf(\?|#|$)`)

type courseMatch struct {
	ID          string
	Title       string
	Status      string
	SubjectName string
	GradeLevel  string
	ModuleCount int
	LessonCount int
}

type courseToolStore interface {
	FindCourses(ctx context.Context, tenantID, userID, subject, title string, limit int) ([]courseMatch, error)
	// CourseStatusAndAccess resolves collaboration write access + status.
	CourseStatusAndAccess(ctx context.Context, tenantID, userID string, roles []string, courseID string) (status string, canWrite bool, err error)
	CourseOutline(ctx context.Context, tenantID, courseID string) (*coursesmodule.CourseDetail, error)
	ResolveSubjectID(ctx context.Context, tenantID, subjectName string) (id, name string, found bool, err error)
	CreateCourse(ctx context.Context, in coursesmodule.AICreateCourseInput) (string, error)
	CreateModules(ctx context.Context, tenantID, courseID string, mods []coursesmodule.AIModuleCreate, audit aiaudit.Audit) (int, error)
	CreateLessons(ctx context.Context, tenantID, courseID, moduleID string, lessons []coursesmodule.AILessonCreate, audit aiaudit.Audit) (int, error)
	UpdateLesson(ctx context.Context, tenantID, courseID, lessonID string, patch coursesmodule.AILessonPatch, audit aiaudit.Audit) error
	SetSessionTargetCourse(ctx context.Context, sessionID, userID, courseID string) error
	LoadSessionTargetCourse(ctx context.Context, sessionID, userID string) (string, error)
}

type courseToolRegistry struct {
	store    courseToolStore
	tenantID string
	userID   string
	roles    []string
	canWrite bool
}

func (a *App) courseToolRegistry(auth *AuthContext, tenantID string) chatagent.ToolRegistry {
	return courseToolRegistry{
		store:    dbCourseToolStore{db: a.db},
		tenantID: tenantID,
		userID:   auth.UserID,
		roles:    auth.Roles,
		canWrite: hasPermission(auth, "courses:write"),
	}
}

func (r courseToolRegistry) aiAudit(req chatagent.Request, call chatagent.ToolCall) aiaudit.Audit {
	return aiaudit.Audit{TenantID: r.tenantID, ActorID: r.userID, SessionID: req.SessionID, ToolCallID: call.ID, RequestID: req.RequestID}
}

// courseGradeNote renders the optional grade for tool output; empty when unset.
func courseGradeNote(grade string) string {
	if strings.TrimSpace(grade) == "" {
		return ""
	}
	return " | kelas: " + strings.TrimSpace(grade)
}

func courseViewLink(courseID string) string {
	return fmt.Sprintf("[Lihat course →](/app/courses/%s)", courseID)
}

func (r courseToolRegistry) Specs(chatagent.Request) []chatagent.ToolSpec {
	specs := []chatagent.ToolSpec{
		{
			Name:        findCoursesToolName,
			Description: "Cari course milik guru untuk dijadikan target kerja. Bila cocok tepat satu, course itu otomatis menjadi target aktif sesi.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title":   map[string]any{"type": "string", "description": "Potongan judul course (opsional)."},
					"subject": map[string]any{"type": "string", "description": "Nama mata pelajaran (opsional)."},
				},
			},
		},
		{
			Name:        getCourseOutlineToolName,
			Description: "Baca struktur course target (modul dan lesson bernomor 1-based) sebelum menambah/mengubah apa pun, agar tidak menduplikasi dan tahu posisi.",
			Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
	if !r.canWrite {
		return specs
	}
	lessonProps := map[string]any{
		"title":               map[string]any{"type": "string"},
		"content_type":        map[string]any{"type": "string", "enum": []string{"text", "video", "document", "link", "assignment"}},
		"content":             map[string]any{"type": "string", "description": "Isi materi HTML/teks untuk text/assignment. Boleh dikosongkan dulu dan diisi nanti lewat update_course_lesson."},
		"content_url":         map[string]any{"type": "string", "description": "URL http(s) untuk video/document/link. Video: link YouTube atau URL video. Boleh dikosongkan dulu (lesson jadi placeholder) dan diisi belakangan lewat update_course_lesson — jangan pernah mengarang URL."},
		"completion_mode":     map[string]any{"type": "string", "enum": []string{"manual", "timer", "video_end", "read_through"}, "description": "Default manual. read_through (smart scroll) hanya untuk document PDF."},
		"min_view_minutes":    map[string]any{"type": "integer", "description": "Wajib >=1 untuk mode timer."},
		"duration_minutes":    map[string]any{"type": "integer"},
		"hide_video_controls": map[string]any{"type": "boolean"},
	}
	return append(specs,
		chatagent.ToolSpec{
			Name:        createCourseToolName,
			Description: "Buat course baru (draft) setelah guru menyetujui. Course baru otomatis menjadi target aktif sesi.",
			Mutating:    true,
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title":       map[string]any{"type": "string"},
					"description": map[string]any{"type": "string"},
					"subject":     map[string]any{"type": "string", "description": "Nama mata pelajaran (opsional)."},
					"grade_level": map[string]any{"type": "string", "description": "Kelas/tingkat, mis. '10' atau 'X' (opsional). Isi bila guru menyebutkan kelas — dipakai untuk menurunkan fase Kurikulum Merdeka."},
				},
				"required":             []string{"title"},
				"additionalProperties": false,
			},
		},
		chatagent.ToolSpec{
			Name:        createCourseModulesToolName,
			Description: "Tambah satu atau beberapa modul (bab) baru ke course target, berurutan di akhir.",
			Mutating:    true,
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"modules": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"title":       map[string]any{"type": "string"},
								"description": map[string]any{"type": "string"},
							},
							"required":             []string{"title"},
							"additionalProperties": false,
						},
					},
				},
				"required":             []string{"modules"},
				"additionalProperties": false,
			},
		},
		chatagent.ToolSpec{
			Name:        createCourseLessonsToolName,
			Description: "Tambah lesson-lesson lengkap ke satu atau beberapa modul course target dalam satu panggilan — batch seluruh course sekaligus. module_position 1-based sesuai get_course_outline.",
			Mutating:    true,
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"modules": map[string]any{
						"type":        "array",
						"description": "Semua modul yang mau diisi, dalam SATU panggilan. Idealnya seluruh course sekaligus.",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"module_position": map[string]any{"type": "integer", "description": "Nomor modul 1-based."},
								"lessons": map[string]any{
									"type": "array",
									"items": map[string]any{
										"type":                 "object",
										"properties":           lessonProps,
										"required":             []string{"title", "content_type"},
										"additionalProperties": false,
									},
								},
							},
							"required":             []string{"module_position", "lessons"},
							"additionalProperties": false,
						},
					},
				},
				"required":             []string{"modules"},
				"additionalProperties": false,
			},
		},
		chatagent.ToolSpec{
			Name:        updateCourseLessonToolName,
			Description: "Ubah sebagian field satu lesson pada course target, dialamatkan dengan module_position + lesson_position 1-based.",
			Mutating:    true,
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"module_position": map[string]any{"type": "integer"},
					"lesson_position": map[string]any{"type": "integer"},
					"fields":          map[string]any{"type": "object", "properties": lessonProps, "additionalProperties": false},
				},
				"required":             []string{"module_position", "lesson_position", "fields"},
				"additionalProperties": false,
			},
		},
	)
}

func (r courseToolRegistry) Execute(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	switch call.Name {
	case findCoursesToolName:
		return r.execFind(ctx, req, call)
	case getCourseOutlineToolName:
		return r.execOutline(ctx, req, call)
	case createCourseToolName:
		return r.execCreate(ctx, req, call)
	case createCourseModulesToolName:
		return r.execCreateModules(ctx, req, call)
	case createCourseLessonsToolName:
		return r.execCreateLessons(ctx, req, call)
	case updateCourseLessonToolName:
		return r.execUpdateLesson(ctx, req, call)
	default:
		return chatagent.ToolResult{}, fmt.Errorf("unknown tool %q", call.Name)
	}
}

// resolveTargetCourse: active page course first, then session target.
func (r courseToolRegistry) resolveTargetCourse(ctx context.Context, req chatagent.Request) (string, error) {
	if id := strings.TrimSpace(req.ActiveEntities["courseId"]); id != "" {
		return id, nil
	}
	if id, err := r.store.LoadSessionTargetCourse(ctx, req.SessionID, r.userID); err == nil && strings.TrimSpace(id) != "" {
		return id, nil
	}
	return "", fmt.Errorf("belum ada course target; cari dengan find_courses (atau buat dengan create_course) lebih dulu")
}

// requireWritableDraftCourse maps access/status problems to rejected results.
func (r courseToolRegistry) requireWritableDraftCourse(ctx context.Context, call chatagent.ToolCall, courseID string) *chatagent.ToolResult {
	status, canWrite, err := r.store.CourseStatusAndAccess(ctx, r.tenantID, r.userID, r.roles, courseID)
	if err != nil {
		return &chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "Course target tidak ditemukan. Tetapkan ulang target dengan find_courses."}
	}
	if !canWrite {
		return &chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "Kamu tidak punya akses tulis pada course ini."}
	}
	if status != "draft" {
		return &chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "Course ini berstatus " + status + " — struktur terkunci. Minta guru unpublish dulu di UI bila ingin mengedit."}
	}
	return nil
}

func (r courseToolRegistry) execFind(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	var args struct {
		Title   string `json:"title"`
		Subject string `json:"subject"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	matches, err := r.store.FindCourses(ctx, r.tenantID, r.userID, strings.TrimSpace(args.Subject), strings.TrimSpace(args.Title), 10)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal mencari course: %w", err)
	}
	if len(matches) == 1 {
		if err := r.store.SetSessionTargetCourse(ctx, req.SessionID, r.userID, matches[0].ID); err != nil {
			return chatagent.ToolResult{}, fmt.Errorf("gagal menetapkan target: %w", err)
		}
	}
	return chatagent.ToolResult{ToolCallID: call.ID, Content: formatCourseMatches(matches)}, nil
}

func formatCourseMatches(matches []courseMatch) string {
	switch len(matches) {
	case 0:
		return "Tidak ada course milikmu yang cocok. Tawarkan ke guru untuk membuat course baru (create_course)."
	case 1:
		m := matches[0]
		return fmt.Sprintf("Ditemukan tepat satu course dan sudah menjadi **target aktif**:\n%s\nPanggil get_course_outline untuk melihat strukturnya.",
			wrapUntrustedData(fmt.Sprintf("judul: %q | status: %s%s | %d modul | %d lesson", m.Title, m.Status, courseGradeNote(m.GradeLevel), m.ModuleCount, m.LessonCount)))
	default:
		var b strings.Builder
		for i, m := range matches {
			fmt.Fprintf(&b, "%d. %q (status: %s%s, %d modul, %d lesson)\n", i+1, m.Title, m.Status, courseGradeNote(m.GradeLevel), m.ModuleCount, m.LessonCount)
		}
		return fmt.Sprintf("Ada %d course yang cocok — belum dijadikan target. Minta guru memilih, lalu panggil find_courses lagi dengan `title` yang lebih spesifik:\n%s",
			len(matches), wrapUntrustedData(strings.TrimSpace(b.String())))
	}
}

func (r courseToolRegistry) execOutline(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	courseID, err := r.resolveTargetCourse(ctx, req)
	if err != nil {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: err.Error()}, nil
	}
	detail, err := r.store.CourseOutline(ctx, r.tenantID, courseID)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal memuat struktur course: %w", err)
	}
	return chatagent.ToolResult{ToolCallID: call.ID, Content: formatCourseOutline(detail)}, nil
}

func formatCourseOutline(d *coursesmodule.CourseDetail) string {
	var b strings.Builder
	fmt.Fprintf(&b, "course: %q | status: %s", d.Title, d.Status)
	if d.GradeLevel != nil && strings.TrimSpace(*d.GradeLevel) != "" {
		fmt.Fprintf(&b, " | kelas: %s", strings.TrimSpace(*d.GradeLevel))
	}
	b.WriteString("\n")
	if len(d.Modules) == 0 {
		b.WriteString("(belum ada modul)\n")
	}
	for mi, m := range d.Modules {
		fmt.Fprintf(&b, "modul %d: %q (%d lesson)\n", mi+1, m.Title, len(m.Lessons))
		for li, l := range m.Lessons {
			var detail string
			switch l.ContentType {
			case "text", "assignment":
				if l.Content != nil && strings.TrimSpace(*l.Content) != "" {
					detail = "konten: ada"
				} else {
					detail = "konten: kosong"
				}
			default:
				if l.ContentURL != nil && strings.TrimSpace(*l.ContentURL) != "" {
					detail = "url: " + strings.TrimSpace(*l.ContentURL)
				} else {
					detail = "url: belum diisi"
				}
			}
			if l.CompletionMode == "timer" {
				if l.MinViewMinutes != nil {
					detail += fmt.Sprintf(" | timer: %d menit", *l.MinViewMinutes)
				} else {
					detail += " | timer: menit belum diisi"
				}
			}
			line := fmt.Sprintf("  lesson %d.%d: %q | tipe: %s | selesai: %s | %s", mi+1, li+1, l.Title, l.ContentType, l.CompletionMode, detail)
			if gap := lessonPublishGap(l); gap != "" {
				line += " | BELUM LENGKAP: " + gap
			}
			b.WriteString(line + "\n")
		}
	}
	return "Struktur course target (addressing 1-based; lesson bertanda BELUM LENGKAP harus dilengkapi sebelum publish):\n" + wrapUntrustedData(strings.TrimSpace(b.String()))
}

func (r courseToolRegistry) execCreate(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	if !r.canWrite {
		return chatagent.ToolResult{}, fmt.Errorf("kamu tidak punya izin membuat course")
	}
	var args struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Subject     string `json:"subject"`
		GradeLevel  string `json:"grade_level"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	title := strings.TrimSpace(args.Title)
	if title == "" {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "Judul course wajib diisi."}, nil
	}
	subjectID := ""
	subjectNote := ""
	if s := strings.TrimSpace(args.Subject); s != "" {
		id, canonical, found, err := r.store.ResolveSubjectID(ctx, r.tenantID, s)
		if err != nil {
			return chatagent.ToolResult{}, fmt.Errorf("gagal mencocokkan mata pelajaran: %w", err)
		}
		if found {
			subjectID = id
			subjectNote = fmt.Sprintf(" (mapel: %s)", canonical)
		} else {
			subjectNote = fmt.Sprintf(" (mapel %q belum terdaftar, dibuat tanpa mapel)", s)
		}
	}
	grade := strings.TrimSpace(args.GradeLevel)
	courseID, err := r.store.CreateCourse(ctx, coursesmodule.AICreateCourseInput{
		TenantID: r.tenantID, ActorID: r.userID, Title: title, Description: strings.TrimSpace(args.Description),
		SubjectID: subjectID, GradeLevel: grade, Audit: r.aiAudit(req, call),
	})
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal membuat course: %w", err)
	}
	if err := r.store.SetSessionTargetCourse(ctx, req.SessionID, r.userID, courseID); err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal menetapkan target: %w", err)
	}
	if grade != "" {
		subjectNote += fmt.Sprintf(" (kelas: %s)", grade)
	}
	return chatagent.ToolResult{ToolCallID: call.ID,
		Content: fmt.Sprintf("BERHASIL: course \"%s\"%s dibuat (draft) dan menjadi target aktif. Lanjutkan dengan create_course_modules. Tampilkan tautan berikut PERSIS: %s", title, subjectNote, courseViewLink(courseID)),
	}, nil
}

func (r courseToolRegistry) execCreateModules(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	var args struct {
		Modules []struct {
			Title       string `json:"title"`
			Description string `json:"description"`
		} `json:"modules"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	if len(args.Modules) == 0 {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "modules kosong — kirim minimal satu modul."}, nil
	}
	courseID, err := r.resolveTargetCourse(ctx, req)
	if err != nil {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: err.Error()}, nil
	}
	if rej := r.requireWritableDraftCourse(ctx, call, courseID); rej != nil {
		return *rej, nil
	}
	mods := make([]coursesmodule.AIModuleCreate, 0, len(args.Modules))
	for i, m := range args.Modules {
		if strings.TrimSpace(m.Title) == "" {
			return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: fmt.Sprintf("modul ke-%d: judul wajib diisi.", i+1)}, nil
		}
		mods = append(mods, coursesmodule.AIModuleCreate{Title: m.Title, Description: m.Description})
	}
	n, err := r.store.CreateModules(ctx, r.tenantID, courseID, mods, r.aiAudit(req, call))
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal menambah modul: %w", err)
	}
	return chatagent.ToolResult{ToolCallID: call.ID,
		Content: fmt.Sprintf("BERHASIL: %d modul ditambahkan ke course target. Panggil get_course_outline untuk nomor modul terbaru. Tampilkan tautan berikut PERSIS: %s", n, courseViewLink(courseID)),
	}, nil
}

type aiLessonArgs struct {
	Title             *string `json:"title"`
	ContentType       *string `json:"content_type"`
	Content           *string `json:"content"`
	ContentURL        *string `json:"content_url"`
	CompletionMode    *string `json:"completion_mode"`
	MinViewMinutes    *int    `json:"min_view_minutes"`
	DurationMinutes   *int    `json:"duration_minutes"`
	HideVideoControls *bool   `json:"hide_video_controls"`
}

// validateLessonStructure enforces the rules that must hold no matter how
// incomplete the lesson is: valid enums, mode↔type compatibility, and a
// provided URL being safe/correct. Missing content/URL/timer-minutes is NOT
// rejected — an incomplete draft is allowed so a teacher can create a video
// placeholder now and fill the URL later; the outline flags what's missing
// and the publish gate blocks publishing until complete. Rule of thumb:
// reject a WRONG value, allow an ABSENT one. Returns "" when acceptable.
func validateLessonStructure(title, contentType, contentURL, completionMode string, minViewMinutes *int) string {
	if strings.TrimSpace(title) == "" {
		return "judul wajib diisi"
	}
	if !coursesmodule.ValidContentType(contentType) {
		return "content_type tidak dikenal"
	}
	if completionMode != "" && !coursesmodule.ValidCompletionMode(completionMode) {
		return "completion_mode tidak dikenal"
	}
	// A provided URL must be http(s) (security: rendered as href/src to
	// students); an absent URL is just an incomplete draft.
	if u := strings.TrimSpace(contentURL); u != "" && !coursesmodule.ValidPublicURL(u) {
		return "content_url harus URL http(s)"
	}
	switch completionMode {
	case "video_end":
		if contentType != "video" {
			return "mode video_end hanya untuk lesson video"
		}
	case "read_through":
		if contentType != "document" {
			return "mode read_through (smart scroll) hanya untuk lesson document"
		}
		if u := strings.TrimSpace(contentURL); u != "" && !pdfURLRe.MatchString(u) {
			return "mode read_through (smart scroll) butuh URL PDF"
		}
	case "timer":
		if minViewMinutes != nil && *minViewMinutes < 1 {
			return "mode timer butuh min_view_minutes >= 1"
		}
	}
	return ""
}

// lessonPublishGap reports, in one short phrase, what a lesson still needs
// before the course can be published — "" when the lesson is complete.
func lessonPublishGap(l coursesmodule.LessonRow) string {
	switch l.ContentType {
	case "text", "assignment":
		if l.Content == nil || strings.TrimSpace(*l.Content) == "" {
			return "perlu isi konten"
		}
	default:
		if l.ContentURL == nil || strings.TrimSpace(*l.ContentURL) == "" {
			return "perlu URL"
		}
	}
	switch l.CompletionMode {
	case "timer":
		if l.MinViewMinutes == nil || *l.MinViewMinutes < 1 {
			return "perlu menit timer"
		}
	case "read_through":
		if l.ContentURL == nil || !pdfURLRe.MatchString(strings.TrimSpace(*l.ContentURL)) {
			return "perlu URL PDF"
		}
	}
	return ""
}

func (r courseToolRegistry) execCreateLessons(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	var args struct {
		Modules []struct {
			ModulePosition int            `json:"module_position"`
			Lessons        []aiLessonArgs `json:"lessons"`
		} `json:"modules"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	if len(args.Modules) == 0 {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "modules kosong — kirim minimal satu modul berisi lesson."}, nil
	}
	courseID, err := r.resolveTargetCourse(ctx, req)
	if err != nil {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: err.Error()}, nil
	}
	if rej := r.requireWritableDraftCourse(ctx, call, courseID); rej != nil {
		return *rej, nil
	}
	detail, err := r.store.CourseOutline(ctx, r.tenantID, courseID)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal memuat struktur course: %w", err)
	}

	// Validate the whole payload first, write nothing on any rejection, so
	// the "Tidak ada lesson yang disimpan" contract holds across modules.
	type moduleBatch struct {
		position int
		moduleID string
		lessons  []coursesmodule.AILessonCreate
	}
	batches := make([]moduleBatch, 0, len(args.Modules))
	for _, m := range args.Modules {
		if len(m.Lessons) == 0 {
			return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected",
				Content: fmt.Sprintf("modul posisi %d tanpa lesson — kirim minimal satu lesson per modul. Tidak ada lesson yang disimpan.", m.ModulePosition)}, nil
		}
		if m.ModulePosition < 1 || m.ModulePosition > len(detail.Modules) {
			return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected",
				Content: fmt.Sprintf("module_position %d di luar jangkauan (course punya %d modul). Tidak ada lesson yang disimpan. Panggil get_course_outline.", m.ModulePosition, len(detail.Modules))}, nil
		}
		lessons := make([]coursesmodule.AILessonCreate, 0, len(m.Lessons))
		for i, l := range m.Lessons {
			lc := coursesmodule.AILessonCreate{
				Title:          strVal(l.Title),
				ContentType:    strVal(l.ContentType),
				Content:        strVal(l.Content),
				ContentURL:     strVal(l.ContentURL),
				CompletionMode: strVal(l.CompletionMode),
			}
			if lc.CompletionMode == "" {
				lc.CompletionMode = "manual"
			}
			if l.MinViewMinutes != nil {
				lc.MinViewMinutes = *l.MinViewMinutes
			}
			if l.DurationMinutes != nil {
				lc.DurationMinutes = *l.DurationMinutes
			}
			if l.HideVideoControls != nil {
				lc.HideVideoControls = *l.HideVideoControls
			}
			if msg := validateLessonStructure(lc.Title, lc.ContentType, lc.ContentURL, lc.CompletionMode, l.MinViewMinutes); msg != "" {
				return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected",
					Content: fmt.Sprintf("modul posisi %d, lesson ke-%d ditolak: %s. Tidak ada lesson yang disimpan — perbaiki lalu kirim ulang.", m.ModulePosition, i+1, msg)}, nil
			}
			lessons = append(lessons, lc)
		}
		batches = append(batches, moduleBatch{position: m.ModulePosition, moduleID: detail.Modules[m.ModulePosition-1].ID, lessons: lessons})
	}

	// ponytail: per-module txs; single tx across modules if partial writes ever bite
	var saved []string
	var incomplete []string
	for _, b := range batches {
		n, err := r.store.CreateLessons(ctx, r.tenantID, courseID, b.moduleID, b.lessons, r.aiAudit(req, call))
		if err != nil {
			return chatagent.ToolResult{}, fmt.Errorf("gagal menambah lesson di modul %d: %w — modul sebelumnya sudah tersimpan, panggil get_course_outline untuk lanjut", b.position, err)
		}
		saved = append(saved, fmt.Sprintf("%d lesson ke modul %d", n, b.position))
		// Report which just-added lessons still need content/URL, so the agent
		// can prompt the teacher (e.g. ask for a video's YouTube link).
		for i, lc := range b.lessons {
			if pending := pendingLessonInput(lc); pending != "" {
				incomplete = append(incomplete, fmt.Sprintf("lesson %d.%d (%q): %s", b.position, i+1, lc.Title, pending))
			}
		}
	}
	msg := "BERHASIL: " + strings.Join(saved, ", ") + " ditambahkan."
	if len(incomplete) > 0 {
		msg += " Masih perlu dilengkapi (minta detailnya ke guru lalu isi dengan update_course_lesson):\n" + strings.Join(incomplete, "\n")
	}
	msg += fmt.Sprintf("\nTampilkan tautan berikut PERSIS: %s", courseViewLink(courseID))
	return chatagent.ToolResult{ToolCallID: call.ID, Content: msg}, nil
}

// pendingLessonInput mirrors lessonPublishGap for a just-built create payload.
func pendingLessonInput(lc coursesmodule.AILessonCreate) string {
	switch lc.ContentType {
	case "text", "assignment":
		if strings.TrimSpace(lc.Content) == "" {
			return "perlu isi konten"
		}
	default:
		if strings.TrimSpace(lc.ContentURL) == "" {
			if lc.ContentType == "video" {
				return "perlu URL video (YouTube atau URL video)"
			}
			return "perlu URL"
		}
	}
	if lc.CompletionMode == "timer" && lc.MinViewMinutes < 1 {
		return "perlu menit timer"
	}
	if lc.CompletionMode == "read_through" && !pdfURLRe.MatchString(strings.TrimSpace(lc.ContentURL)) {
		return "perlu URL PDF"
	}
	return ""
}

func (r courseToolRegistry) execUpdateLesson(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	var args struct {
		ModulePosition int          `json:"module_position"`
		LessonPosition int          `json:"lesson_position"`
		Fields         aiLessonArgs `json:"fields"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	courseID, err := r.resolveTargetCourse(ctx, req)
	if err != nil {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: err.Error()}, nil
	}
	if rej := r.requireWritableDraftCourse(ctx, call, courseID); rej != nil {
		return *rej, nil
	}
	detail, err := r.store.CourseOutline(ctx, r.tenantID, courseID)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal memuat struktur course: %w", err)
	}
	if args.ModulePosition < 1 || args.ModulePosition > len(detail.Modules) {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected",
			Content: fmt.Sprintf("module_position %d di luar jangkauan (%d modul).", args.ModulePosition, len(detail.Modules))}, nil
	}
	mod := detail.Modules[args.ModulePosition-1]
	if args.LessonPosition < 1 || args.LessonPosition > len(mod.Lessons) {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected",
			Content: fmt.Sprintf("lesson_position %d di luar jangkauan (modul %d punya %d lesson).", args.LessonPosition, args.ModulePosition, len(mod.Lessons))}, nil
	}
	current := mod.Lessons[args.LessonPosition-1]

	// Validate the MERGED end state so a partial edit can't leave the lesson
	// structurally wrong (e.g. setting completion_mode video_end while the
	// type stays text). Completeness is not required here — filling a URL in
	// later is the whole point.
	mergedMin := current.MinViewMinutes
	if args.Fields.MinViewMinutes != nil {
		mergedMin = args.Fields.MinViewMinutes
	}
	if msg := validateLessonStructure(
		pick(args.Fields.Title, current.Title),
		pick(args.Fields.ContentType, current.ContentType),
		pick(args.Fields.ContentURL, strPtrVal(current.ContentURL)),
		pick(args.Fields.CompletionMode, current.CompletionMode),
		mergedMin,
	); msg != "" {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "perubahan ditolak: " + msg}, nil
	}

	patch := coursesmodule.AILessonPatch{
		Title: args.Fields.Title, ContentType: args.Fields.ContentType, Content: args.Fields.Content,
		ContentURL: args.Fields.ContentURL, CompletionMode: args.Fields.CompletionMode,
		MinViewMinutes: args.Fields.MinViewMinutes, DurationMinutes: args.Fields.DurationMinutes,
		HideVideoControls: args.Fields.HideVideoControls,
	}
	if err := r.store.UpdateLesson(ctx, r.tenantID, courseID, current.ID, patch, r.aiAudit(req, call)); err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal mengubah lesson: %w", err)
	}
	return chatagent.ToolResult{ToolCallID: call.ID,
		Content: fmt.Sprintf("BERHASIL: lesson %d.%d diperbarui. Tampilkan tautan berikut PERSIS: %s", args.ModulePosition, args.LessonPosition, courseViewLink(courseID)),
	}, nil
}

func strVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func strPtrVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func pick(override *string, current string) string {
	if override != nil {
		return *override
	}
	return current
}

// ---- production DB-backed store -------------------------------------------------

type dbCourseToolStore struct {
	db *sql.DB
}

func (s dbCourseToolStore) FindCourses(ctx context.Context, tenantID, userID, subject, title string, limit int) ([]courseMatch, error) {
	query := `
		SELECT c.id::text, c.title, c.status, COALESCE(sub.name, ''), COALESCE(c.grade_level, ''),
		       (SELECT count(*) FROM course_modules m WHERE m.course_id = c.id),
		       (SELECT count(*) FROM course_lessons l JOIN course_modules m ON m.id = l.module_id WHERE m.course_id = c.id)
		  FROM courses c
		  LEFT JOIN subjects sub ON sub.id = c.subject_id
		 WHERE c.tenant_id = $1
		   AND c.status <> 'archived'
		   AND (c.owner_user_id = $2 OR c.created_by = $2)`
	args := []any{tenantID, userID}
	idx := 3
	if subject != "" {
		query += fmt.Sprintf(" AND (sub.name ILIKE $%d OR c.title ILIKE $%d)", idx, idx)
		args = append(args, "%"+subject+"%")
		idx++
	}
	if title != "" {
		query += fmt.Sprintf(" AND c.title ILIKE $%d", idx)
		args = append(args, "%"+title+"%")
		idx++
	}
	query += fmt.Sprintf(" ORDER BY c.created_at DESC LIMIT $%d", idx)
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []courseMatch{}
	for rows.Next() {
		var m courseMatch
		if err := rows.Scan(&m.ID, &m.Title, &m.Status, &m.SubjectName, &m.GradeLevel, &m.ModuleCount, &m.LessonCount); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s dbCourseToolStore) CourseStatusAndAccess(ctx context.Context, tenantID, userID string, roles []string, courseID string) (string, bool, error) {
	var status string
	if err := s.db.QueryRowContext(ctx,
		`SELECT status FROM courses WHERE id = $1 AND tenant_id = NULLIF($2,'')::uuid`, courseID, tenantID,
	).Scan(&status); err != nil {
		return "", false, err
	}
	access, err := collabmodule.ResolveCourseAccess(ctx, s.db, tenantID, collabmodule.AuthContext{UserID: userID, Roles: roles}, courseID)
	if err != nil {
		return "", false, err
	}
	return status, access.CanWrite, nil
}

func (s dbCourseToolStore) CourseOutline(ctx context.Context, tenantID, courseID string) (*coursesmodule.CourseDetail, error) {
	return coursesmodule.LoadCourseDetailForAI(ctx, s.db, tenantID, courseID)
}

func (s dbCourseToolStore) ResolveSubjectID(ctx context.Context, tenantID, subjectName string) (string, string, bool, error) {
	return dbExamToolStore{db: s.db}.ResolveSubjectID(ctx, tenantID, subjectName)
}

func (s dbCourseToolStore) CreateCourse(ctx context.Context, in coursesmodule.AICreateCourseInput) (string, error) {
	return coursesmodule.CreateCourseByAI(ctx, s.db, in)
}

func (s dbCourseToolStore) CreateModules(ctx context.Context, tenantID, courseID string, mods []coursesmodule.AIModuleCreate, audit aiaudit.Audit) (int, error) {
	return coursesmodule.CreateModulesByAI(ctx, s.db, tenantID, courseID, mods, audit)
}

func (s dbCourseToolStore) CreateLessons(ctx context.Context, tenantID, courseID, moduleID string, lessons []coursesmodule.AILessonCreate, audit aiaudit.Audit) (int, error) {
	return coursesmodule.CreateLessonsByAI(ctx, s.db, tenantID, courseID, moduleID, lessons, audit)
}

func (s dbCourseToolStore) UpdateLesson(ctx context.Context, tenantID, courseID, lessonID string, patch coursesmodule.AILessonPatch, audit aiaudit.Audit) error {
	return coursesmodule.UpdateLessonByAI(ctx, s.db, tenantID, courseID, lessonID, patch, audit)
}

func (s dbCourseToolStore) SetSessionTargetCourse(ctx context.Context, sessionID, userID, courseID string) error {
	if strings.TrimSpace(sessionID) == "" {
		return nil
	}
	return airuntime.SaveSessionTargetCourse(ctx, airuntime.NewSQLStore(s.db), sessionID, userID, courseID)
}

func (s dbCourseToolStore) LoadSessionTargetCourse(ctx context.Context, sessionID, userID string) (string, error) {
	if strings.TrimSpace(sessionID) == "" {
		return "", nil
	}
	return airuntime.LoadSessionTargetCourse(ctx, airuntime.NewSQLStore(s.db), sessionID, userID)
}
