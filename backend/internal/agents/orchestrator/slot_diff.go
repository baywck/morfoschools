package orchestrator

import blueprint "morfoschools/backend/internal/agents/blueprint"

type SlotPayloadComparableInput struct {
	CapaianPembelajaran *string
	ElemenCP            *string
	TujuanPembelajaran  *string
	MateriPokok         *string
	CognitiveLevel      *string
	Difficulty          *string
	IndikatorSoal       *string
	QuestionType        *string
}

type SlotEditDiff struct {
	Field  string `json:"field"`
	Label  string `json:"label"`
	Before string `json:"before"`
	After  string `json:"after"`
}

func BuildSlotEditDiff(before, after SlotPayloadComparableInput) []SlotEditDiff {
	diff := blueprint.BuildSlotEditDiff(slotPayloadComparable(before), slotPayloadComparable(after))
	out := make([]SlotEditDiff, 0, len(diff))
	for _, item := range diff {
		out = append(out, SlotEditDiff{Field: item.Field, Label: item.Label, Before: item.Before, After: item.After})
	}
	return out
}

func slotPayloadComparable(p SlotPayloadComparableInput) blueprint.SlotEditComparable {
	return blueprint.SlotEditComparable{
		CapaianPembelajaran: StringPtrValue(p.CapaianPembelajaran),
		ElemenCP:            StringPtrValue(p.ElemenCP),
		TujuanPembelajaran:  StringPtrValue(p.TujuanPembelajaran),
		MateriPokok:         StringPtrValue(p.MateriPokok),
		CognitiveLevel:      StringPtrValue(p.CognitiveLevel),
		Difficulty:          StringPtrValue(p.Difficulty),
		IndikatorSoal:       StringPtrValue(p.IndikatorSoal),
		QuestionType:        StringPtrValue(p.QuestionType),
	}
}
