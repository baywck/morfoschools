package exams

import (
	"context"
	"database/sql"
	"strings"
)

func LoadExamTitle(ctx context.Context, db Queryer, tenantID, examID, fallback string) string {
	title := fallback
	_ = db.QueryRowContext(ctx, `SELECT title FROM exams WHERE id=$1 AND tenant_id=$2`, strings.TrimSpace(examID), tenantID).Scan(&title)
	return title
}

func NextSectionSortOrder(ctx context.Context, db Queryer, tenantID, examID string) (int, error) {
	sortOrder := 0
	err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_order), -1) + 1 FROM exam_sections WHERE exam_id=$1 AND tenant_id=$2`, examID, tenantID).Scan(&sortOrder)
	if err != nil && err != sql.ErrNoRows {
		return 0, err
	}
	return sortOrder, nil
}

func CreateAgentExamSection(ctx context.Context, db Queryer, tenantID, examID, title, description string, sortOrder int) (string, error) {
	var id string
	err := db.QueryRowContext(ctx, `
		INSERT INTO exam_sections (tenant_id, exam_id, title, description, sort_order)
		VALUES ($1, $2, $3, NULLIF($4,''), $5)
		RETURNING id::text`, tenantID, examID, strings.TrimSpace(title), strings.TrimSpace(description), sortOrder).Scan(&id)
	return id, err
}
