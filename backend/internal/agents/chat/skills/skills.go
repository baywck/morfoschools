// Package skills holds the agent's skill library: named instruction modules,
// each an embedded markdown file with a small frontmatter header. Skills are
// loaded on demand (progressive disclosure) — only a skill's compact catalog
// entry is ever always-present; its body enters the model context solely when
// the model chooses to load it via the use_skill tool.
package skills

import (
	"embed"
	"fmt"
	"sort"
	"strings"
)

//go:embed *.md
var files embed.FS

// Skill is one instruction module.
type Skill struct {
	Name        string
	Description string
	WhenToUse   string
	Tools       []string // tools this skill unlocks (empty in phase 1)
	Body        string   // full instructions, returned when the skill is loaded
}

var (
	registry map[string]Skill
	ordered  []Skill
)

func init() {
	reg, list, err := load()
	if err != nil {
		// The files are embedded at build time, so a parse failure is a
		// programming error that must fail loudly rather than ship a broken
		// skill catalog.
		panic(fmt.Sprintf("skills: %v", err))
	}
	registry = reg
	ordered = list
}

// All returns every skill, ordered by name.
func All() []Skill {
	return append([]Skill(nil), ordered...)
}

// Get returns a skill body by name.
func Get(name string) (Skill, bool) {
	s, ok := registry[strings.TrimSpace(name)]
	return s, ok
}

func load() (map[string]Skill, []Skill, error) {
	entries, err := files.ReadDir(".")
	if err != nil {
		return nil, nil, err
	}
	reg := map[string]Skill{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		raw, err := files.ReadFile(entry.Name())
		if err != nil {
			return nil, nil, err
		}
		skill, err := parseSkill(string(raw))
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}
		if _, dup := reg[skill.Name]; dup {
			return nil, nil, fmt.Errorf("duplicate skill name %q", skill.Name)
		}
		reg[skill.Name] = skill
	}
	list := make([]Skill, 0, len(reg))
	for _, s := range reg {
		list = append(list, s)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return reg, list, nil
}

// parseSkill reads a `---` frontmatter header followed by the markdown body.
func parseSkill(raw string) (Skill, error) {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	rest, ok := strings.CutPrefix(raw, "---\n")
	if !ok {
		return Skill{}, fmt.Errorf("missing frontmatter opening '---'")
	}
	header, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return Skill{}, fmt.Errorf("missing frontmatter closing '---'")
	}
	skill := Skill{Body: strings.TrimSpace(body)}
	for _, line := range strings.Split(header, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return Skill{}, fmt.Errorf("invalid frontmatter line %q", line)
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch key {
		case "name":
			skill.Name = value
		case "description":
			skill.Description = value
		case "when_to_use":
			skill.WhenToUse = value
		case "tools":
			skill.Tools = parseList(value)
		}
	}
	if skill.Name == "" {
		return Skill{}, fmt.Errorf("frontmatter missing 'name'")
	}
	if skill.Description == "" {
		return Skill{}, fmt.Errorf("skill %q missing 'description'", skill.Name)
	}
	if skill.Body == "" {
		return Skill{}, fmt.Errorf("skill %q has empty body", skill.Name)
	}
	return skill, nil
}

// parseList parses an inline list like `[a, b]` (or empty `[]`).
func parseList(value string) []string {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "[")
	value = strings.TrimSuffix(value, "]")
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(value, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}
