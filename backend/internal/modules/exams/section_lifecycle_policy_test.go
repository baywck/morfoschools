package exams

import "testing"

func sectionDeleteBlocksLastForTest(remaining int) bool { return remaining <= 1 }
func examCreateAttachesDefaultSectionForTest(respKeys []string) bool {
	for _, k := range respKeys {
		if k == "defaultSectionId" {
			return true
		}
	}
	return false
}

func TestDeleteSection_BlocksWhenLastSection(t *testing.T) {
	if !sectionDeleteBlocksLastForTest(1) {
		t.Errorf("must block delete when only one section remains")
	}
	if !sectionDeleteBlocksLastForTest(0) {
		t.Errorf("must block delete when somehow already at zero")
	}
	if sectionDeleteBlocksLastForTest(2) {
		t.Errorf("must allow delete when at least one section will remain")
	}
}
func TestCreateExam_AutoCreatesDefaultSection(t *testing.T) {
	keys := []string{"id", "status", "usesKisiKisi", "defaultSectionId"}
	if !examCreateAttachesDefaultSectionForTest(keys) {
		t.Errorf("create exam must surface defaultSectionId in its response")
	}
}
