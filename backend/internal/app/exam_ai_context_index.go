package app

import (
	"context"
	"database/sql"

	examsmodule "morfoschools/backend/internal/modules/exams"
)

type examAIContextIndex struct {
	TenantID    string         `json:"-"`
	ExamID      string         `json:"-"`
	ContentHash string         `json:"contentHash"`
	Summary     map[string]any `json:"summary"`
	Stale       bool           `json:"stale"`
}

func markStimulusParentExamStale(ctx context.Context, db *sql.DB, tenantID, stimulusID string) {
	examsmodule.MarkStimulusParentExamAIContextStale(ctx, db, tenantID, stimulusID)
}

func markExamAIContextStaleDB(ctx context.Context, db *sql.DB, tenantID, examID string) {
	examsmodule.MarkExamAIContextStale(ctx, db, tenantID, examID)
}

func markExamAIContextStale(ctx context.Context, tx *sql.Tx, tenantID, examID string) {
	examsmodule.MarkExamAIContextStale(ctx, tx, tenantID, examID)
}

func loadOrRebuildExamAIContextIndex(ctx context.Context, db *sql.DB, tenantID, examID string) (examAIContextIndex, error) {
	idx, err := examsmodule.LoadOrRebuildExamAIContextIndex(ctx, db, tenantID, examID)
	return fromModuleExamAIContextIndex(idx), err
}

func rebuildExamAIContextIndex(ctx context.Context, db *sql.DB, tenantID, examID, contentHash string) (examAIContextIndex, error) {
	idx, err := examsmodule.RebuildExamAIContextIndex(ctx, db, tenantID, examID, contentHash)
	return fromModuleExamAIContextIndex(idx), err
}

func computeExamAIContextHash(ctx context.Context, db *sql.DB, tenantID, examID string) (string, error) {
	return examsmodule.ComputeExamAIContextHash(ctx, db, tenantID, examID)
}

func fromModuleExamAIContextIndex(idx examsmodule.AIContextIndex) examAIContextIndex {
	return examAIContextIndex{
		TenantID:    idx.TenantID,
		ExamID:      idx.ExamID,
		ContentHash: idx.ContentHash,
		Summary:     idx.Summary,
		Stale:       idx.Stale,
	}
}
