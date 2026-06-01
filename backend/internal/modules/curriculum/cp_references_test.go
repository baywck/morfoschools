package curriculum

import "testing"

func TestValidateSaveCPReferenceCommandNormalizesAndRequiresFields(t *testing.T) {
	cmd := SaveCPReferenceCommand{
		Reference: UpsertCPReferenceCommand{
			LevelCode:   " SD-SMA ",
			SubjectCode: " MATEMATIKA ",
			SubjectName: "  Matematika  ",
			Phase:       " C ",
			GeneralCP:   "  Peserta   didik\nmemahami bilangan.  ",
		},
	}

	fields := ValidateSaveCPReferenceCommand(&cmd)
	if len(fields) != 0 {
		t.Fatalf("expected no validation fields, got %#v", fields)
	}
	if cmd.Reference.LevelCode != "sd-sma" {
		t.Fatalf("expected normalized level code, got %q", cmd.Reference.LevelCode)
	}
	if cmd.Reference.SubjectCode != "matematika" {
		t.Fatalf("expected normalized subject code, got %q", cmd.Reference.SubjectCode)
	}
	if cmd.Reference.SubjectName != "Matematika" {
		t.Fatalf("expected trimmed subject name, got %q", cmd.Reference.SubjectName)
	}
	if cmd.Reference.Phase != "c" {
		t.Fatalf("expected normalized phase, got %q", cmd.Reference.Phase)
	}
	if cmd.Reference.GeneralCP != "Peserta didik memahami bilangan." {
		t.Fatalf("expected normalized general CP, got %q", cmd.Reference.GeneralCP)
	}
}

func TestValidateSaveCPReferenceCommandReturnsStructuredFields(t *testing.T) {
	cmd := SaveCPReferenceCommand{}

	fields := ValidateSaveCPReferenceCommand(&cmd)
	want := map[string]string{
		"levelCode":   "Level is required",
		"subjectCode": "Subject is required",
		"subjectName": "Subject name is required",
		"phase":       "Phase is required",
		"generalCp":   "General CP is required",
	}
	if len(fields) != len(want) {
		t.Fatalf("expected %d fields, got %#v", len(want), fields)
	}
	for key, msg := range want {
		if fields[key] != msg {
			t.Fatalf("expected %s=%q, got %q in %#v", key, msg, fields[key], fields)
		}
	}
}

func TestNormalizeCPText(t *testing.T) {
	got := NormalizeCPText("  Capaian\n\tPembelajaran   Umum  ")
	if got != "Capaian Pembelajaran Umum" {
		t.Fatalf("unexpected normalized text %q", got)
	}
}

func TestCPLevelName(t *testing.T) {
	cases := map[string]string{
		"sd-sma": "SD-SMA/Sederajat",
		"smk":    "SMK/Sederajat",
		"custom": "custom",
	}
	for in, want := range cases {
		if got := CPLevelName(in); got != want {
			t.Fatalf("CPLevelName(%q)=%q, want %q", in, got, want)
		}
	}
}
