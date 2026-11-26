package app

import (
	"regexp"
	"strings"
)

// appLinkPattern matches the in-app URLs the backend mints for the agent
// (e.g. /app/exams/<uuid>/kisi-kisi). Only tool results produce these; the
// model is instructed to copy them verbatim and never to compose one itself.
var appLinkPattern = regexp.MustCompile(`/app/[A-Za-z0-9/_-]*[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}[A-Za-z0-9/_-]*`)

// markdownLinkPattern matches a full [label](target) so a bad target can be
// demoted to plain text instead of leaving a clickable dead link.
var markdownLinkPattern = regexp.MustCompile(`\[([^\]\n]*)\]\(([^)\s]+)\)`)

const fabricatedLinkNotice = "\n\n---\n\n⚠️ **Peringatan sistem:** jawaban di atas menyebut tautan/ID yang **tidak berasal dari hasil penyimpanan mana pun**, dan pada giliran ini **tidak ada data yang tersimpan**. Anggap klaim \"tersimpan\" itu tidak benar. Silakan minta ulang penyimpanannya, dan pastikan asisten memilih ujian yang benar terlebih dahulu."

// verifyAnswerLinks defends against the model announcing a save it never
// performed — it happily pattern-matches the success format from earlier turns
// and invents a plausible UUID, which sends the teacher to a page that does not
// exist while their work is silently lost.
//
// allowed is every app link tool results actually returned this turn, so a link
// is trustworthy exactly when the backend minted it. Anything else is demoted
// to plain text; when the turn also committed nothing, an explicit correction
// is appended, because that is the case where the answer is actively lying
// about persistence.
//
// Prompt rules alone do not hold here: the skill already forbids composing
// URLs, and the model did it anyway.
func verifyAnswerLinks(content string, allowed []string, mutations int) string {
	found := appLinkPattern.FindAllString(content, -1)
	if len(found) == 0 {
		return content
	}
	// Entries may be bare URLs or whole tool-result bodies; extracting from both
	// keeps callers from having to pre-parse (and from silently passing the
	// wrong shape, which would flag every genuine link as fabricated).
	allowedSet := make(map[string]bool, len(allowed))
	for _, entry := range allowed {
		for _, link := range appLinkPattern.FindAllString(entry, -1) {
			allowedSet[link] = true
		}
	}
	fabricated := false
	for _, link := range found {
		if !allowedSet[link] {
			fabricated = true
			break
		}
	}
	if !fabricated {
		return content
	}

	cleaned := markdownLinkPattern.ReplaceAllStringFunc(content, func(match string) string {
		parts := markdownLinkPattern.FindStringSubmatch(match)
		target := parts[2]
		if !appLinkPattern.MatchString(target) || allowedSet[target] {
			return match
		}
		if label := strings.TrimSpace(parts[1]); label != "" {
			return label
		}
		return ""
	})
	// Bare (non-markdown) fabricated URLs still need neutralising.
	cleaned = appLinkPattern.ReplaceAllStringFunc(cleaned, func(link string) string {
		if allowedSet[link] {
			return link
		}
		return "(tautan dihapus)"
	})

	if mutations == 0 {
		cleaned += fabricatedLinkNotice
	}
	return cleaned
}
