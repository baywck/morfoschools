package chat

import (
	"os"
	"strconv"
	"strings"

	"morfoschools/backend/internal/platform/airuntime"
)

type Budgets struct {
	CompressionTriggerEstimatedTokens  int
	CompressionMinUncompressedMessages int
	CompressionMaxInputMessages        int
	CompressionTimeoutSeconds          int
	RecentRawTargetTokens              int
	RecentRawHardCapTokens             int
	RecentRawHardCapMessages           int
	CompressedTargetTokens             int
	CompressedMaxTokens                int
	ChatMaxOutputTokens                int
}

func DefaultBudgets() Budgets {
	return Budgets{
		CompressionTriggerEstimatedTokens:  36_000,
		CompressionMinUncompressedMessages: 30,
		CompressionMaxInputMessages:        240,
		CompressionTimeoutSeconds:          5,
		// Large blueprint drafts (30–50 slots) must survive follow-up turns such
		// as "simpan" and target-exam selection. A 6k cap dropped the draft
		// while retaining only newer short messages, making the model truthfully
		// report that no draft existed. Keep enough contiguous raw transcript for
		// one large authoring artifact plus its confirmation flow.
		RecentRawTargetTokens:    envInt("AI_CHAT_RECENT_TARGET_TOKENS", 20_000),
		RecentRawHardCapTokens:   envInt("AI_CHAT_RECENT_HARD_CAP_TOKENS", 24_000),
		RecentRawHardCapMessages: envInt("AI_CHAT_RECENT_HARD_CAP_MESSAGES", 40),
		CompressedTargetTokens:   4_000,
		CompressedMaxTokens:      8_000,
		ChatMaxOutputTokens:      envInt("AI_CHAT_MAX_OUTPUT_TOKENS", 0),
	}
}

func (b Budgets) normalized() Budgets {
	defaults := DefaultBudgets()
	if b.CompressionTriggerEstimatedTokens <= 0 {
		b.CompressionTriggerEstimatedTokens = defaults.CompressionTriggerEstimatedTokens
	}
	if b.CompressionMinUncompressedMessages <= 0 {
		b.CompressionMinUncompressedMessages = defaults.CompressionMinUncompressedMessages
	}
	if b.CompressionMaxInputMessages <= 0 {
		b.CompressionMaxInputMessages = defaults.CompressionMaxInputMessages
	}
	if b.CompressionTimeoutSeconds <= 0 {
		b.CompressionTimeoutSeconds = defaults.CompressionTimeoutSeconds
	}
	if b.RecentRawTargetTokens <= 0 {
		b.RecentRawTargetTokens = defaults.RecentRawTargetTokens
	}
	if b.RecentRawHardCapTokens <= 0 {
		b.RecentRawHardCapTokens = defaults.RecentRawHardCapTokens
	}
	if b.RecentRawHardCapMessages <= 0 {
		b.RecentRawHardCapMessages = defaults.RecentRawHardCapMessages
	}
	if b.CompressedTargetTokens <= 0 {
		b.CompressedTargetTokens = defaults.CompressedTargetTokens
	}
	if b.CompressedMaxTokens <= 0 {
		b.CompressedMaxTokens = defaults.CompressedMaxTokens
	}
	if b.ChatMaxOutputTokens <= 0 {
		b.ChatMaxOutputTokens = defaults.ChatMaxOutputTokens
	}
	return b
}

func envInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func EstimateTokens(text string) int {
	if text == "" {
		return 0
	}
	return (len(text) + 3) / 4
}

func EstimateMessageTokens(message Message) int {
	return EstimateTokens(message.Role) + EstimateTokens(message.Content) + 4
}

func EstimateMessagesTokens(messages []Message) int {
	total := 0
	for _, message := range messages {
		total += EstimateMessageTokens(message)
	}
	return total
}

func EstimateRowTokens(row airuntime.MessageRow) int {
	return EstimateTokens(row.Role) + EstimateTokens(row.Content) + 4
}

func TrimRowsByTokenAndMessageCap(rows []airuntime.MessageRow, maxTokens, maxMessages int) []airuntime.MessageRow {
	if len(rows) == 0 {
		return nil
	}
	if maxMessages <= 0 || maxMessages > len(rows) {
		maxMessages = len(rows)
	}
	selected := make([]airuntime.MessageRow, 0, maxMessages)
	tokens := 0
	for i := len(rows) - 1; i >= 0 && len(selected) < maxMessages; i-- {
		nextTokens := EstimateRowTokens(rows[i])
		if maxTokens > 0 && len(selected) > 0 && tokens+nextTokens > maxTokens {
			break
		}
		selected = append(selected, rows[i])
		tokens += nextTokens
	}
	for i, j := 0, len(selected)-1; i < j; i, j = i+1, j-1 {
		selected[i], selected[j] = selected[j], selected[i]
	}
	return selected
}

func SplitRowsForCompression(rows []airuntime.MessageRow, recentTargetTokens int) (oldRows []airuntime.MessageRow, recentRows []airuntime.MessageRow) {
	if len(rows) == 0 {
		return nil, nil
	}
	recent := TrimRowsByTokenAndMessageCap(rows, recentTargetTokens, len(rows))
	oldCount := len(rows) - len(recent)
	if oldCount <= 0 {
		return nil, recent
	}
	old := append([]airuntime.MessageRow(nil), rows[:oldCount]...)
	return old, recent
}

func RowsToMessages(rows []airuntime.MessageRow) []Message {
	messages := make([]Message, 0, len(rows))
	for _, row := range rows {
		messages = append(messages, Message{Role: row.Role, Content: row.Content})
	}
	return messages
}
