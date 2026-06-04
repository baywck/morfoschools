package orchestrator

import blueprint "morfoschools/backend/internal/agents/blueprint"

func BlueprintAuditFactsFromContext(facts ContextBlueprintAudit) blueprint.AuditFacts {
	return blueprint.AuditFacts{Source: facts.Source, TotalSlots: facts.TotalSlots, TopIssues: BlueprintIssuesFromContext(facts.TopIssues)}
}
