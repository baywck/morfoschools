package chat

import (
	"context"
	"strings"
	"testing"

	"morfoschools/backend/internal/platform/airuntime"
)

type recordingLLM struct {
	called    bool
	messages  []Message
	maxTokens int
	content   string
}

func (l *recordingLLM) Complete(_ context.Context, messages []Message, _ float64, maxTokens int) (LLMResponse, error) {
	l.called = true
	l.messages = messages
	l.maxTokens = maxTokens
	content := l.content
	if content == "" {
		content = "ok"
	}
	return LLMResponse{Content: content}, nil
}

func TestBuildMessagesIncludesRecentConversationBeforeCurrentUser(t *testing.T) {
	req := Request{
		TenantID:  "tenant-1",
		SessionID: "session-1",
		Message:   "oke lakukan",
		RecentMessages: []Message{
			{Role: "user", Content: "kamu analisa mana yang lebih baik dirubah jadi pilihan ganda"},
			{Role: "assistant", Content: "Rekomendasi: posisi 2, 5, 7, 15, dan 17."},
		},
	}

	messages := BuildMessages(req)
	if len(messages) != 6 {
		t.Fatalf("expected 6 messages, got %d: %#v", len(messages), messages)
	}
	if messages[3].Role != "user" || messages[3].Content == "" {
		t.Fatalf("expected previous user message at index 3, got %#v", messages[3])
	}
	if messages[4].Role != "assistant" || messages[4].Content == "" {
		t.Fatalf("expected previous assistant message at index 4, got %#v", messages[4])
	}
	if messages[5].Role != "user" || messages[5].Content != "oke lakukan" {
		t.Fatalf("expected current user message at index 5, got %#v", messages[5])
	}
}

func TestBuildMessagesDoesNotDuplicateCurrentUserIfAlreadyRecent(t *testing.T) {
	req := Request{
		Message: "test",
		RecentMessages: []Message{
			{Role: "user", Content: "test"},
		},
	}

	messages := BuildMessages(req)
	userCount := 0
	for _, msg := range messages {
		if msg.Role == "user" {
			userCount++
		}
	}
	if userCount != 1 {
		t.Fatalf("expected one user message, got %d", userCount)
	}
}

func TestBuildMessagesIncludesCompressedContextBeforeRecentTranscript(t *testing.T) {
	messages := BuildMessages(Request{
		Message:           "siapa namaku?",
		CompressedContext: "DURABLE_MEMORY:\n- User name: Bayu.",
		RecentMessages: []Message{
			{Role: "assistant", Content: "Baik."},
		},
	})
	joined := joinMessages(messages)
	compressedIndex := strings.Index(joined, "CompressedConversationContext")
	recentIndex := strings.Index(joined, "RecentRawTranscript")
	if compressedIndex < 0 || recentIndex < 0 || compressedIndex > recentIndex {
		t.Fatalf("compressed context must appear before recent raw transcript, got:\n%s", joined)
	}
}

func TestBuildMessagesDoesNotInjectExamSpecificToolOrQualityPrompts(t *testing.T) {
	messages := BuildMessages(Request{
		Message: "buat kisi-kisi",
		Route:   "/app/exams/exam-1",
		ActiveEntities: map[string]string{
			"examId": "exam-1",
		},
	})
	joined := joinMessages(messages)
	for _, unwanted := range []string{"MandatoryExamPageAuthoringQualityGuard", "VerifiedExamPageContext JSON", "ReadOnlyToolResults", "KisiKisiCreateSkill"} {
		if strings.Contains(joined, unwanted) {
			t.Fatalf("clean chatbot prompt should not include %q:\n%s", unwanted, joined)
		}
	}
}

func TestBuildMessagesIncludesAuthenticatedActorContext(t *testing.T) {
	messages := BuildMessages(Request{
		TenantID: "tenant-1",
		UserID:   "user-1",
		Message:  "saya siapa?",
		ActorContext: map[string]any{
			"displayName": "Guru Demo",
			"roles":       []string{"teacher"},
			"teacher": map[string]any{
				"subjects": []map[string]string{{"name": "Matematika"}},
			},
		},
	})
	joined := joinMessages(messages)
	if !strings.Contains(joined, "MorfoschoolsActiveContext") {
		t.Fatalf("active context missing:\n%s", joined)
	}
	if !strings.Contains(joined, "Guru Demo") || !strings.Contains(joined, "teacher") || !strings.Contains(joined, "Matematika") {
		t.Fatalf("actor context missing identity/role/subject:\n%s", joined)
	}
}

func TestRecentTranscriptRetainsLargeBlueprintDraftAndFollowUp(t *testing.T) {
	draft := airuntime.MessageRow{ID: "draft", Role: "assistant", Content: strings.Repeat("slot content ", 5000), AppendSeq: 2}
	rows := []airuntime.MessageRow{
		{ID: "request", Role: "user", Content: "buatkan 50 kisi-kisi", AppendSeq: 1},
		draft,
		{ID: "save", Role: "user", Content: "simpan", AppendSeq: 3},
		{ID: "target", Role: "assistant", Content: "target dibuat", AppendSeq: 4},
		{ID: "save-again", Role: "user", Content: "simpan draft di atas", AppendSeq: 5},
	}
	budgets := DefaultBudgets()
	got := TrimRowsByTokenAndMessageCap(rows, budgets.RecentRawHardCapTokens, budgets.RecentRawHardCapMessages)
	foundDraft := false
	for _, row := range got {
		if row.ID == "draft" {
			foundDraft = true
			break
		}
	}
	if !foundDraft {
		t.Fatalf("large active draft dropped from follow-up context; retained IDs: %#v", got)
	}
}

func TestDefaultBudgetsRetainLargeBlueprintDraftForFollowUp(t *testing.T) {
	budgets := DefaultBudgets()
	if budgets.RecentRawHardCapTokens < 24_000 {
		t.Fatalf("recent raw hard cap must retain a 30–50 slot draft, got %d", budgets.RecentRawHardCapTokens)
	}
	if budgets.RecentRawTargetTokens < 20_000 {
		t.Fatalf("recent raw target must preserve large active authoring context, got %d", budgets.RecentRawTargetTokens)
	}
}

func TestSplitRowsForCompressionPreservesNewestRowsRaw(t *testing.T) {
	rows := []airuntime.MessageRow{
		{ID: "1", Role: "user", Content: strings.Repeat("a", 40), AppendSeq: 1},
		{ID: "2", Role: "assistant", Content: strings.Repeat("b", 40), AppendSeq: 2},
		{ID: "3", Role: "user", Content: "short", AppendSeq: 3},
	}
	oldRows, recentRows := SplitRowsForCompression(rows, 20)
	if len(oldRows) == 0 {
		t.Fatalf("expected at least one old row")
	}
	if len(recentRows) == 0 || recentRows[len(recentRows)-1].ID != "3" {
		t.Fatalf("expected newest row in recent raw, got %#v", recentRows)
	}
}

func TestCompressSendsOldTranscriptAndExistingContext(t *testing.T) {
	llm := &recordingLLM{content: "DURABLE_MEMORY:\n- User name: Bayu."}
	agent := NewWithBudgets(llm, Budgets{CompressedMaxTokens: 100, CompressedTargetTokens: 50})
	compressed, err := agent.Compress(context.Background(), "OLD MEMORY", []airuntime.MessageRow{{ID: "m1", Role: "user", Content: "namaku Bayu", AppendSeq: 1}})
	if err != nil {
		t.Fatalf("Compress returned error: %v", err)
	}
	if !strings.Contains(compressed, "Bayu") {
		t.Fatalf("unexpected compressed output: %q", compressed)
	}
	joined := joinMessages(llm.messages)
	if !strings.Contains(joined, "OLD MEMORY") || !strings.Contains(joined, "namaku Bayu") {
		t.Fatalf("compressor prompt missing context/transcript:\n%s", joined)
	}
	if llm.maxTokens != 100 {
		t.Fatalf("expected maxTokens 100, got %d", llm.maxTokens)
	}
}

func joinMessages(messages []Message) string {
	var b strings.Builder
	for _, message := range messages {
		b.WriteString(message.Role)
		b.WriteString(": ")
		b.WriteString(message.Content)
		b.WriteString("\n")
	}
	return b.String()
}

func TestBuildMessagesPutsStaticCatalogBeforeDynamicActiveContext(t *testing.T) {
	messages := BuildMessages(Request{Message: "halo", Route: "/app/x", SkillCatalog: "- kisi-kisi: contoh"})
	joined := joinMessages(messages)
	catalogIdx := strings.Index(joined, "AvailableSkills")
	activeIdx := strings.Index(joined, "MorfoschoolsActiveContext")
	if catalogIdx < 0 || activeIdx < 0 || catalogIdx > activeIdx {
		t.Fatalf("static skill catalog must precede dynamic active context for prefix caching:\n%s", joined)
	}
}
