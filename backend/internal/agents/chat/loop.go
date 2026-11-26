package chat

import "context"

// maxToolRounds bounds how many tool-execution rounds a single user turn may run
// before we force a final, tool-free answer. This guards against a model that
// keeps calling tools without ever answering. Sized for the largest realistic
// turn — a program scaffold with 3 new courses and 2 new exams: use_skill(program)
// + create_program + create_program_sections + use_skill(course) + 3×(create_course
// + create_course_modules + create_course_lessons) + use_skill(kisi-kisi) +
// 2×create_exam + add_program_items = 17 rounds — plus headroom for validation
// rejects and find_* disambiguation.
const maxToolRounds = 20

// toolBudgetExhaustedNotice is injected before the forced tool-free final round
// so the model reports partial progress honestly instead of claiming completion.
const toolBudgetExhaustedNotice = "Batas panggilan tool untuk giliran ini habis. JANGAN mengklaim semuanya selesai. Laporkan dengan jujur: apa yang SUDAH tersimpan, apa yang BELUM, dan minta pengguna mengetik 'lanjutkan' untuk meneruskan sisanya."

// RunTurn drives one user turn to completion: it builds the prompt, streams the
// model's response, and — whenever the model decides to call tools — executes
// them and feeds the results back, looping until the model produces a final
// answer. The backend makes no semantic decisions here; the model alone chooses
// whether and which tools to call.
//
// Content and reasoning deltas are forwarded via onDelta/onReasoning as they
// arrive. A tool-deciding round normally streams no content, so the user only
// sees the final answer stream.
func RunTurn(ctx context.Context, llm StreamingLLM, registry ToolRegistry, req Request, temperature float64, maxTokens int, onDelta func(string) error, onReasoning func(string) error) (LLMResponse, error) {
	if registry == nil {
		registry = noopRegistry{}
	}
	messages := BuildMessages(req)
	tools := registry.Specs(req)

	for round := 0; round < maxToolRounds; round++ {
		resp, err := llm.StreamWithTools(ctx, messages, tools, temperature, maxTokens, onDelta, onReasoning)
		if err != nil {
			return LLMResponse{}, err
		}
		if len(resp.ToolCalls) == 0 {
			return resp, nil
		}
		messages = append(messages, Message{
			Role:      "assistant",
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
		})
		// Deliberately sequential, in the model's emission order: calls within
		// one round may depend on server-side session state set by an earlier
		// call in the same round (e.g. find_exams establishes the target exam
		// that create_blueprint_slots then resolves). Parallelizing would race
		// that ordering for a negligible win — tool bodies are ~ms of DB work
		// vs. seconds per LLM round.
		for _, call := range resp.ToolCalls {
			result, execErr := registry.Execute(ctx, req, call)
			content := result.Content
			if execErr != nil {
				// Surface the failure to the model as the tool result so it can
				// recover (e.g. retry with a valid skill name) rather than
				// aborting the whole turn.
				content = "ERROR: " + execErr.Error()
			}
			messages = append(messages, Message{
				Role:       "tool",
				Content:    content,
				ToolCallID: call.ID,
			})
		}
	}

	// Tool budget exhausted — force a final answer with no tools available.
	messages = append(messages, Message{Role: "system", Content: toolBudgetExhaustedNotice})
	return llm.StreamWithTools(ctx, messages, nil, temperature, maxTokens, onDelta, onReasoning)
}
