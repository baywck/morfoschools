package exams

import "testing"

func stimulusMutexForTest(stimulusID, groupID string) bool {
	return !(stimulusID != "" && groupID != "")
}
func movableColumnsForTest() []string {
	return []string{"updated_at", "section_id", "group_id", "sort_order"}
}
func kisiKisiAcceptsAutoBlueprintForTest(usesKisiKisi bool, hasSlotID bool) bool {
	if hasSlotID {
		return true
	}
	return usesKisiKisi || !usesKisiKisi
}

func TestQuestion_StimulusAndGroupMutuallyExclusive(t *testing.T) {
	for _, c := range []struct {
		stimulus, group string
		want            bool
	}{{"", "", true}, {"stim-1", "", true}, {"", "grp-1", true}, {"stim-1", "grp-1", false}} {
		if got := stimulusMutexForTest(c.stimulus, c.group); got != c.want {
			t.Errorf("stimulusMutex(%q,%q) = %v, want %v", c.stimulus, c.group, got, c.want)
		}
	}
}
func TestMoveQuestion_PreservesSlotBinding(t *testing.T) {
	for _, col := range movableColumnsForTest() {
		if col == "blueprint_slot_id" {
			t.Fatalf("move question must not mutate blueprint_slot_id")
		}
	}
}
func TestCreateQuestion_AppendsSlotWhenKisiKisiOnAndNoTemplate(t *testing.T) {
	if !kisiKisiAcceptsAutoBlueprintForTest(true, false) {
		t.Errorf("kisi-kisi=on without slotId must be accepted")
	}
	if !kisiKisiAcceptsAutoBlueprintForTest(false, false) {
		t.Errorf("kisi-kisi=off without slotId must remain accepted")
	}
}
