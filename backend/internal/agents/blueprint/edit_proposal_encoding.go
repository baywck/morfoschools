package blueprint

func SplitEditProposalArgs[T any](items []EditProposalItem[T]) ([]T, []string) {
	args := make([]T, 0, len(items))
	previews := make([]string, 0, len(items))
	for _, item := range items {
		args = append(args, item.Args)
		previews = append(previews, item.Preview)
	}
	return args, previews
}

func EditProposalWorkflowFromCount(itemCount int) string {
	return EditProposalWorkflow(itemCount, "edit_blueprint_slot", "edit_blueprint_slots")
}
