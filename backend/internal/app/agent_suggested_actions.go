package app

import (
	"fmt"
	"regexp"
	"strings"
)

var quotedAgentCommandRe = regexp.MustCompile("[\\\"“`]([^\\\"”`]{3,160})[\\\"”`]")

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
