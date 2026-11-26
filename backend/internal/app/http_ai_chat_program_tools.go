package app

// Program-builder agent tools. Same conventions as the course/exam tools.
// Program items reference courses/exams WITHOUT the model ever handling a
// UUID: add_program_items takes titles and the store resolves them with a
// deterministic two-stage match (exact case-insensitive equality first, then
// unique substring); 0 or >1 matches rejects the whole call listing the
// candidate titles so the model retries with the precise full title.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	chatagent "morfoschools/backend/internal/agents/chat"
	programsmodule "morfoschools/backend/internal/modules/programs"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
	"morfoschools/backend/internal/platform/aiaudit"
	"morfoschools/backend/internal/platform/airuntime"
)

const (
	findProgramsToolName          = "find_programs"
	createProgramToolName         = "create_program"
	getProgramStructureToolName   = "get_program_structure"
	createProgramSectionsToolName = "create_program_sections"
	deleteProgramSectionToolName  = "delete_program_section"
	addProgramItemsToolName       = "add_program_items"
)

type programMatch struct {
	ID           string
	Title        string
	Status       string
	Kind         string
	GradeLevel   string
	SectionCount int
	ItemCount    int
}

// itemResolution is the outcome of one deterministic title match.
type itemResolution struct {
	ID         string   // non-empty when resolved to exactly one item
	Title      string   // canonical title when resolved
	Status     string   // status when resolved
	Candidates []string // candidate titles when ambiguous (empty + no ID = not found)
}

type programToolStore interface {
	FindPrograms(ctx context.Context, tenantID, userID, title, kind string, limit int) ([]programMatch, error)
	// ProgramStatusOwner: sql.ErrNoRows when missing in tenant.
	ProgramStatusOwner(ctx context.Context, tenantID, programID string) (status, ownerUserID string, err error)
	ProgramStructure(ctx context.Context, tenantID, programID string) ([]programsmodule.ProgramSectionRow, error)
	ValidateGradeLevel(ctx context.Context, tenantID, gradeLevel string) map[string]string
	CreateProgram(ctx context.Context, in programsmodule.AICreateProgramInput) (string, error)
	CreateSections(ctx context.Context, tenantID, actorID, programID string, secs []programsmodule.AISectionCreate, audit aiaudit.Audit) (int, error)
	DeleteSection(ctx context.Context, tenantID, actorID, programID, sectionID string, audit aiaudit.Audit) error
	AddItems(ctx context.Context, tenantID, actorID, programID string, items []programsmodule.AIItemCreate, audit aiaudit.Audit) (int, error)
	ResolveItemByTitle(ctx context.Context, tenantID, itemType, title string) (itemResolution, error)
	SetSessionTargetProgram(ctx context.Context, sessionID, userID, programID string) error
	LoadSessionTargetProgram(ctx context.Context, sessionID, userID string) (string, error)
}

type programToolRegistry struct {
	store    programToolStore
	tenantID string
	userID   string
	canWrite bool
}

func (a *App) programToolRegistry(auth *AuthContext, tenantID string) chatagent.ToolRegistry {
	return programToolRegistry{
		store:    dbProgramToolStore{db: a.db},
		tenantID: tenantID,
		userID:   auth.UserID,
		canWrite: hasPermission(auth, "programs:write"),
	}
}

func (r programToolRegistry) aiAudit(req chatagent.Request, call chatagent.ToolCall) aiaudit.Audit {
	return aiaudit.Audit{TenantID: r.tenantID, ActorID: r.userID, SessionID: req.SessionID, ToolCallID: call.ID, RequestID: req.RequestID}
}

func programViewLink(programID string) string {
	return fmt.Sprintf("[Lihat program →](/app/programs/%s)", programID)
}

func (r programToolRegistry) Specs(chatagent.Request) []chatagent.ToolSpec {
	specs := []chatagent.ToolSpec{
		{
			Name:        findProgramsToolName,
			Description: "Cari program milik guru untuk dijadikan target kerja. Bila cocok tepat satu, program itu otomatis menjadi target aktif sesi.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title": map[string]any{"type": "string", "description": "Potongan judul program (opsional)."},
					"kind":  map[string]any{"type": "string", "enum": []string{"regular", "remedial", "enrichment", "tryout"}, "description": "Jenis program (opsional)."},
				},
			},
		},
		{
			Name:        getProgramStructureToolName,
			Description: "Baca struktur program target (section dan step bernomor 1-based, dengan status referensi course/exam) sebelum menambah apa pun.",
			Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
	if !r.canWrite {
		return specs
	}
	return append(specs,
		chatagent.ToolSpec{
			Name:        createProgramToolName,
			Description: "Buat program baru (draft) setelah guru menyetujui. Program bisa berisi satu item saja atau susunan satu semester. Program baru otomatis menjadi target aktif sesi.",
			Mutating:    true,
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title":       map[string]any{"type": "string"},
					"description": map[string]any{"type": "string"},
					"kind":        map[string]any{"type": "string", "enum": []string{"regular", "remedial", "enrichment", "tryout"}, "description": "Default regular."},
					"grade_level": map[string]any{"type": "string", "description": "Kelas 1-12 sesuai profil sekolah (opsional)."},
				},
				"required":             []string{"title"},
				"additionalProperties": false,
			},
		},
		chatagent.ToolSpec{
			Name:        createProgramSectionsToolName,
			Description: "Tambah section (tahap) baru ke program target, berurutan di akhir. unlock_mode: sequential = step harus diselesaikan berurutan; always_open = semua step terbuka bebas. Section yang judulnya sudah ada akan DILEWATI, bukan digandakan.",
			Mutating:    true,
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"sections": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"title":       map[string]any{"type": "string"},
								"unlock_mode": map[string]any{"type": "string", "enum": []string{"sequential", "always_open"}},
							},
							"required":             []string{"title", "unlock_mode"},
							"additionalProperties": false,
						},
					},
				},
				"required":             []string{"sections"},
				"additionalProperties": false,
			},
		},
		chatagent.ToolSpec{
			Name:        deleteProgramSectionToolName,
			Description: "Hapus SATU section dari program target beserta seluruh step di dalamnya. Merusak dan tidak bisa dibatalkan: WAJIB panggil get_program_structure lebih dulu dan minta persetujuan eksplisit pengguna atas judul section yang akan dihapus. Course dan exam yang dirujuk tidak ikut terhapus, hanya lepas dari program ini.",
			Mutating:    true,
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"section_position": map[string]any{"type": "integer", "description": "Nomor section 1-based dari get_program_structure."},
					"confirm_title":    map[string]any{"type": "string", "description": "Judul section persis seperti di get_program_structure. Dicocokkan sebagai pengaman agar nomor yang meleset tidak menghapus section yang salah."},
				},
				"required":             []string{"section_position", "confirm_title"},
				"additionalProperties": false,
			},
		},
		chatagent.ToolSpec{
			Name:        addProgramItemsToolName,
			Description: "Tambah step (course atau exam) ke section program target. Item dirujuk dengan JUDUL — bila judul tidak unik, panggilan ditolak beserta daftar kandidat; ulangi dengan judul lengkap persis.",
			Mutating:    true,
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"items": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"section_position": map[string]any{"type": "integer", "description": "Nomor section 1-based."},
								"item_type":        map[string]any{"type": "string", "enum": []string{"course", "exam"}},
								"title":            map[string]any{"type": "string", "description": "Judul course/exam di tenant ini."},
								"is_required":      map[string]any{"type": "boolean", "description": "Default true. Program butuh minimal satu step wajib agar bisa dipublish."},
							},
							"required":             []string{"section_position", "item_type", "title"},
							"additionalProperties": false,
						},
					},
				},
				"required":             []string{"items"},
				"additionalProperties": false,
			},
		},
	)
}

func (r programToolRegistry) Execute(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	switch call.Name {
	case findProgramsToolName:
		return r.execFind(ctx, req, call)
	case getProgramStructureToolName:
		return r.execStructure(ctx, req, call)
	case createProgramToolName:
		return r.execCreate(ctx, req, call)
	case deleteProgramSectionToolName:
		return r.execDeleteSection(ctx, req, call)
	case createProgramSectionsToolName:
		return r.execCreateSections(ctx, req, call)
	case addProgramItemsToolName:
		return r.execAddItems(ctx, req, call)
	default:
		return chatagent.ToolResult{}, fmt.Errorf("unknown tool %q", call.Name)
	}
}

func (r programToolRegistry) resolveTargetProgram(ctx context.Context, req chatagent.Request) (string, error) {
	if id := strings.TrimSpace(req.ActiveEntities["programId"]); id != "" {
		return id, nil
	}
	if id, err := r.store.LoadSessionTargetProgram(ctx, req.SessionID, r.userID); err == nil && strings.TrimSpace(id) != "" {
		return id, nil
	}
	return "", fmt.Errorf("belum ada program target; cari dengan find_programs (atau buat dengan create_program) lebih dulu")
}

// requireOwnedDraftProgram maps ownership/status problems to rejected results.
func (r programToolRegistry) requireOwnedDraftProgram(ctx context.Context, call chatagent.ToolCall, programID string) *chatagent.ToolResult {
	status, owner, err := r.store.ProgramStatusOwner(ctx, r.tenantID, programID)
	if err != nil {
		return &chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "Program target tidak ditemukan. Tetapkan ulang target dengan find_programs."}
	}
	if owner != r.userID {
		return &chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "Program ini bukan milikmu — hanya pemilik yang bisa mengubahnya lewat agent."}
	}
	if status != "draft" {
		return &chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "Program berstatus " + status + " — struktur terkunci setelah publish."}
	}
	return nil
}

func (r programToolRegistry) execFind(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	var args struct {
		Title string `json:"title"`
		Kind  string `json:"kind"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	matches, err := r.store.FindPrograms(ctx, r.tenantID, r.userID, strings.TrimSpace(args.Title), strings.TrimSpace(args.Kind), 10)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal mencari program: %w", err)
	}
	if len(matches) == 1 {
		if err := r.store.SetSessionTargetProgram(ctx, req.SessionID, r.userID, matches[0].ID); err != nil {
			return chatagent.ToolResult{}, fmt.Errorf("gagal menetapkan target: %w", err)
		}
	}
	return chatagent.ToolResult{ToolCallID: call.ID, Content: formatProgramMatches(matches)}, nil
}

func formatProgramMatches(matches []programMatch) string {
	switch len(matches) {
	case 0:
		return "Tidak ada program milikmu yang cocok. Tawarkan ke guru untuk membuat program baru (create_program)."
	case 1:
		m := matches[0]
		return fmt.Sprintf("Ditemukan tepat satu program dan sudah menjadi **target aktif**:\n%s\nPanggil get_program_structure untuk melihat susunannya.",
			wrapUntrustedData(fmt.Sprintf("judul: %q | status: %s | jenis: %s | kelas: %s | %d section | %d step",
				m.Title, m.Status, m.Kind, orDash(m.GradeLevel), m.SectionCount, m.ItemCount)))
	default:
		var b strings.Builder
		for i, m := range matches {
			fmt.Fprintf(&b, "%d. %q (status: %s, jenis: %s, %d section, %d step)\n", i+1, m.Title, m.Status, m.Kind, m.SectionCount, m.ItemCount)
		}
		return fmt.Sprintf("Ada %d program yang cocok — belum dijadikan target. Minta guru memilih, lalu panggil find_programs lagi dengan `title` yang lebih spesifik:\n%s",
			len(matches), wrapUntrustedData(strings.TrimSpace(b.String())))
	}
}

func (r programToolRegistry) execStructure(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	programID, err := r.resolveTargetProgram(ctx, req)
	if err != nil {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: err.Error()}, nil
	}
	if _, _, err := r.store.ProgramStatusOwner(ctx, r.tenantID, programID); err != nil {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "Program target tidak ditemukan."}, nil
	}
	sections, err := r.store.ProgramStructure(ctx, r.tenantID, programID)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal memuat struktur program: %w", err)
	}
	return chatagent.ToolResult{ToolCallID: call.ID, Content: formatProgramStructure(sections)}, nil
}

func formatProgramStructure(sections []programsmodule.ProgramSectionRow) string {
	if len(sections) == 0 {
		return "Program target belum punya section. Mulai dengan create_program_sections."
	}
	var b strings.Builder
	for si, s := range sections {
		fmt.Fprintf(&b, "section %d: %q | unlock: %s | %d step\n", si+1, s.Title, s.UnlockMode, len(s.Items))
		for ii, it := range s.Items {
			req := "wajib"
			if !it.IsRequired {
				req = "opsional"
			}
			fmt.Fprintf(&b, "  step %d.%d: [%s] %q | status ref: %s | %s\n", si+1, ii+1, it.ItemType, it.Title, it.Status, req)
		}
	}
	return "Struktur program target (addressing 1-based; referensi berstatus draft akan memblokir publish):\n" + wrapUntrustedData(strings.TrimSpace(b.String()))
}

func (r programToolRegistry) execCreate(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	if !r.canWrite {
		return chatagent.ToolResult{}, fmt.Errorf("kamu tidak punya izin membuat program")
	}
	var args struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Kind        string `json:"kind"`
		GradeLevel  string `json:"grade_level"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	title := strings.TrimSpace(args.Title)
	if title == "" {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "Judul program wajib diisi."}, nil
	}
	grade := strings.TrimSpace(args.GradeLevel)
	if grade != "" {
		if fields := r.store.ValidateGradeLevel(ctx, r.tenantID, grade); len(fields) > 0 {
			for _, msg := range fields {
				return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "grade_level ditolak: " + msg}, nil
			}
		}
	}
	programID, err := r.store.CreateProgram(ctx, programsmodule.AICreateProgramInput{
		TenantID: r.tenantID, ActorID: r.userID, Title: title, Description: strings.TrimSpace(args.Description),
		Kind: normalizeProgramKind(args.Kind), GradeLevel: grade, Audit: r.aiAudit(req, call),
	})
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal membuat program: %w", err)
	}
	if err := r.store.SetSessionTargetProgram(ctx, req.SessionID, r.userID, programID); err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal menetapkan target: %w", err)
	}
	return chatagent.ToolResult{ToolCallID: call.ID,
		Content: fmt.Sprintf("BERHASIL: program \"%s\" dibuat (draft) dan menjadi target aktif. Lanjutkan dengan create_program_sections. Tampilkan tautan berikut PERSIS: %s", title, programViewLink(programID)),
	}, nil
}

// normalizeProgramKind is deterministic vocabulary aliasing (not intent
// inference), mirroring normalizeExamType.
func normalizeProgramKind(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "regular", "remedial", "enrichment", "tryout":
		return strings.ToLower(strings.TrimSpace(s))
	case "reguler":
		return "regular"
	case "pengayaan":
		return "enrichment"
	case "try out", "try-out":
		return "tryout"
	default:
		return "regular"
	}
}

func (r programToolRegistry) execCreateSections(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	var args struct {
		Sections []struct {
			Title      string `json:"title"`
			UnlockMode string `json:"unlock_mode"`
		} `json:"sections"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	if len(args.Sections) == 0 {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "sections kosong — kirim minimal satu section."}, nil
	}
	programID, err := r.resolveTargetProgram(ctx, req)
	if err != nil {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: err.Error()}, nil
	}
	if rej := r.requireOwnedDraftProgram(ctx, call, programID); rej != nil {
		return *rej, nil
	}
	// Judul yang sudah ada DILEWATI, bukan ditambahkan lagi. Ini yang membuat
	// tool-nya idempoten: giliran yang putus di tengah lalu diulang ("lanjutkan")
	// dulu menghasilkan section 1-4 tercipta dua kali, karena skill hanya
	// MENYURUH model memanggil get_program_structure — tidak ada yang
	// memaksanya. Penjagaannya harus ada di sini, di titik semua pemanggil
	// lewat, bukan di dokumen yang bisa diabaikan model.
	existing, err := r.store.ProgramStructure(ctx, r.tenantID, programID)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal memuat struktur program: %w", err)
	}
	taken := make(map[string]bool, len(existing))
	for _, s := range existing {
		taken[normalizeSectionTitle(s.Title)] = true
	}

	secs := make([]programsmodule.AISectionCreate, 0, len(args.Sections))
	skipped := make([]string, 0)
	for i, s := range args.Sections {
		if strings.TrimSpace(s.Title) == "" {
			return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: fmt.Sprintf("section ke-%d: judul wajib diisi.", i+1)}, nil
		}
		if s.UnlockMode != "sequential" && s.UnlockMode != "always_open" {
			return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: fmt.Sprintf("section ke-%d: unlock_mode harus sequential atau always_open.", i+1)}, nil
		}
		key := normalizeSectionTitle(s.Title)
		// Duplikat di dalam satu payload juga dilewati, bukan hanya yang
		// bentrok dengan section yang sudah tersimpan.
		if taken[key] {
			skipped = append(skipped, strings.TrimSpace(s.Title))
			continue
		}
		taken[key] = true
		secs = append(secs, programsmodule.AISectionCreate{Title: s.Title, UnlockMode: s.UnlockMode})
	}

	created := 0
	if len(secs) > 0 {
		created, err = r.store.CreateSections(ctx, r.tenantID, r.userID, programID, secs, r.aiAudit(req, call))
		if err != nil {
			return chatagent.ToolResult{}, fmt.Errorf("gagal menambah section: %w", err)
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "BERHASIL: %d section ditambahkan.", created)
	if len(skipped) > 0 {
		fmt.Fprintf(&b, " %d dilewati karena judulnya sudah ada di program ini: %s. JANGAN membuatnya lagi dengan judul lain hanya agar lolos — beri tahu pengguna section itu memang sudah ada.",
			len(skipped), strings.Join(quoteAll(skipped), ", "))
	}
	fmt.Fprintf(&b, " Panggil get_program_structure untuk nomor section terbaru. Tampilkan tautan berikut PERSIS: %s", programViewLink(programID))
	return chatagent.ToolResult{ToolCallID: call.ID, Content: b.String()}, nil
}

// execDeleteSection menghapus satu section. Dua pengaman melapis nomor
// posisi: judul harus dikirim ulang dan dicocokkan, dan penghapusan hanya
// boleh di program draft milik sendiri. Nomor posisi saja terlalu rapuh —
// struktur bisa bergeser antara pemanggilan get_program_structure dan
// penghapusan, dan salah hapus di sini tidak bisa dibatalkan.
func (r programToolRegistry) execDeleteSection(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	var args struct {
		SectionPosition int    `json:"section_position"`
		ConfirmTitle    string `json:"confirm_title"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	programID, err := r.resolveTargetProgram(ctx, req)
	if err != nil {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: err.Error()}, nil
	}
	if rej := r.requireOwnedDraftProgram(ctx, call, programID); rej != nil {
		return *rej, nil
	}
	sections, err := r.store.ProgramStructure(ctx, r.tenantID, programID)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal memuat struktur program: %w", err)
	}
	if args.SectionPosition < 1 || args.SectionPosition > len(sections) {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected",
			Content: fmt.Sprintf("section_position %d di luar jangkauan — program ini punya %d section. Panggil get_program_structure lebih dulu. Tidak ada yang dihapus.", args.SectionPosition, len(sections))}, nil
	}
	target := sections[args.SectionPosition-1]
	if normalizeSectionTitle(args.ConfirmTitle) != normalizeSectionTitle(target.Title) {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected",
			Content: fmt.Sprintf("confirm_title tidak cocok: section %d berjudul %q, bukan %q. Struktur mungkin sudah berubah — panggil get_program_structure lagi. Tidak ada yang dihapus.",
				args.SectionPosition, target.Title, strings.TrimSpace(args.ConfirmTitle))}, nil
	}
	if err := r.store.DeleteSection(ctx, r.tenantID, r.userID, programID, target.ID, r.aiAudit(req, call)); err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal menghapus section: %w", err)
	}
	return chatagent.ToolResult{ToolCallID: call.ID,
		Content: fmt.Sprintf("BERHASIL: section %d %q dihapus beserta %d step di dalamnya. Course/exam yang dirujuk TIDAK ikut terhapus. Nomor section setelahnya bergeser — panggil get_program_structure sebelum operasi berikutnya. Tampilkan tautan berikut PERSIS: %s",
			args.SectionPosition, target.Title, len(target.Items), programViewLink(programID)),
	}, nil
}

// normalizeSectionTitle menyamakan judul untuk pembandingan duplikat: beda
// kapitalisasi atau spasi ganda tetap dianggap section yang sama.
func normalizeSectionTitle(title string) string {
	return strings.ToLower(strings.Join(strings.Fields(title), " "))
}

func quoteAll(values []string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = fmt.Sprintf("%q", v)
	}
	return out
}

func (r programToolRegistry) execAddItems(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	var args struct {
		Items []struct {
			SectionPosition int    `json:"section_position"`
			ItemType        string `json:"item_type"`
			Title           string `json:"title"`
			IsRequired      *bool  `json:"is_required"`
		} `json:"items"`
	}
	if err := decodeToolArgs(call.Arguments, &args); err != nil {
		return chatagent.ToolResult{}, err
	}
	if len(args.Items) == 0 {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "items kosong — kirim minimal satu step."}, nil
	}
	programID, err := r.resolveTargetProgram(ctx, req)
	if err != nil {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: err.Error()}, nil
	}
	if rej := r.requireOwnedDraftProgram(ctx, call, programID); rej != nil {
		return *rej, nil
	}
	sections, err := r.store.ProgramStructure(ctx, r.tenantID, programID)
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal memuat struktur program: %w", err)
	}
	if len(sections) == 0 {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "Program belum punya section — buat dulu dengan create_program_sections."}, nil
	}

	resolved := make([]programsmodule.AIItemCreate, 0, len(args.Items))
	var problems []string
	for i, it := range args.Items {
		if it.ItemType != "course" && it.ItemType != "exam" {
			return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: fmt.Sprintf("step ke-%d: item_type harus course atau exam.", i+1)}, nil
		}
		if it.SectionPosition < 1 || it.SectionPosition > len(sections) {
			return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected",
				Content: fmt.Sprintf("step ke-%d: section_position %d di luar jangkauan (%d section).", i+1, it.SectionPosition, len(sections))}, nil
		}
		res, err := r.store.ResolveItemByTitle(ctx, r.tenantID, it.ItemType, strings.TrimSpace(it.Title))
		if err != nil {
			return chatagent.ToolResult{}, fmt.Errorf("gagal mencari %s: %w", it.ItemType, err)
		}
		switch {
		case res.ID != "":
			required := true
			if it.IsRequired != nil {
				required = *it.IsRequired
			}
			resolved = append(resolved, programsmodule.AIItemCreate{
				SectionID: sections[it.SectionPosition-1].ID, ItemType: it.ItemType, ItemID: res.ID, IsRequired: required,
			})
		case len(res.Candidates) == 0:
			problems = append(problems, fmt.Sprintf("step ke-%d: tidak ada %s berjudul %q", i+1, it.ItemType, it.Title))
		default:
			problems = append(problems, fmt.Sprintf("step ke-%d: judul %q ambigu; kandidat: %s", i+1, it.Title, strings.Join(res.Candidates, " | ")))
		}
	}
	if len(problems) > 0 {
		return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected",
			Content: "Tidak ada step yang disimpan. Ulangi add_program_items dengan judul lengkap persis:\n" + wrapUntrustedData(strings.Join(problems, "\n"))}, nil
	}

	n, err := r.store.AddItems(ctx, r.tenantID, r.userID, programID, resolved, r.aiAudit(req, call))
	if err != nil {
		if errors.Is(err, programsmodule.ErrItemInvalid) {
			return chatagent.ToolResult{ToolCallID: call.ID, Outcome: "rejected", Content: "Step ditolak: " + err.Error()}, nil
		}
		return chatagent.ToolResult{}, fmt.Errorf("gagal menambah step: %w", err)
	}
	return chatagent.ToolResult{ToolCallID: call.ID,
		Content: fmt.Sprintf("BERHASIL: %d step ditambahkan ke program target. Tampilkan tautan berikut PERSIS: %s", n, programViewLink(programID)),
	}, nil
}

// ---- production DB-backed store -------------------------------------------------

type dbProgramToolStore struct {
	db *sql.DB
}

func (s dbProgramToolStore) FindPrograms(ctx context.Context, tenantID, userID, title, kind string, limit int) ([]programMatch, error) {
	query := `
		SELECT p.id::text, p.title, p.status, p.kind, COALESCE(p.grade_level, ''),
		       (SELECT count(*) FROM program_sections ps WHERE ps.program_id = p.id),
		       (SELECT count(*) FROM program_items pi WHERE pi.program_id = p.id)
		  FROM programs p
		 WHERE p.tenant_id = $1 AND p.status <> 'archived' AND p.owner_user_id = $2`
	args := []any{tenantID, userID}
	idx := 3
	if title != "" {
		query += fmt.Sprintf(" AND p.title ILIKE $%d", idx)
		args = append(args, "%"+title+"%")
		idx++
	}
	if kind != "" {
		query += fmt.Sprintf(" AND p.kind = $%d", idx)
		args = append(args, kind)
		idx++
	}
	query += fmt.Sprintf(" ORDER BY p.created_at DESC LIMIT $%d", idx)
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []programMatch{}
	for rows.Next() {
		var m programMatch
		if err := rows.Scan(&m.ID, &m.Title, &m.Status, &m.Kind, &m.GradeLevel, &m.SectionCount, &m.ItemCount); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s dbProgramToolStore) ProgramStatusOwner(ctx context.Context, tenantID, programID string) (string, string, error) {
	var status, owner string
	err := s.db.QueryRowContext(ctx,
		`SELECT status, owner_user_id::text FROM programs WHERE id = $1 AND tenant_id = NULLIF($2,'')::uuid`,
		programID, tenantID).Scan(&status, &owner)
	return status, owner, err
}

func (s dbProgramToolStore) ProgramStructure(ctx context.Context, tenantID, programID string) ([]programsmodule.ProgramSectionRow, error) {
	return programsmodule.NewProgramRepository(s.db).ListSections(ctx, tenantID, programID)
}

func (s dbProgramToolStore) ValidateGradeLevel(ctx context.Context, tenantID, gradeLevel string) map[string]string {
	return tenancymodule.ValidateTenantGradeLevel(ctx, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, s.db, tenantID)
	}, tenantID, gradeLevel)
}

func (s dbProgramToolStore) CreateProgram(ctx context.Context, in programsmodule.AICreateProgramInput) (string, error) {
	return programsmodule.CreateProgramByAI(ctx, s.db, in)
}

func (s dbProgramToolStore) CreateSections(ctx context.Context, tenantID, actorID, programID string, secs []programsmodule.AISectionCreate, audit aiaudit.Audit) (int, error) {
	return programsmodule.CreateSectionsByAI(ctx, s.db, tenantID, actorID, programID, secs, audit)
}

func (s dbProgramToolStore) DeleteSection(ctx context.Context, tenantID, actorID, programID, sectionID string, audit aiaudit.Audit) error {
	return programsmodule.DeleteSectionByAI(ctx, s.db, tenantID, actorID, programID, sectionID, audit)
}

func (s dbProgramToolStore) AddItems(ctx context.Context, tenantID, actorID, programID string, items []programsmodule.AIItemCreate, audit aiaudit.Audit) (int, error) {
	return programsmodule.AddItemsByAI(ctx, s.db, tenantID, actorID, programID, items, audit)
}

// ResolveItemByTitle: deterministic two-stage match. Stage 1 exact
// case-insensitive equality; stage 2 unique substring. Anything else returns
// candidates (≤10) for the model's retry loop.
func (s dbProgramToolStore) ResolveItemByTitle(ctx context.Context, tenantID, itemType, title string) (itemResolution, error) {
	table := "courses"
	if itemType == "exam" {
		table = "exams"
	}
	collect := func(query string, args ...any) ([]itemResolution, error) {
		rows, err := s.db.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []itemResolution
		for rows.Next() {
			var it itemResolution
			if err := rows.Scan(&it.ID, &it.Title, &it.Status); err != nil {
				return nil, err
			}
			out = append(out, it)
		}
		return out, rows.Err()
	}

	exact, err := collect(
		`SELECT id::text, title, status FROM `+table+`
		  WHERE tenant_id = $1 AND status <> 'archived' AND LOWER(title) = LOWER($2) LIMIT 11`,
		tenantID, title)
	if err != nil {
		return itemResolution{}, err
	}
	if len(exact) == 1 {
		return exact[0], nil
	}
	if len(exact) > 1 {
		return itemResolution{Candidates: titlesOf(exact)}, nil
	}

	partial, err := collect(
		`SELECT id::text, title, status FROM `+table+`
		  WHERE tenant_id = $1 AND status <> 'archived' AND title ILIKE $2
		  ORDER BY title LIMIT 11`,
		tenantID, "%"+title+"%")
	if err != nil {
		return itemResolution{}, err
	}
	if len(partial) == 1 {
		return partial[0], nil
	}
	return itemResolution{Candidates: titlesOf(partial)}, nil
}

func titlesOf(items []itemResolution) []string {
	out := make([]string, 0, len(items))
	for i, it := range items {
		if i >= 10 {
			break
		}
		out = append(out, fmt.Sprintf("%q (%s)", it.Title, it.Status))
	}
	return out
}

func (s dbProgramToolStore) SetSessionTargetProgram(ctx context.Context, sessionID, userID, programID string) error {
	if strings.TrimSpace(sessionID) == "" {
		return nil
	}
	return airuntime.SaveSessionTargetProgram(ctx, airuntime.NewSQLStore(s.db), sessionID, userID, programID)
}

func (s dbProgramToolStore) LoadSessionTargetProgram(ctx context.Context, sessionID, userID string) (string, error) {
	if strings.TrimSpace(sessionID) == "" {
		return "", nil
	}
	return airuntime.LoadSessionTargetProgram(ctx, airuntime.NewSQLStore(s.db), sessionID, userID)
}
