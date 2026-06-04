package orchestrator

func ProposalConfirmResult(result any) map[string]any {
	return map[string]any{"result": result}
}

func ProposalCancelResult() map[string]any {
	return map[string]any{"status": "cancelled"}
}
