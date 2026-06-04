package orchestrator

func ContextMessagesFromRuntimeMessages(messages []RecentMessageInput, maxChars int, truncate func(string, int) string) []ContextMessage {
	return ContextMessagesFromRecent(messages, maxChars, truncate)
}
