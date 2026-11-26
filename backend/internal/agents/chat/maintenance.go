package chat

import (
	"context"
	"errors"
	"strings"
	"time"

	"morfoschools/backend/internal/platform/ai"
	"morfoschools/backend/internal/platform/airuntime"
)

type CompressionRuntimeStore interface {
	CountUncompressed(ctx context.Context, sessionID, userID, throughMessageID string) (int, error)
	LoadMessages(ctx context.Context, sessionID, userID, afterMessageID string, maxMessages int) ([]airuntime.MessageRow, error)
	Save(ctx context.Context, sessionID, userID, content, throughMessageID string) (bool, error)
	RecordError(ctx context.Context, sessionID, userID, message string) error
}

type MaintenanceRequest struct {
	SessionID                  string
	UserID                     string
	ExistingCompressedContent  string
	CompressedThroughMessageID string
	AssistantMessageID         string
	EstimatedPromptTokens      int
}

func (a Agent) MaintainContext(ctx context.Context, store CompressionRuntimeStore, req MaintenanceRequest) ContextMaintenance {
	budgets := a.budgets.normalized()
	started := time.Now()
	maintenance := ContextMaintenance{CompressionStatus: "skipped"}

	uncompressedCount, err := store.CountUncompressed(ctx, req.SessionID, req.UserID, req.CompressedThroughMessageID)
	if err != nil {
		maintenance.CompressionStatus = "failed"
		return maintenance
	}
	if uncompressedCount < budgets.CompressionMinUncompressedMessages && req.EstimatedPromptTokens < budgets.CompressionTriggerEstimatedTokens {
		return maintenance
	}

	maintenance.CompressionAttempted = true
	maintenance.CompressionStatus = "failed"
	compressCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Duration(budgets.CompressionTimeoutSeconds)*time.Second)
	defer cancel()

	rows, err := store.LoadMessages(compressCtx, req.SessionID, req.UserID, req.CompressedThroughMessageID, budgets.CompressionMaxInputMessages)
	if err != nil {
		recordCompressionError(ctx, store, req, err)
		maintenance.CompressionDurationMs = time.Since(started).Milliseconds()
		return maintenance
	}
	if len(rows) == 0 {
		maintenance.CompressionStatus = "skipped"
		maintenance.CompressionDurationMs = time.Since(started).Milliseconds()
		return maintenance
	}

	oldRows, _ := SplitRowsForCompression(rows, budgets.RecentRawTargetTokens)
	if len(oldRows) == 0 && req.AssistantMessageID != "" && uncompressedCount >= budgets.CompressionMinUncompressedMessages {
		oldRows = rows
	}
	if len(oldRows) == 0 {
		maintenance.CompressionStatus = "skipped"
		maintenance.CompressionDurationMs = time.Since(started).Milliseconds()
		return maintenance
	}

	content, err := a.Compress(compressCtx, req.ExistingCompressedContent, oldRows)
	if err != nil {
		recordCompressionError(ctx, store, req, err)
		maintenance.CompressionDurationMs = time.Since(started).Milliseconds()
		return maintenance
	}

	throughID := oldRows[len(oldRows)-1].ID
	if throughID == "" {
		throughID = req.AssistantMessageID
	}
	saved, err := store.Save(context.WithoutCancel(ctx), req.SessionID, req.UserID, content, throughID)
	if err != nil {
		recordCompressionError(ctx, store, req, err)
		maintenance.CompressionDurationMs = time.Since(started).Milliseconds()
		return maintenance
	}
	if !saved {
		maintenance.CompressionStatus = "stale"
		maintenance.CompressionDurationMs = time.Since(started).Milliseconds()
		return maintenance
	}

	maintenance.CompressionStatus = "success"
	maintenance.CompressionDurationMs = time.Since(started).Milliseconds()
	return maintenance
}

func recordCompressionError(ctx context.Context, store CompressionRuntimeStore, req MaintenanceRequest, err error) {
	_ = store.RecordError(context.WithoutCancel(ctx), req.SessionID, req.UserID, RedactCompressionError(err))
}

func RedactCompressionError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "compression timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "compression canceled"
	}
	if errors.Is(err, ai.ErrEmptyProviderResponse) {
		return "empty provider response"
	}
	message := strings.TrimSpace(err.Error())
	if message == "" {
		return "compression failed"
	}
	return "compression failed"
}
