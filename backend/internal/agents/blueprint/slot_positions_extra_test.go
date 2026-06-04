package blueprint

import "testing"

func TestExtractBlueprintSlotPositionsSupportsNomerNoRange(t *testing.T) {
	cases := map[string][]int{"perbaiki nomer 16-20": {16, 17, 18, 19, 20}, "cek no. 3-4": {3, 4}, "ubah nomor 7": {7}}
	for input, want := range cases {
		got := ExtractSlotPositions(input)
		if len(got) != len(want) {
			t.Fatalf("%q expected %v, got %v", input, want, got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%q expected %v, got %v", input, want, got)
			}
		}
	}
}
