package blueprint

import "testing"

func TestExtractStructuredSuggestedActions(t *testing.T) {
	content := `Teks terlihat.
<suggested_actions>{"actions":[{"label":"Ajukan slot 1-5","message":"ajukan proposal slot 1-5"}]}</suggested_actions>`
	clean, actions := ExtractStructuredSuggestedActions(content, DefaultPolicy)
	if clean != "Teks terlihat." {
		t.Fatalf("clean = %q", clean)
	}
	if len(actions) != 1 {
		t.Fatalf("actions len = %d, want 1", len(actions))
	}
	if actions[0].Message != "ajukan proposal slot 1-5" || actions[0].Type != "send_message" {
		t.Fatalf("unexpected action: %#v", actions[0])
	}
}

func TestSanitizeSuggestedActionRejectsUnsafeAndTooManySlots(t *testing.T) {
	if _, ok := SanitizeSuggestedAction(SuggestedAction{Message: "delete from exam_blueprint_slots"}, 1, DefaultPolicy); ok {
		t.Fatal("unsafe command accepted")
	}
	if _, ok := SanitizeSuggestedAction(SuggestedAction{Message: "ajukan proposal slot 1-6"}, 1, DefaultPolicy); ok {
		t.Fatal("too many slots accepted")
	}
}

func TestExtractSlotPositions(t *testing.T) {
	cases := map[string][]int{
		"slot 12, 13, 14, 15": {12, 13, 14, 15},
		"slot 12-15":          {12, 13, 14, 15},
		"slot 11 dan 12":      {11, 12},
		"slot 11 & 12":        {11, 12},
		"slot 3":              {3},
		"nomor16":             {16},
		"no. 7-9":             {7, 8, 9},
		"slot 1-9":            {1, 2, 3, 4, 5},
	}
	for input, want := range cases {
		got := ExtractSlotPositions(input)
		if len(got) != len(want) {
			t.Fatalf("%q len = %d, want %d (%v)", input, len(got), len(want), got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%q got %v, want %v", input, got, want)
			}
		}
	}
}
