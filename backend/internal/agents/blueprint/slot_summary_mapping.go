package blueprint

func SlotSummariesFromPayloads[T any](rows []T, mapRow func(T) SlotSummary) []SlotSummary {
	out := make([]SlotSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapRow(row))
	}
	return out
}
