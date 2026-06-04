package blueprint

func TextCompletionOptions() (temperature float64, maxTokens int, extra map[string]any) {
	return 0.35, 12000, nil
}

func JSONCompletionOptions() (temperature float64, maxTokens int, extra map[string]any) {
	return 0.25, 12000, map[string]any{"type": "json_object"}
}
