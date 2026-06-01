package app

import "testing"

func TestBlueprintAffirmativeActionWords(t *testing.T) {
	for _, msg := range []string{"setuju", "lakukan", "jalankan", "tidak ada yang perlu dirubah", "oke simpan"} {
		if got := classifyShortReply(msg); got != "affirm" {
			t.Fatalf("classifyShortReply(%q) = %q, want affirm", msg, got)
		}
	}
}
