package orchestrator

import (
	"strings"
	"testing"
)

func TestDiscussionPromptRequiresExistingSlotContextUse(t *testing.T) {
	prompt := BuildDiscussionSystemPrompt(DiscussionPromptInput{})
	for _, want := range []string{"AgentContextPack.blueprint.slots", "nomor/nomer/no slot", "Jangan pernah berkata 'saya tidak memiliki akses langsung'", "tampilkan dulu slot"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("expected prompt to contain %q, got: %s", want, prompt)
		}
	}
}
