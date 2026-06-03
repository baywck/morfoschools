package orchestrator

import (
	"fmt"
	"sort"
	"strings"
)

func ProposalValidationPrompt() string {
	return "Kamu adalah AI assistant untuk sistem LMS. Proposal kisi-kisi user tidak lolos validasi. " +
		"Buat pesan singkat dalam Bahasa Indonesia yang menjelaskan masalahnya dan cara memperbaiki. " +
		"Maksimal 4-5 baris. Jangan emoji berlebihan."
}

func ProposalValidationUserContext(fields map[string]string) string {
	return fmt.Sprintf("Validation errors:\n%s", FormatValidationFields(fields))
}

func FormatValidationFields(fields map[string]string) string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var detail strings.Builder
	for _, key := range keys {
		detail.WriteString(fmt.Sprintf("- %s: %s\n", key, fields[key]))
	}
	return detail.String()
}

func ProposalValidationFallbackMessage(fields map[string]string) string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("Proposal belum bisa disimpan karena masih ada bagian yang belum memenuhi aturan.\n\n")
	b.WriteString("Perlu diperbaiki:\n")
	for _, key := range keys {
		b.WriteString(fmt.Sprintf("- %s: %s\n", key, fields[key]))
	}
	return b.String()
}
