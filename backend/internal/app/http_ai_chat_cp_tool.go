package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	chatagent "morfoschools/backend/internal/agents/chat"
	curriculummodule "morfoschools/backend/internal/modules/curriculum"
)

const cpLookupToolName = "lookup_cp"

// cpLookupMaxDetailedRefs bounds how many matched CP references we expand with
// their full element list, keeping the tool result compact and the turn fast.
const cpLookupMaxDetailedRefs = 3

// cpMasterReader is the read surface the CP lookup tool needs. Extracting it as
// an interface keeps the tool unit-testable without a database.
type cpMasterReader interface {
	List(ctx context.Context, filter curriculummodule.ListCPReferencesFilter) ([]curriculummodule.CPReferenceRow, int, error)
	Load(ctx context.Context, id string) (curriculummodule.CPReferenceRow, error)
}

// dbCPMasterReader is the production cpMasterReader backed by the database.
type dbCPMasterReader struct {
	db *sql.DB
}

func (r dbCPMasterReader) List(ctx context.Context, filter curriculummodule.ListCPReferencesFilter) ([]curriculummodule.CPReferenceRow, int, error) {
	return curriculummodule.ListCPReferences(ctx, r.db, filter)
}

func (r dbCPMasterReader) Load(ctx context.Context, id string) (curriculummodule.CPReferenceRow, error) {
	return curriculummodule.LoadCPReference(ctx, r.db, id)
}

// cpLookupRegistry is a read-only ToolRegistry that grounds kisi-kisi authoring
// in the official Kemendikbud CP master data. It fetches only the reference(s)
// matching the requested subject + phase on demand, so the full master is never
// loaded into the model context.
type cpLookupRegistry struct {
	reader cpMasterReader
}

func (a *App) cpLookupRegistry() chatagent.ToolRegistry {
	return cpLookupRegistry{reader: dbCPMasterReader{db: a.db}}
}

func (r cpLookupRegistry) Specs(chatagent.Request) []chatagent.ToolSpec {
	return []chatagent.ToolSpec{{
		Name:        cpLookupToolName,
		Description: "Ambil Capaian Pembelajaran (CP) resmi Kemendikbud dari master data untuk sebuah mata pelajaran dan fase. WAJIB dipanggil sebelum menyusun kisi-kisi Kurikulum Merdeka. Untuk course dan program, CP bersifat referensi opsional: pakai bila mapel dan kelas diketahui, lewati bila tidak tersedia — jangan pernah mengarang CP.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"subject": map[string]any{
					"type":        "string",
					"description": "Nama atau kode mata pelajaran, mis. 'Matematika', 'IPA', 'Bahasa Indonesia'.",
				},
				"phase": map[string]any{
					"type":        "string",
					"description": "Fase Kurikulum Merdeka (A=kelas 1-2, B=3-4, C=5-6, D=7-9, E=10, F=11-12).",
					"enum":        []string{"A", "B", "C", "D", "E", "F"},
				},
			},
			"required":             []string{"subject", "phase"},
			"additionalProperties": false,
		},
	}}
}

func (r cpLookupRegistry) Execute(ctx context.Context, _ chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	if call.Name != cpLookupToolName {
		return chatagent.ToolResult{}, fmt.Errorf("unknown tool %q", call.Name)
	}
	var args struct {
		Subject string `json:"subject"`
		Phase   string `json:"phase"`
	}
	raw := strings.TrimSpace(call.Arguments)
	if raw == "" {
		raw = "{}"
	}
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("argumen lookup_cp tidak valid: %w", err)
	}
	subject := canonicalCPLookupSubject(args.Subject)
	phase := strings.TrimSpace(args.Phase)
	if subject == "" || phase == "" {
		return chatagent.ToolResult{}, fmt.Errorf("lookup_cp membutuhkan 'subject' dan 'phase'")
	}

	refs, _, err := r.reader.List(ctx, curriculummodule.ListCPReferencesFilter{
		Search: subject,
		Phases: []string{phase},
		Limit:  5,
	})
	if err != nil {
		return chatagent.ToolResult{}, fmt.Errorf("gagal membaca master CP: %w", err)
	}

	return chatagent.ToolResult{ToolCallID: call.ID, Content: r.formatCPLookup(ctx, subject, phase, refs)}, nil
}

// canonicalCPLookupSubject resolves common historical/colloquial curriculum
// labels to current master-data names. This is deterministic vocabulary
// normalization, not semantic intent routing.
func canonicalCPLookupSubject(subject string) string {
	subject = strings.TrimSpace(subject)
	switch strings.ToLower(subject) {
	case "pendidikan kewarganegaraan", "pendidikan kewarganegaraan (pkn)", "pkn", "ppkn", "pkn/ppkn":
		return "Pendidikan Pancasila"
	default:
		return subject
	}
}

func (r cpLookupRegistry) formatCPLookup(ctx context.Context, subject, phase string, refs []curriculummodule.CPReferenceRow) string {
	if len(refs) == 0 {
		return fmt.Sprintf("Tidak ada CP master untuk mata pelajaran %q fase %s. Jangan mengarang CP — beri tahu guru bahwa CP master belum tersedia dan minta konfirmasi mata pelajaran/fase.", subject, phase)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "CP master resmi (Kemendikbud) untuk %q fase %s. Gunakan CP dan elemen berikut PERSIS untuk menyusun kisi-kisi; jangan mengarang.\n", subject, phase)
	for i, ref := range refs {
		if i >= cpLookupMaxDetailedRefs {
			fmt.Fprintf(&b, "\n(+%d referensi lain tidak ditampilkan; persempit nama mata pelajaran bila perlu.)\n", len(refs)-cpLookupMaxDetailedRefs)
			break
		}
		full, err := r.reader.Load(ctx, ref.ID)
		if err != nil {
			full = ref
		}
		b.WriteString("\n---\n")
		fmt.Fprintf(&b, "Mata Pelajaran: %s (fase %s, jenjang %s)\n", full.SubjectName, full.Phase, full.LevelCode)
		if cp := strings.TrimSpace(full.GeneralCP); cp != "" {
			b.WriteString("Capaian Pembelajaran: " + cp + "\n")
		}
		if len(full.Elements) > 0 {
			b.WriteString("Elemen CP:\n")
			for _, el := range full.Elements {
				fmt.Fprintf(&b, "- %s: %s\n", el.Name, strings.TrimSpace(el.Content))
			}
		}
	}
	return strings.TrimSpace(b.String())
}
