package blueprint

import "strings"

func BuildEditProposalPreview(previews []string) string {
	return strings.Join(previews, "\n\n---\n\n")
}

func EditProposalWorkflow(itemCount int, singleWorkflow, multiWorkflow string) string {
	if itemCount == 1 {
		return singleWorkflow
	}
	return multiWorkflow
}
