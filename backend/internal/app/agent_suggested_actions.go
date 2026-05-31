package app

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var quotedAgentCommandRe = regexp.MustCompile("[\\\"“`]([^\\\"”`]{3,160})[\\\"”`]")
var structuredSuggestedActionsRe = regexp.MustCompile(`(?s)<suggested_actions>\s*(\{.*?\})\s*</suggested_actions>`)

func extractStructuredAgentSuggestedActions(content string) (string, []agentSuggestedAction) {
	match := structuredSuggestedActionsRe.FindStringSubmatch(content)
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
	out := []agentSuggestedAction{}
	seen := map[string]bool{}
	for _, action := range payload.Actions {
		command := sanitizeAgentSuggestedCommand(action.Message)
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
			label = labelForAgentSuggestedCommand(command)
		}
		out = append(out, agentSuggestedAction{ID: fmt.Sprintf("action-%d", len(out)+1), Label: label, Type: "send_message", Message: command})
		if len(out) >= 3 {
			break
		}
	}
	return cleaned, out
}

func extractAgentSuggestedActions(content string) []agentSuggestedAction {
	seen := map[string]bool{}
	out := []agentSuggestedAction{}
	add := func(command string) {
		command = sanitizeAgentSuggestedCommand(command)
		if command == "" {
			return
		}
		key := strings.ToLower(command)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, agentSuggestedAction{
			ID:      fmt.Sprintf("action-%d", len(out)+1),
			Label:   labelForAgentSuggestedCommand(command),
			Type:    "send_message",
			Message: command,
		})
	}

	for _, match := range quotedAgentCommandRe.FindAllStringSubmatch(content, -1) {
		if len(match) > 1 {
			add(match[1])
		}
		if len(out) >= 3 {
			break
		}
	}
	return out
}

func sanitizeAgentSuggestedCommand(command string) string {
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
	positions := extractBlueprintSlotPositions(command)
	if len(positions) > 5 {
		return ""
	}
	if strings.Contains(lower, "1-30") || strings.Contains(lower, "1 sampai 30") || strings.Contains(lower, "1–30") {
		return ""
	}
	return command
}

func labelForAgentSuggestedCommand(command string) string {
	positions := extractBlueprintSlotPositions(command)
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
