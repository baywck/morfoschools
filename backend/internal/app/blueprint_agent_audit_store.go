package app

import (
	"context"
	"strings"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

func isBlueprintAuditRequest(messages ...string) bool {
	for _, message := range messages {
		lower := strings.ToLower(message)
		if strings.Contains(lower, "audit") || strings.Contains(lower, "cek") || strings.Contains(lower, "periksa") || strings.Contains(lower, "validasi") || strings.Contains(lower, "pastikan") {
			if strings.Contains(lower, "kisi") || strings.Contains(lower, "blueprint") || strings.Contains(lower, "slot") || strings.Contains(lower, "parameter") {
				return true
			}
		}
	}
	return false
}

func (a *App) auditAgentBlueprintSlots(ctx context.Context, tenantID, examID string) agentContextBlueprintAudit {
	audit := agentContextBlueprintAudit{Source: "db", TopIssues: []agentContextBlueprintIssue{}}
	if a.db == nil || strings.TrimSpace(examID) == "" {
		return audit
	}
	validElements := map[string]bool{}
	if ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID); err == nil {
		for _, el := range ctxResp.Elements {
			name := strings.TrimSpace(strings.ToLower(el.Name))
			if name != "" {
				validElements[name] = true
			}
		}
	}
	loaded := blueprintsmodule.AuditAgentBlueprintSlots(ctx, a.db, tenantID, examID, validElements)
	audit.TotalSlots = loaded.TotalSlots
	for _, issue := range loaded.TopIssues {
		audit.TopIssues = append(audit.TopIssues, agentContextBlueprintIssue{
			Severity:  issue.Severity,
			Code:      issue.Code,
			Field:     issue.Field,
			Positions: issue.Positions,
			Message:   issue.Message,
		})
	}
	return audit
}
