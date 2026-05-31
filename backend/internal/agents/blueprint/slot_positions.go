package blueprint

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const MaxParsedSlotPositions = 5

var slotListRe = regexp.MustCompile(`(?i)\b(?:slot|nomor|nomer|no\.?)\s+([\d\s,dan&\-–]+)`)
var slotSingleOrRangeRe = regexp.MustCompile(`(?i)\b(?:slot|nomor|nomer|no\.?)\s*(\d+)(?:\s*[-–]\s*(\d+))?\b`)

func ExtractSlotPositions(message string) []int {
	return extractSlotPositions(message, MaxParsedSlotPositions)
}

func extractSlotPositions(message string, limit int) []int {
	seen := map[int]bool{}
	positions := []int{}
	limitReached := func() bool { return limit > 0 && len(positions) >= limit }
	addPosition := func(position int) bool {
		if position <= 0 || seen[position] {
			return limitReached()
		}
		seen[position] = true
		positions = append(positions, position)
		return limitReached()
	}
	addRange := func(start, end int) bool {
		if start <= 0 || end <= 0 {
			return limitReached()
		}
		if end < start {
			start, end = end, start
		}
		for position := start; position <= end; position++ {
			if addPosition(position) {
				return true
			}
		}
		return false
	}

	matches := slotListRe.FindAllStringSubmatch(message, -1)
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		for _, position := range parseSlotList(match[1]) {
			if addPosition(position) {
				sort.Ints(positions)
				return positions
			}
		}
	}
	if len(positions) > 0 {
		sort.Ints(positions)
		return positions
	}

	for _, match := range slotSingleOrRangeRe.FindAllStringSubmatch(message, -1) {
		if len(match) < 2 {
			continue
		}
		start, err := strconv.Atoi(strings.TrimSpace(match[1]))
		if err != nil {
			continue
		}
		end := start
		if len(match) > 2 && strings.TrimSpace(match[2]) != "" {
			if parsedEnd, err := strconv.Atoi(strings.TrimSpace(match[2])); err == nil {
				end = parsedEnd
			}
		}
		if addRange(start, end) {
			break
		}
	}
	sort.Ints(positions)
	return positions
}

func CountMentionedSlots(message string) int {
	return len(extractSlotPositions(message, 0))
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
