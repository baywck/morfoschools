package app

import (
	"strings"
	"testing"
)

// The real incident: the model announced "Kisi-Kisi Tersimpan" with an invented
// exam UUID while making no tool call at all, so the teacher followed a dead
// link and their kisi-kisi was silently never saved.
func TestVerifyAnswerLinksCatchesFabricatedSaveClaim(t *testing.T) {
	answer := "## ✅ Kisi-Kisi Tersimpan!\n\nKisi-kisi **Ulangan SPLTV** berhasil disimpan dengan 10 butir.\n\n🔗 **[Lihat kisi-kisi →](/app/exams/0d49f5c0-cda4-40c2-8621-ef4deca1f6d8/kisi-kisi)**"

	got := verifyAnswerLinks(answer, nil, 0)

	if strings.Contains(got, "0d49f5c0-cda4-40c2-8621-ef4deca1f6d8") {
		t.Fatalf("fabricated exam link survived:\n%s", got)
	}
	if !strings.Contains(got, "tidak ada data yang tersimpan") {
		t.Fatalf("teacher was not told the save never happened:\n%s", got)
	}
	if !strings.Contains(got, "Lihat kisi-kisi") {
		t.Fatalf("link label should remain as plain text:\n%s", got)
	}
}

// A link the backend actually minted this turn must pass through untouched,
// otherwise every genuine save loses its link.
func TestVerifyAnswerLinksKeepsBackendMintedLink(t *testing.T) {
	link := kisiKisiViewLink("c2059179-3f44-4d3e-948e-b8367ae3f194")
	answer := "Kisi-kisi tersimpan.\n\n" + link
	toolOutput := []string{"BERHASIL: 10 butir tersimpan. " + link}

	if got := verifyAnswerLinks(answer, toolOutput, 1); got != answer {
		t.Fatalf("genuine link was altered:\ngot:  %s\nwant: %s", got, answer)
	}
}

// Mixed case: one real link plus one invented. Only the invented one goes.
func TestVerifyAnswerLinksStripsOnlyTheFabricatedOne(t *testing.T) {
	real := "/app/exams/c2059179-3f44-4d3e-948e-b8367ae3f194/kisi-kisi"
	answer := "Tersimpan: [A](" + real + ") dan [B](/app/exams/0d49f5c0-cda4-40c2-8621-ef4deca1f6d8/kisi-kisi)"

	got := verifyAnswerLinks(answer, []string{real}, 1)

	if !strings.Contains(got, real) {
		t.Fatalf("real link was dropped:\n%s", got)
	}
	if strings.Contains(got, "0d49f5c0") {
		t.Fatalf("fabricated link survived:\n%s", got)
	}
	// Mutations happened, so no "nothing was saved" claim should be made.
	if strings.Contains(got, "tidak ada data yang tersimpan") {
		t.Fatalf("wrongly claimed nothing saved despite a real mutation:\n%s", got)
	}
}

func TestVerifyAnswerLinksLeavesOrdinaryAnswersAlone(t *testing.T) {
	for _, answer := range []string{
		"Baik, ini draft kisi-kisi. Setuju?",
		"Lihat menu **Ujian** lalu pilih tab kisi-kisi.",
		"", // empty answer
	} {
		if got := verifyAnswerLinks(answer, nil, 0); got != answer {
			t.Fatalf("answer without app links was modified:\ngot:  %q\nwant: %q", got, answer)
		}
	}
}
