package blueprint

import "morfoschools/backend/internal/platform/ai"

func LLMResponseFromAI(resp *ai.Response) (LLMResponse, bool) {
	if resp == nil || len(resp.Choices) == 0 {
		return LLMResponse{}, false
	}
	return LLMResponse{Content: resp.Choices[0].Message.Content, Tokens: resp.Usage.TotalTokens}, true
}

func LLMJSONContentFromAI(resp *ai.Response) (string, bool) {
	if resp == nil || len(resp.Choices) == 0 {
		return "", false
	}
	return ai.ExtractJSONObjectContent(resp.Choices[0].Message.Content), true
}
