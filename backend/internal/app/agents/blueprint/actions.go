package blueprint

import (
	"encoding/json"
	"regexp"
	"strings"
)

const suggestedActionsTypeSendMessage = "send_message"

var structuredActionsRe = regexp.MustCompile(`(?is)<suggested_actions>\s*(\{.*?\})\s*</suggested_actions>`)

type structuredActionsEnvelope struct {
	Actions []SuggestedAction `json:"actions"`
}

func ExtractStructuredSuggestedActions(content string, policy Policy) (string, []SuggestedAction) {
	matches := structuredActionsRe.FindStringSubmatch(content)
	if len(matches) < 2 {
		return strings.TrimSpace(content), nil
	}
	clean := strings.TrimSpace(structuredActionsRe.ReplaceAllString(content, ""))
	var env structuredActionsEnvelope
	if err := json.Unmarshal([]byte(matches[1]), &env); err != nil {
		return clean, nil
	}
	actions := make([]SuggestedAction, 0, minInt(len(env.Actions), policy.MaxSuggestedActions))
	for i, action := range env.Actions {
		safe, ok := SanitizeSuggestedAction(action, i+1, policy)
		if ok {
			actions = append(actions, safe)
		}
		if len(actions) >= policy.MaxSuggestedActions {
			break
		}
	}
	return clean, actions
}

func SanitizeSuggestedAction(action SuggestedAction, index int, policy Policy) (SuggestedAction, bool) {
	message := strings.TrimSpace(action.Message)
	if message == "" || !isSafeChatCommand(message) {
		return SuggestedAction{}, false
	}
	if CountMentionedSlots(message) > policy.MaxProposalSlots {
		return SuggestedAction{}, false
	}
	label := strings.TrimSpace(action.Label)
	if label == "" {
		label = "Jalankan"
	}
	return SuggestedAction{ID: actionID(action.ID, index), Label: label, Type: suggestedActionsTypeSendMessage, Message: message}, true
}

func isSafeChatCommand(message string) bool {
	lower := strings.ToLower(strings.TrimSpace(message))
	allowedPrefixes := []string{"ajukan", "buatkan", "buat", "edit", "ubah", "perbaiki", "revisi", "lanjutkan", "audit", "periksa", "cek"}
	for _, prefix := range allowedPrefixes {
		if strings.HasPrefix(lower, prefix+" ") || lower == prefix {
			return true
		}
	}
	return false
}

func actionID(id string, index int) string {
	id = strings.TrimSpace(id)
	if id != "" {
		return id
	}
	return "action-" + intString(index)
}

func intString(n int) string {
	if n == 0 {
		return "0"
	}
	digits := []byte{}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
