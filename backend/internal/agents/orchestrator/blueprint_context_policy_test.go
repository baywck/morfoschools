package orchestrator

import (
	"strings"
	"testing"
)

func TestStaleBlueprintContextClaimDetected(t *testing.T) {
	for _, content := range []string{"existingSlotCount: 0", "Saya tidak memiliki akses langsung untuk membaca data slot 16-20", "data tidak termuat dalam konteks", "tampilkan dulu slot 16-20"} {
		if !IsStaleBlueprintContextClaim(content) {
			t.Fatalf("expected stale claim to be detected: %q", content)
		}
	}
}

func TestAgentBlueprintQualityRubricPersistsCoreStandards(t *testing.T) {
	rubric := strings.Join(BlueprintQualityRubric(), "\n")
	for _, want := range []string{"ABCD", "KKO", "Degree", "stimulus", "Satu indikator = satu soal", "KD/SK"} {
		if !strings.Contains(rubric, want) {
			t.Fatalf("expected rubric to contain %q, got %s", want, rubric)
		}
	}
}
