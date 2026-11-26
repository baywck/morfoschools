package chat

import "strings"

type Agent struct {
	llm     LLM
	budgets Budgets
}

func New(llm LLM) Agent {
	return Agent{llm: llm, budgets: DefaultBudgets()}
}

func NewWithBudgets(llm LLM, budgets Budgets) Agent {
	return Agent{llm: llm, budgets: budgets.normalized()}
}

func BuildMessages(req Request) []Message {
	// Order matters for provider prompt-prefix caching: the static parts
	// (persona, skill catalog) come first so the cacheable prefix is as long as
	// possible; the per-page active context is the first dynamic message.
	out := []Message{
		{Role: "system", Content: systemPrompt()},
	}
	if strings.TrimSpace(req.SkillCatalog) != "" {
		out = append(out, skillCatalogMessage(req.SkillCatalog))
	}
	out = append(out, activeContextMessage(req))
	if strings.TrimSpace(req.CompressedContext) != "" {
		out = append(out, compressedContextMessage(req.CompressedContext))
	}
	if len(req.RecentMessages) > 0 {
		out = append(out, recentTranscriptHeaderMessage())
	}
	for _, msg := range req.RecentMessages {
		role := normalizeRole(msg.Role)
		content := strings.TrimSpace(msg.Content)
		if role == "" || content == "" {
			continue
		}
		out = append(out, Message{Role: role, Content: content})
	}
	if len(req.RecentMessages) == 0 || !sameMessage(req.RecentMessages[len(req.RecentMessages)-1].Content, req.Message) {
		out = append(out, Message{Role: "user", Content: req.Message})
	}
	return out
}

func normalizeRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "user", "assistant", "system":
		return strings.ToLower(strings.TrimSpace(role))
	default:
		return ""
	}
}

func sameMessage(a, b string) bool {
	return strings.TrimSpace(a) == strings.TrimSpace(b)
}
