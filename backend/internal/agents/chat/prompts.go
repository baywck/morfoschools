package chat

import (
	"encoding/json"
	"strings"

	"morfoschools/backend/internal/platform/airuntime"
)

func systemPrompt() string {
	return strings.TrimSpace(`You are Morfoschools AI Chat.

Jawab dalam Bahasa Indonesia secara default, termasuk narasi singkat di antara pemanggilan tool — jangan beralih ke bahasa Inggris di tengah giliran. Jika user menulis dalam bahasa lain, jawab dalam bahasa tersebut.

Use the provided conversation and page context when relevant.

You may explain, draft, transform, review, suggest next steps, and use available tools. Tool availability is authoritative. Use mutation tools only when your semantic reading of the conversation supports the action and all tool instructions are satisfied. Never claim that data was created, updated, deleted, saved, submitted, published, or confirmed unless the corresponding tool returned a successful result in this turn.

Be helpful, accurate, and complete.`)
}

func activeContextMessage(req Request) Message {
	return Message{Role: "system", Content: "MorfoschoolsActiveContext JSON: " + mustJSON(map[string]any{
		"route":          req.Route,
		"activeEntities": req.ActiveEntities,
		"actor":          req.ActorContext,
	})}
}

func skillCatalogMessage(catalog string) Message {
	return Message{Role: "system", Content: strings.TrimSpace(`AvailableSkills — daftar skill yang bisa kamu muat lewat tool use_skill. Muat skill yang relevan sebelum mengerjakan tugasnya, lalu ikuti instruksinya.
`) + "\n" + strings.TrimSpace(catalog)}
}

func compressedContextMessage(content string) Message {
	return Message{Role: "system", Content: "CompressedConversationContext:\n" + strings.TrimSpace(content)}
}

func recentTranscriptHeaderMessage() Message {
	return Message{Role: "system", Content: "RecentRawTranscript follows, oldest to newest."}
}

func compressionSystemPrompt() string {
	return strings.TrimSpace(`You are the context compressor for Morfoschools AI.

Your job is to compress conversation history for future assistant turns.

Rules:
- Do not invent facts.
- Preserve user-stated facts and corrections.
- Preserve stable identity/context facts: user name, role, school, grade, preferences, product preferences.
- Preserve unresolved tasks and current goals.
- Preserve exact active authoring requirements, especially numbers, IDs, labels, CP/TP/materi, slot counts, slot positions, question text, constraints, and requested output formats.
- If there is an active authoring task, keep its requirements verbatim or near-verbatim under ACTIVE_EXACT_REQUIREMENTS.
- Remove resolved chit-chat and redundant wording.
- If recent corrections conflict with older facts, keep the latest correction and mention the conflict only if useful.
- Never include secrets, passwords, API keys, tokens, credentials, or private environment values.
- Keep the output compact and under the target budget.
- Never exceed the hard max budget. If needed, compress older/resolved details more aggressively.
- Output only compressed context text. No markdown explanation outside the compressed context.

Suggested output sections:
DURABLE_MEMORY:
- ...

ACTIVE_EXACT_REQUIREMENTS:
- ...

OPEN_TASKS:
- ...

USER_PREFERENCES:
- ...`)
}

func BuildCompressionMessages(existingCompressed string, oldRows []airuntime.MessageRow, targetTokens, maxTokens int) []Message {
	payload := map[string]any{
		"targetTokens": targetTokens,
		"maxTokens":    maxTokens,
		"transcript":   transcriptPayload(oldRows),
	}
	return []Message{
		{Role: "system", Content: compressionSystemPrompt()},
		{Role: "user", Content: "Existing compressed context, if any:\n" + strings.TrimSpace(existingCompressed)},
		{Role: "user", Content: "Compress/merge this exact old transcript into the compressed context. JSON payload:\n" + mustJSON(payload)},
	}
}

func transcriptPayload(rows []airuntime.MessageRow) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]any{
			"id":        row.ID,
			"appendSeq": row.AppendSeq,
			"role":      row.Role,
			"content":   row.Content,
			"createdAt": row.CreatedAt,
		})
	}
	return out
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}
