package orchestrator

func ContextBlueprintFromSource(source BlueprintContextSource) ContextBlueprint {
	bp := ContextBlueprint{
		ExistingSlotCount:      source.ExistingSlotCount,
		ByElement:              source.ByElement,
		ByCognitiveLevel:       source.ByCognitiveLevel,
		ByQuestionType:         source.ByQuestionType,
		RecentMaterials:        source.RecentMaterials,
		RecentIndicators:       source.RecentIndicators,
		PotentialDuplicateHint: source.PotentialDuplicateHint,
	}
	if bp.ByElement == nil {
		bp.ByElement = map[string]int{}
	}
	if bp.ByCognitiveLevel == nil {
		bp.ByCognitiveLevel = map[string]int{}
	}
	if bp.ByQuestionType == nil {
		bp.ByQuestionType = map[string]int{}
	}
	bp.Slots = append(bp.Slots, source.Slots...)
	return bp
}

func EmptyContextBlueprint() ContextBlueprint {
	return ContextBlueprint{ByElement: map[string]int{}, ByCognitiveLevel: map[string]int{}, ByQuestionType: map[string]int{}}
}

type BlueprintContextSource struct {
	ExistingSlotCount      int
	ByElement              map[string]int
	ByCognitiveLevel       map[string]int
	ByQuestionType         map[string]int
	Slots                  []ContextSlotSummary
	RecentMaterials        []string
	RecentIndicators       []string
	PotentialDuplicateHint []string
}
