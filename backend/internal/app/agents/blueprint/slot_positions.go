package blueprint

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var slotListRe = regexp.MustCompile(`(?i)\b(?:slot|nomor|nomer|no\.?)\s+([\d\s,dan&\-–]+)`)

func ExtractSlotPositions(message string) []int {
	matches := slotListRe.FindAllStringSubmatch(message, -1)
	seen := map[int]bool{}
	positions := []int{}
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		for _, position := range parseSlotList(match[1]) {
			if position > 0 && !seen[position] {
				seen[position] = true
				positions = append(positions, position)
			}
		}
	}
	sort.Ints(positions)
	return positions
}

func CountMentionedSlots(message string) int {
	return len(ExtractSlotPositions(message))
}

func parseSlotList(raw string) []int {
	normalized := strings.ToLower(raw)
	normalized = strings.ReplaceAll(normalized, "dan", ",")
	normalized = strings.ReplaceAll(normalized, "&", ",")
	normalized = strings.ReplaceAll(normalized, "–", "-")
	parts := strings.Split(normalized, ",")
	positions := []int{}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "-") {
			bounds := strings.SplitN(part, "-", 2)
			start, errStart := strconv.Atoi(strings.TrimSpace(bounds[0]))
			end, errEnd := strconv.Atoi(strings.TrimSpace(bounds[1]))
			if errStart == nil && errEnd == nil && start > 0 && end >= start {
				for i := start; i <= end; i++ {
					positions = append(positions, i)
				}
			}
			continue
		}
		if n, err := strconv.Atoi(part); err == nil {
			positions = append(positions, n)
		}
	}
	return positions
}
