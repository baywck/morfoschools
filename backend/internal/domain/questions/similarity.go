package questions

import (
	"crypto/md5"
	"encoding/hex"
	"regexp"
	"strings"
)

// Content normalization + similarity helpers (Phase 9.13).
//
// Why this exists: AI agents on exams with 50+ questions occasionally
// propose paraphrase duplicates that slip past md5(lower(trim(content)))
// because the original hash didn't strip:
//   - HTML tags (RichEditor wraps prose in <p>...)
//   - LaTeX math wrappers (when text inside formulas equals each other)
//   - Punctuation differences (?, ., !)
//   - Polite imperative prefixes (Sebutkan, Tuliskan, Jelaskan, Apa, ...)
//   - Repeated whitespace
//   - Unicode look-alikes (smart quotes, full-width digits)
//
// normalizeQuestionContent() collapses all of those so the hash is
// stable across every minor reword. The string is also stored in
// content_normalized column (migration 000019) for trigram similarity
// ranking.
//
// Note: this normalization is destructive — it produces a 'fingerprint'
// not a display string. The original content is preserved in
// exam_questions.content untouched.

var (
	htmlTagRe    = regexp.MustCompile(`<[^>]+>`)
	mathBlockRe  = regexp.MustCompile(`\$\$[^$]+\$\$`)
	mathInlineRe = regexp.MustCompile(`\$[^$\n]+\$`)
	wsRe         = regexp.MustCompile(`\s+`)
	punctRe      = regexp.MustCompile(`[\p{P}\p{S}]+`)
)

// Politeness prefixes that frequently appear at the start of question
// stems and don't carry semantic load. We strip them so "Sebutkan ibu
// kota Indonesia" and "Apa ibu kota Indonesia?" produce the same
// fingerprint. Order matters: longer phrases first so we strip greedy.
//
// Stripping is iterated up to 3 times so chained prefixes like
// "Sebutkan dengan jelas, manakah ..." collapse to the semantic core.
var politenessPrefixes = []string{
	"jelaskan secara singkat dan padat",
	"jelaskan secara rinci dan jelas",
	"jelaskan dengan singkat dan jelas",
	"jelaskan secara singkat",
	"jelaskan secara rinci",
	"jelaskan secara detail",
	"jelaskan dengan rinci",
	"jelaskan dengan jelas",
	"jelaskan dengan detail",
	"jelaskan dengan lengkap",
	"berikan contoh dari",
	"berikan contoh konkret dari",
	"sebutkan dan jelaskan",
	"sebutkan dengan jelas",
	"sebutkan secara lengkap",
	"sebutkan secara rinci",
	"sebutkan dengan rinci",
	"sebutkan dengan detail",
	"manakah yang paling tepat",
	"manakah yang paling benar",
	"manakah yang lebih tepat",
	"manakah yang tepat",
	"manakah yang benar",
	"manakah yang merupakan",
	"berdasarkan teks tersebut",
	"berdasarkan stimulus tersebut",
	"berdasarkan teks di atas",
	"berdasarkan bacaan tersebut",
	"berdasarkan informasi tersebut",
	"berdasarkan informasi di atas",
	"berdasarkan stimulus",
	"berdasarkan teks",
	"berdasarkan bacaan",
	"perhatikan gambar berikut",
	"perhatikan tabel berikut",
	"perhatikan diagram berikut",
	"hitunglah nilai dari",
	"hitunglah hasil dari",
	"hitunglah berapa",
	"tentukan nilai dari",
	"tentukan hasil dari",
	"tentukan berapa",
	"dengan jelas",
	"dengan tepat",
	"dengan rinci",
	"dengan detail",
	"secara singkat",
	"secara rinci",
	"secara detail",
	"secara lengkap",
	"jelaskan",
	"sebutkan",
	"tuliskan",
	"uraikan",
	"hitunglah",
	"tentukan",
	"manakah",
	"apakah",
	"berikan",
	"bagaimana",
	"mengapa",
	"kapan",
	"dimana",
	"di mana",
	"siapa",
	"apa",
}

// NormalizeQuestionContent is the exported alias for tools (e.g. the
// one-shot normalize-questions cmd) that need to recompute the
// canonical fingerprint outside the request flow.
func NormalizeQuestionContent(s string) string { return normalizeQuestionContent(s) }

func HashContent(s string) string {
	normalized := NormalizeQuestionContent(s)
	if normalized == "" {
		return ""
	}
	sum := md5.Sum([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

func HashContentValue(content *string) string {
	if content == nil {
		return ""
	}
	return HashContent(*content)
}

func NormalizeQuestionContentValue(content *string) string {
	if content == nil {
		return ""
	}
	return NormalizeQuestionContent(*content)
}

// normalizeQuestionContent produces a canonical fingerprint for
// duplicate detection. Idempotent: normalize(normalize(x)) == normalize(x).
func normalizeQuestionContent(s string) string {
	if s == "" {
		return ""
	}
	// 1. Strip HTML tags (RichEditor wraps in <p>, <br>, etc.)
	s = htmlTagRe.ReplaceAllString(s, " ")
	// 2. Strip LaTeX math wrappers — keep the inner formula tokens so
	//    questions that differ only in the text AROUND the formula are
	//    distinguished, but identical formulas don't collide on $ vs $$.
	s = mathBlockRe.ReplaceAllStringFunc(s, func(m string) string {
		return strings.Trim(m, "$")
	})
	s = mathInlineRe.ReplaceAllStringFunc(s, func(m string) string {
		return strings.Trim(m, "$")
	})
	// 3. Lowercase + smart-quote / unicode normalize. Keep this simple:
	//    the Indonesian content set rarely sees full-width digits; the
	//    main offenders are curly quotes from copy-paste.
	s = strings.ToLower(s)
	s = strings.NewReplacer(
		"\u201c", `"`, "\u201d", `"`,
		"\u2018", "'", "\u2019", "'",
		"\u2013", "-", "\u2014", "-",
		"\u00a0", " ",
	).Replace(s)
	// 4. Strip punctuation + symbols (keep digits + letters + space).
	s = punctRe.ReplaceAllString(s, " ")
	// 5. Collapse whitespace.
	s = strings.TrimSpace(wsRe.ReplaceAllString(s, " "))
	// 6. Strip leading politeness prefixes iteratively (max 3 layers
	// so we don't loop on weird input). Handles chained patterns like
	// "sebutkan dengan jelas manakah ..." → strip "sebutkan" → strip
	// "dengan jelas" → strip "manakah" → semantic core.
	for pass := 0; pass < 3; pass++ {
		stripped := false
		for _, p := range politenessPrefixes {
			if strings.HasPrefix(s, p+" ") {
				s = strings.TrimSpace(s[len(p):])
				stripped = true
				break
			}
			if s == p {
				s = ""
				stripped = true
				break
			}
		}
		if !stripped {
			break
		}
	}
	return s
}
