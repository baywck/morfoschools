package chat

import (
	"context"
	"errors"
	"strings"

	"morfoschools/backend/internal/platform/airuntime"
)

var ErrCompressedContextTooLarge = errors.New("compressed context exceeds hard token cap")

func (a Agent) Compress(ctx context.Context, existingCompressed string, oldRows []airuntime.MessageRow) (string, error) {
	if len(oldRows) == 0 {
		return "", nil
	}
	budgets := a.budgets.normalized()
	messages := BuildCompressionMessages(existingCompressed, oldRows, budgets.CompressedTargetTokens, budgets.CompressedMaxTokens)
	resp, err := a.llm.Complete(ctx, messages, 0.1, budgets.CompressedMaxTokens)
	if err != nil {
		return "", err
	}
	content := strings.TrimSpace(resp.Content)
	if content == "" {
		return "", ErrCompressedContextTooLarge
	}
	if EstimateTokens(content) > budgets.CompressedMaxTokens {
		return "", ErrCompressedContextTooLarge
	}
	return content, nil
}
