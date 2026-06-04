package blueprint

import "fmt"

type EditProposalItem[T any] struct {
	Args    T
	Preview string
}

func BuildEditProposalItems[T any](items []SlotEdit, instruction string, mapItem func(SlotEdit, string) T, warnings func(string) []string) []EditProposalItem[T] {
	out := make([]EditProposalItem[T], 0, len(items))
	for _, item := range items {
		out = append(out, EditProposalItem[T]{Args: mapItem(item, instruction), Preview: fmt.Sprintf("Slot %d\n%s", item.Before.Position, RenderSlotEditPreview(item.Diff, warnings(item.SlotID)))})
	}
	return out
}
