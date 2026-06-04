package orchestrator

import "testing"

func TestBlueprintAffirmativeActionWords(t *testing.T) {
	for _, msg := range []string{"setuju", "lakukan", "jalankan", "tidak ada yang perlu dirubah", "oke simpan"} {
		if got := ClassifyShortReply(msg); got != "affirm" {
			t.Fatalf("ClassifyShortReply(%q) = %q, want affirm", msg, got)
		}
	}
}
