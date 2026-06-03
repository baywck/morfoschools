package app

import (
	"context"
	"strings"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

func (a *App) auditAgentBlueprintSlots(ctx context.Context, tenantID, examID string) orchestrator.ContextBlueprintAudit {
	audit := orchestrator.ContextBlueprintAudit{Source: "db", TopIssues: []orchestrator.ContextBlueprintIssue{}}
	if !orchestrator.HasExamContextStore(examID, a.db != nil) {
		return audit
	}
	validElements := map[string]bool{}
	if ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID); err == nil {
		for _, el := range ctxResp.Elements {
			name := orchestrator.NormalizeLookupKey(el.Name)
			if name != "" {
				validElements[name] = true
			}
		}
	}
	loaded := blueprintsmodule.AuditAgentBlueprintSlots(ctx, a.db, tenantID, examID, validElements)
	audit.TotalSlots = loaded.TotalSlots
	for _, issue := range loaded.TopIssues {
		audit.TopIssues = append(audit.TopIssues, orchestrator.ContextBlueprintIssueFromSource(orchestrator.BlueprintAuditIssueSource{
			Severity: issue.Severity, Code: issue.Code, Field: issue.Field, Positions: issue.Positions, Message: issue.Message,
		}))
	}
	return audit
}
