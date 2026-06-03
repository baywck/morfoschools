package orchestrator

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	blueprint "morfoschools/backend/internal/agents/blueprint"
)

type SuggestedAction struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

var quotedCommandRe = regexp.MustCompile("[\\\"“`]([^\\\"”`]{3,160})[\\\"”`]")
var structuredActionsRe = regexp.MustCompile(`(?s)<suggested_actions>\s*(\{.*?\})\s*</suggested_actions>`)

func ExtractStructuredSuggestedActions(content string) (string, []SuggestedAction) {
	match := structuredActionsRe.FindStringSubmatch(content)
	if len(match) < 2 {
		return content, nil
	}
	cleaned := strings.TrimSpace(strings.Replace(content, match[0], "", 1))
	var payload struct {
		Actions []struct {
			Label   string `json:"label"`
			Message string `json:"message"`
		} `json:"actions"`
	}
	if err := json.Unmarshal([]byte(match[1]), &payload); err != nil {
		return cleaned, nil
	}
	out := []SuggestedAction{}
	seen := map[string]bool{}
	for _, action := range payload.Actions {
		command := SanitizeSuggestedCommand(action.Message)
		if command == "" {
			continue
		}
		key := strings.ToLower(command)
		if seen[key] {
			continue
		}
		seen[key] = true
		label := strings.TrimSpace(action.Label)
		if label == "" || len(label) > 64 {
			label = LabelForSuggestedCommand(command)
		}
		out = append(out, SuggestedAction{ID: fmt.Sprintf("action-%d", len(out)+1), Label: label, Type: "send_message", Message: command})
		if len(out) >= 3 {
			break
		}
	}
	return cleaned, out
}

type SuggestedActionSource struct {
	ID      string
	Label   string
	Type    string
	Message string
}

func SuggestedActionsFromSource(actions []SuggestedActionSource) []SuggestedAction {
	out := make([]SuggestedAction, 0, len(actions))
	for _, action := range actions {
		out = append(out, SuggestedAction{ID: action.ID, Label: action.Label, Type: action.Type, Message: action.Message})
	}
	return out
}

func ExtractSuggestedActions(content string) []SuggestedAction {
	seen := map[string]bool{}
	out := []SuggestedAction{}
	add := func(command string) {
		command = SanitizeSuggestedCommand(command)
		if command == "" {
			return
		}
		key := strings.ToLower(command)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, SuggestedAction{ID: fmt.Sprintf("action-%d", len(out)+1), Label: LabelForSuggestedCommand(command), Type: "send_message", Message: command})
	}
	for _, match := range quotedCommandRe.FindAllStringSubmatch(content, -1) {
		if len(match) > 1 {
			add(match[1])
		}
		if len(out) >= 3 {
			break
		}
	}
	return out
}

func SanitizeSuggestedCommand(command string) string {
	command = strings.TrimSpace(strings.Trim(command, "`\"'“”"))
	if len(command) < 3 || len(command) > 160 {
		return ""
	}
	lower := strings.ToLower(command)
	if lower == "simpan" || lower == "konfirmasi" || lower == "ya" || lower == "iya" || lower == "ok" || lower == "oke" {
		return ""
	}
	allowed := []string{"ajukan", "buatkan", "buat", "edit", "ubah", "perbaiki", "revisi", "lanjutkan", "audit"}
	ok := false
	for _, prefix := range allowed {
		if strings.HasPrefix(lower, prefix+" ") || lower == prefix {
			ok = true
			break
		}
	}
	if !ok {
		return ""
	}
	if len(blueprint.ExtractSlotPositions(command)) > 5 {
		return ""
	}
	return command
}

func LabelForSuggestedCommand(command string) string {
	positions := blueprint.ExtractSlotPositions(command)
	if len(positions) == 1 {
		return fmt.Sprintf("Jalankan untuk slot %d", positions[0])
	}
	if len(positions) > 1 {
		return fmt.Sprintf("Jalankan untuk %d slot", len(positions))
	}
	if len(command) > 56 {
		return strings.TrimSpace(command[:53]) + "..."
	}
	return command
}
