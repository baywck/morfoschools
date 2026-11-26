package programs

// AI-agent mutation services for the program-builder chat agent. Contract
// (mirrors the *ByAI conventions): one transaction per call, an in-tx
// owner+draft re-check (AI path is owner-only — admins use the UI), and an
// in-tx audit_events row with actor_type='ai_agent'. Item IDs are resolved
// by the app tool layer from titles; they are never model-supplied.

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"morfoschools/backend/internal/platform/aiaudit"
)

var (
	// ErrProgramNotDraft: mutation targets a published/archived program.
	ErrProgramNotDraft = errors.New("program is not draft")
	// ErrProgramNotOwned: actor is not the program owner.
	ErrProgramNotOwned = errors.New("program is not owned by actor")
	// ErrItemInvalid: item reference failed in-tx validation (missing,
	// archived, or duplicate). Message carries the reason for the model.
	ErrItemInvalid = errors.New("program item reference invalid")
)

// requireOwnedDraftProgramTx locks the program row and verifies tenant,
// ownership, and draft status.
func requireOwnedDraftProgramTx(ctx context.Context, tx *sql.Tx, tenantID, actorID, programID string) error {
	var ownerID, status string
	err := tx.QueryRowContext(ctx,
		`SELECT owner_user_id, status FROM programs WHERE id = $1 AND tenant_id = $2 FOR UPDATE`,
		programID, tenantID).Scan(&ownerID, &status)
	if err != nil {
		return err
	}
	if ownerID != actorID {
		return ErrProgramNotOwned
	}
	if status != "draft" {
		return ErrProgramNotDraft
	}
	return nil
}

type AICreateProgramInput struct {
	TenantID    string
	ActorID     string
	Title       string
	Description string
	Kind        string
	GradeLevel  string
	Audit       aiaudit.Audit
}

func CreateProgramByAI(ctx context.Context, db *sql.DB, in AICreateProgramInput) (string, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var programID string
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO programs (tenant_id, title, description, kind, status, grade_level, created_by, owner_user_id)
		 VALUES ($1, $2, NULLIF($3,''), $4, 'draft', NULLIF($5,''), $6, $6) RETURNING id`,
		in.TenantID, strings.TrimSpace(in.Title), strings.TrimSpace(in.Description), in.Kind,
		strings.TrimSpace(in.GradeLevel), in.ActorID,
	).Scan(&programID); err != nil {
		return "", err
	}
	if err := aiaudit.Insert(ctx, tx, in.Audit, "programs.program.created_by_ai", "program", programID); err != nil {
		return "", err
	}
	return programID, tx.Commit()
}

type AISectionCreate struct {
	Title      string
	UnlockMode string
}

// CreateSectionsByAI appends sections in the given order.
func CreateSectionsByAI(ctx context.Context, db *sql.DB, tenantID, actorID, programID string, secs []AISectionCreate, audit aiaudit.Audit) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := requireOwnedDraftProgramTx(ctx, tx, tenantID, actorID, programID); err != nil {
		return 0, err
	}
	for _, s := range secs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO program_sections (tenant_id, program_id, title, unlock_mode, sort_order)
			SELECT $1, $2, $3, $4,
			       COALESCE((SELECT MAX(sort_order) + 1 FROM program_sections WHERE program_id = $2), 0)`,
			tenantID, programID, strings.TrimSpace(s.Title), s.UnlockMode); err != nil {
			return 0, err
		}
	}
	if err := aiaudit.Insert(ctx, tx, audit, "programs.sections.created_by_ai", "program", programID); err != nil {
		return 0, err
	}
	return len(secs), tx.Commit()
}

// DeleteSectionByAI removes one section and, by cascade, its items. The
// section id is re-checked against the program in-tx so a stale position
// resolved by the caller cannot delete a section of some other program, and
// the ownership/draft gate is applied here too rather than trusted from the
// tool layer.
func DeleteSectionByAI(ctx context.Context, db *sql.DB, tenantID, actorID, programID, sectionID string, audit aiaudit.Audit) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := requireOwnedDraftProgramTx(ctx, tx, tenantID, actorID, programID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx,
		`DELETE FROM program_sections WHERE id = $1 AND program_id = $2 AND tenant_id = $3`,
		sectionID, programID, tenantID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("section tidak ditemukan di program ini")
	}
	if err := aiaudit.Insert(ctx, tx, audit, "programs.section.deleted_by_ai", "program", programID); err != nil {
		return err
	}
	return tx.Commit()
}

type AIItemCreate struct {
	SectionID  string
	ItemType   string
	ItemID     string
	IsRequired bool
}

// AddItemsByAI appends resolved course/exam items. Re-validates every
// reference in-tx (exists in tenant, not archived, not duplicate) so a race
// between title resolution and insert cannot slip an invalid item in.
func AddItemsByAI(ctx context.Context, db *sql.DB, tenantID, actorID, programID string, items []AIItemCreate, audit aiaudit.Audit) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := requireOwnedDraftProgramTx(ctx, tx, tenantID, actorID, programID); err != nil {
		return 0, err
	}
	for _, it := range items {
		table := "courses"
		if it.ItemType == "exam" {
			table = "exams"
		}
		var status string
		if err := tx.QueryRowContext(ctx,
			"SELECT status FROM "+table+" WHERE id = $1 AND tenant_id = $2", it.ItemID, tenantID,
		).Scan(&status); err != nil {
			return 0, errors.Join(ErrItemInvalid, errors.New("item tidak ditemukan"))
		}
		if status == "archived" {
			return 0, errors.Join(ErrItemInvalid, errors.New("item sudah diarsipkan"))
		}
		var duplicate bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(
			SELECT 1 FROM program_items WHERE tenant_id = $1 AND program_id = $2 AND item_type = $3 AND item_id = $4)`,
			tenantID, programID, it.ItemType, it.ItemID).Scan(&duplicate); err != nil {
			return 0, err
		}
		if duplicate {
			return 0, errors.Join(ErrItemInvalid, errors.New("item sudah ada di program"))
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO program_items (tenant_id, program_id, section_id, item_type, item_id, is_required, sort_order)
			SELECT s.tenant_id, s.program_id, s.id, $4, $5::uuid, $6,
			       COALESCE((SELECT MAX(sort_order) + 1 FROM program_items WHERE section_id = s.id), 0)
			FROM program_sections s WHERE s.id = $1 AND s.tenant_id = $2 AND s.program_id = $3`,
			it.SectionID, tenantID, programID, it.ItemType, it.ItemID, it.IsRequired)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return 0, sql.ErrNoRows
		}
	}
	if err := aiaudit.Insert(ctx, tx, audit, "programs.items.created_by_ai", "program", programID); err != nil {
		return 0, err
	}
	return len(items), tx.Commit()
}
