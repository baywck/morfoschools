package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"morfoschools/backend/internal/agents/chat/skills"
)

const useSkillToolName = "use_skill"

// SkillRegistry is the phase-1 ToolRegistry. It advertises a single tool,
// use_skill, and returns a skill's full instructions when the model chooses to
// load one (progressive disclosure). It holds no DB/HTTP dependencies, so it is
// safe to share and trivial to unit-test. Phase 2 composes it with additional
// mutation tools.
type SkillRegistry struct {
	catalog []skills.Skill
}

func NewSkillRegistry() SkillRegistry {
	return SkillRegistry{catalog: skills.All()}
}

func (r SkillRegistry) Specs(Request) []ToolSpec {
	if len(r.catalog) == 0 {
		return nil
	}
	names := make([]string, 0, len(r.catalog))
	for _, s := range r.catalog {
		names = append(names, s.Name)
	}
	return []ToolSpec{{
		Name:        useSkillToolName,
		Description: "Muat instruksi lengkap sebuah skill sebelum mengerjakan tugas khusus (mis. menyusun kisi-kisi). Panggil ini lebih dulu bila tugas cocok dengan salah satu skill pada katalog, lalu ikuti instruksinya.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"skill_name": map[string]any{
					"type":        "string",
					"description": "Nama skill yang akan dimuat (harus salah satu dari katalog).",
					"enum":        names,
				},
			},
			"required":             []string{"skill_name"},
			"additionalProperties": false,
		},
	}}
}

func (r SkillRegistry) Execute(_ context.Context, _ Request, call ToolCall) (ToolResult, error) {
	if call.Name != useSkillToolName {
		return ToolResult{}, fmt.Errorf("unknown tool %q", call.Name)
	}
	var args struct {
		SkillName string `json:"skill_name"`
	}
	if err := json.Unmarshal([]byte(argsOrEmptyObject(call.Arguments)), &args); err != nil {
		return ToolResult{}, fmt.Errorf("argumen use_skill tidak valid: %w", err)
	}
	skill, ok := skills.Get(args.SkillName)
	if !ok {
		return ToolResult{}, fmt.Errorf("skill %q tidak ditemukan", args.SkillName)
	}
	return ToolResult{ToolCallID: call.ID, Content: skill.Body}, nil
}

// Catalog returns the always-on skill catalog injected into the system prompt:
// names + descriptions + when-to-use only, never the bodies.
func (r SkillRegistry) Catalog() string {
	if len(r.catalog) == 0 {
		return ""
	}
	var b strings.Builder
	for _, s := range r.catalog {
		b.WriteString("- ")
		b.WriteString(s.Name)
		b.WriteString(": ")
		b.WriteString(s.Description)
		if s.WhenToUse != "" {
			b.WriteString(" (gunakan bila: ")
			b.WriteString(s.WhenToUse)
			b.WriteString(")")
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func argsOrEmptyObject(arguments string) string {
	if strings.TrimSpace(arguments) == "" {
		return "{}"
	}
	return arguments
}
