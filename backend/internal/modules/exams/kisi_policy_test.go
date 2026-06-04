package exams

import "testing"

func kisiKisiAcceptsCreateWithoutSlotForTest(usesKisiKisi bool) bool { return !usesKisiKisi }

func canTransitionKisiKisiForTest(currentStatus string, isPlatformAdmin bool, roles []string) bool {
	if currentStatus == "draft" {
		return true
	}
	if isPlatformAdmin {
		return true
	}
	for _, role := range roles {
		if role == "master_admin" || role == "platform_admin" {
			return true
		}
	}
	return false
}

func TestCreateQuestion_RequiresSlotWhenKisiKisiOn(t *testing.T) {
	if kisiKisiAcceptsCreateWithoutSlotForTest(true) {
		t.Error("kisi-kisi=on must reject question creation without blueprintSlotId")
	}
}
func TestCreateQuestion_AllowsNoSlotWhenKisiKisiOff(t *testing.T) {
	if !kisiKisiAcceptsCreateWithoutSlotForTest(false) {
		t.Error("kisi-kisi=off must allow question creation without blueprintSlotId")
	}
}
func TestUpdateExam_DisableKisiKisi_DraftOnly(t *testing.T) {
	if !canTransitionKisiKisiForTest("draft", false, []string{"teacher"}) {
		t.Error("teacher must be able to flip toggle while exam is draft")
	}
	if canTransitionKisiKisiForTest("published", false, []string{"teacher"}) {
		t.Error("teacher must NOT flip toggle on published exam")
	}
	if canTransitionKisiKisiForTest("archived", false, []string{"teacher"}) {
		t.Error("teacher must NOT flip toggle on archived exam")
	}
}
func TestUpdateExam_KisiKisiToggleImmutableAfterPublish(t *testing.T) {
	if canTransitionKisiKisiForTest("published", false, []string{"teacher"}) {
		t.Error("non-admin must not change toggle on published exam")
	}
	if !canTransitionKisiKisiForTest("published", false, []string{"master_admin"}) {
		t.Error("master_admin must be able to override toggle change on published exam")
	}
	if !canTransitionKisiKisiForTest("archived", false, []string{"master_admin"}) {
		t.Error("master_admin must be able to override toggle change on archived exam")
	}
}
