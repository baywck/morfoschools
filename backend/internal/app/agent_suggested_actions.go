package app

import orchestrator "morfoschools/backend/internal/agents/orchestrator"

type agentSuggestedAction = orchestrator.SuggestedAction

func extractStructuredAgentSuggestedActions(content string) (string, []agentSuggestedAction) {
	return orchestrator.ExtractStructuredSuggestedActions(content)
}

func extractAgentSuggestedActions(content string) []agentSuggestedAction {
	return orchestrator.ExtractSuggestedActions(content)
}

func sanitizeAgentSuggestedCommand(command string) string {
	return orchestrator.SanitizeSuggestedCommand(command)
}

func labelForAgentSuggestedCommand(command string) string {
	return orchestrator.LabelForSuggestedCommand(command)
}
