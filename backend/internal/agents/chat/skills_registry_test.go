package chat

import (
	"context"
	"strings"
	"testing"
)

func TestSkillRegistryAdvertisesUseSkillWithEnum(t *testing.T) {
	specs := NewSkillRegistry().Specs(Request{})
	if len(specs) != 1 || specs[0].Name != useSkillToolName {
		t.Fatalf("expected a single use_skill tool, got %#v", specs)
	}
	params, ok := specs[0].Parameters.(map[string]any)
	if !ok {
		t.Fatalf("expected object parameters, got %T", specs[0].Parameters)
	}
	props, _ := params["properties"].(map[string]any)
	skillName, _ := props["skill_name"].(map[string]any)
	enum, _ := skillName["enum"].([]string)
	if !containsString(enum, "kisi-kisi") {
		t.Fatalf("expected kisi-kisi in skill enum, got %#v", enum)
	}
}

func TestSkillRegistryExecuteReturnsBody(t *testing.T) {
	res, err := NewSkillRegistry().Execute(context.Background(), Request{}, ToolCall{
		ID:        "call_1",
		Name:      useSkillToolName,
		Arguments: `{"skill_name":"kisi-kisi"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.ToolCallID != "call_1" {
		t.Fatalf("expected tool call id echoed, got %q", res.ToolCallID)
	}
	if !strings.Contains(res.Content, "Capaian Pembelajaran") {
		t.Fatalf("expected kisi-kisi body, got: %q", res.Content)
	}
}

func TestSkillRegistryExecuteUnknownSkillErrors(t *testing.T) {
	_, err := NewSkillRegistry().Execute(context.Background(), Request{}, ToolCall{
		Name:      useSkillToolName,
		Arguments: `{"skill_name":"tidak-ada"}`,
	})
	if err == nil {
		t.Fatal("expected error for unknown skill")
	}
}

func TestSkillCatalogListsNamesNotBodies(t *testing.T) {
	catalog := NewSkillRegistry().Catalog()
	if !strings.Contains(catalog, "kisi-kisi") {
		t.Fatalf("catalog missing kisi-kisi name: %q", catalog)
	}
	// The catalog must stay compact — never inline the full skill body.
	if strings.Contains(catalog, "Capaian Pembelajaran") {
		t.Fatalf("catalog must not inline the skill body: %q", catalog)
	}
}

func TestBuildMessagesInjectsSkillCatalogWhenProvided(t *testing.T) {
	catalog := NewSkillRegistry().Catalog()
	messages := BuildMessages(Request{Message: "halo", SkillCatalog: catalog})
	joined := joinMessages(messages)
	if !strings.Contains(joined, "AvailableSkills") || !strings.Contains(joined, "kisi-kisi") {
		t.Fatalf("expected skill catalog injected, got:\n%s", joined)
	}
	// Still must not inline the body — progressive disclosure.
	if strings.Contains(joined, "Capaian Pembelajaran") {
		t.Fatalf("BuildMessages must not inline skill body:\n%s", joined)
	}
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
