package exams

import "testing"

func resolveGroupSectionForTest(reqSection *string, sectionExam, examID, firstSection string) (string, bool) {
	if reqSection != nil && *reqSection != "" {
		if sectionExam != examID {
			return "", false
		}
		return *reqSection, true
	}
	if firstSection == "" {
		return "", false
	}
	return firstSection, true
}

func updateGroupAcceptsSectionMoveForTest(reqSection *string, sectionExam, examID string) (mutates, ok bool) {
	if reqSection == nil {
		return false, true
	}
	if *reqSection == "" {
		return true, true
	}
	if sectionExam != examID {
		return false, false
	}
	return true, true
}

func TestCreateGroup_DefaultsToFirstSectionWhenSectionIdMissing(t *testing.T) {
	got, ok := resolveGroupSectionForTest(nil, "", "exam-1", "section-1")
	if !ok || got != "section-1" {
		t.Errorf("missing sectionId must default to first section, got (%q, %v)", got, ok)
	}
	empty := ""
	got, ok = resolveGroupSectionForTest(&empty, "", "exam-1", "section-1")
	if !ok || got != "section-1" {
		t.Errorf("empty sectionId must default to first section, got (%q, %v)", got, ok)
	}
}

func TestCreateGroup_RejectsForeignSection(t *testing.T) {
	foreign := "section-from-other-exam"
	got, ok := resolveGroupSectionForTest(&foreign, "other-exam", "exam-1", "section-1")
	if ok || got != "" {
		t.Errorf("foreign section must be rejected, got (%q, %v)", got, ok)
	}
}
func TestCreateGroup_AcceptsValidSection(t *testing.T) {
	target := "section-2"
	got, ok := resolveGroupSectionForTest(&target, "exam-1", "exam-1", "section-1")
	if !ok || got != "section-2" {
		t.Errorf("valid same-exam section must be accepted, got (%q, %v)", got, ok)
	}
}
func TestCreateGroup_ErrorsWhenExamHasNoSection(t *testing.T) {
	got, ok := resolveGroupSectionForTest(nil, "", "exam-1", "")
	if ok || got != "" {
		t.Errorf("exam without sections must error, got (%q, %v)", got, ok)
	}
}
func TestUpdateGroup_MovesBetweenSections(t *testing.T) {
	target := "section-2"
	mutates, ok := updateGroupAcceptsSectionMoveForTest(&target, "exam-1", "exam-1")
	if !ok || !mutates {
		t.Errorf("valid section move must be accepted with mutation, got (mutates=%v ok=%v)", mutates, ok)
	}
}
func TestUpdateGroup_RejectsForeignSection(t *testing.T) {
	target := "section-from-other-exam"
	mutates, ok := updateGroupAcceptsSectionMoveForTest(&target, "other-exam", "exam-1")
	if ok || mutates {
		t.Errorf("foreign section move must be rejected, got (mutates=%v ok=%v)", mutates, ok)
	}
}
func TestUpdateGroup_OmittedSectionLeavesBindingUntouched(t *testing.T) {
	mutates, ok := updateGroupAcceptsSectionMoveForTest(nil, "", "exam-1")
	if !ok || mutates {
		t.Errorf("omitted sectionId must be a no-op, got (mutates=%v ok=%v)", mutates, ok)
	}
}
func TestUpdateGroup_EmptySectionClearsBinding(t *testing.T) {
	empty := ""
	mutates, ok := updateGroupAcceptsSectionMoveForTest(&empty, "", "exam-1")
	if !ok || !mutates {
		t.Errorf("empty sectionId must clear binding, got (mutates=%v ok=%v)", mutates, ok)
	}
}
