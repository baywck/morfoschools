package skills

import (
	"strings"
	"testing"
)

func TestParseSkillReadsFrontmatterAndBody(t *testing.T) {
	raw := "---\n" +
		"name: demo\n" +
		"description: contoh skill\n" +
		"when_to_use: saat menguji\n" +
		"tools: [a, b]\n" +
		"---\n" +
		"# Body\nisi instruksi\n"
	skill, err := parseSkill(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if skill.Name != "demo" || skill.Description != "contoh skill" || skill.WhenToUse != "saat menguji" {
		t.Fatalf("unexpected frontmatter: %#v", skill)
	}
	if len(skill.Tools) != 2 || skill.Tools[0] != "a" || skill.Tools[1] != "b" {
		t.Fatalf("unexpected tools: %#v", skill.Tools)
	}
	if !strings.Contains(skill.Body, "isi instruksi") || strings.Contains(skill.Body, "---") {
		t.Fatalf("unexpected body: %q", skill.Body)
	}
}

func TestParseSkillEmptyToolsList(t *testing.T) {
	skill, err := parseSkill("---\nname: x\ndescription: d\ntools: []\n---\nbody\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(skill.Tools) != 0 {
		t.Fatalf("expected no tools, got %#v", skill.Tools)
	}
}

func TestParseSkillRejectsMissingName(t *testing.T) {
	if _, err := parseSkill("---\ndescription: d\n---\nbody\n"); err == nil {
		t.Fatal("expected error for missing name")
	}
}

func TestParseSkillRejectsMissingFrontmatter(t *testing.T) {
	if _, err := parseSkill("# no frontmatter\nbody\n"); err == nil {
		t.Fatal("expected error for missing frontmatter")
	}
}

func TestEmbeddedKisiKisiSkillLoads(t *testing.T) {
	skill, ok := Get("kisi-kisi")
	if !ok {
		t.Fatal("kisi-kisi skill not found in embedded registry")
	}
	if skill.Description == "" || skill.Body == "" {
		t.Fatalf("kisi-kisi skill incomplete: %#v", skill)
	}
	// Sanity-check the body encodes the required standard and quality gates.
	for _, want := range []string{
		"Capaian Pembelajaran", "Tujuan Pembelajaran", "Indikator", "C1",
		"Condition", "Degree", "Mengganti kata `menghitung` menjadi `menganalisis`",
		"C1–C2 30–40%", "Coverage plan internal", "review pass internal terpisah",
		"disalin verbatim", "tidak tersedia dari CP master",
		"jangan meminta batching manual", "Draft terbaru tetap aktif",
		"keberhasilan create exam tidak menghapus draft", "langsung `create_exam`",
		"Quality gate terpisah", "dapat ditelusuri ke ruang lingkup CP",
		"Benar-Salah tidak boleh untuk C5/C6", "bentuk mampu mengukur proses",
		"Draft final adalah satu-satunya sumber", "Jangan memanggil `lookup_cp` lagi",
		"Save adalah eksekusi artifact final", "Nomor percakapan/tool adalah **1-based**",
		"Slot hasil update tunduk pada kontrak mutu", "CP diisi verbatim dari master oleh backend",
	} {
		if !strings.Contains(skill.Body, want) {
			t.Fatalf("kisi-kisi body missing %q", want)
		}
	}
	if all := All(); len(all) == 0 {
		t.Fatal("All() returned no skills")
	}
}

func TestEmbeddedCourseBuilderSkillLoads(t *testing.T) {
	skill, ok := Get("course-builder")
	if !ok {
		t.Fatal("course-builder skill not found in embedded registry")
	}
	if skill.Description == "" || skill.Body == "" {
		t.Fatalf("course-builder skill incomplete: %#v", skill)
	}
	for _, want := range []string{
		"1-based", "jangan pernah menyebut atau meminta ID",
		"read_through", "HANYA untuk lesson `document` dengan URL PDF",
		"video_end", "hanya link YouTube atau URL video",
		"TIDAK bisa mem-publish", "publish di UI",
		"tampilkan tautan itu PERSIS",
		"TANYAKAN URL", "placeholder", "BELUM LENGKAP",
		"lebih dulu untuk memetakan",
	} {
		if !strings.Contains(skill.Body, want) {
			t.Fatalf("course-builder body missing %q", want)
		}
	}
	for _, tool := range []string{"find_courses", "create_course", "get_course_outline", "create_course_modules", "create_course_lessons", "update_course_lesson"} {
		found := false
		for _, tl := range skill.Tools {
			if tl == tool {
				found = true
			}
		}
		if !found {
			t.Fatalf("course-builder tools missing %q: %#v", tool, skill.Tools)
		}
	}
}

func TestEmbeddedProgramBuilderSkillLoads(t *testing.T) {
	skill, ok := Get("program-builder")
	if !ok {
		t.Fatal("program-builder skill not found in embedded registry")
	}
	if skill.Description == "" || skill.Body == "" {
		t.Fatalf("program-builder skill incomplete: %#v", skill)
	}
	for _, want := range []string{
		"1-based", "sequential", "always_open",
		"judul lengkap persis", "minimal satu step wajib",
		"TIDAK menyimpan kebijakan penilaian",
		"SEMUA referensi harus sudah published saat program dipublish",
		"publish di UI", "satu section, satu step",
		"Struktur dulu sah", "skill `kisi-kisi` untuk exam",
		"section tanpa step",
	} {
		if !strings.Contains(skill.Body, want) {
			t.Fatalf("program-builder body missing %q", want)
		}
	}
	for _, tool := range []string{"find_programs", "create_program", "get_program_structure", "create_program_sections", "add_program_items"} {
		found := false
		for _, tl := range skill.Tools {
			if tl == tool {
				found = true
			}
		}
		if !found {
			t.Fatalf("program-builder tools missing %q: %#v", tool, skill.Tools)
		}
	}
}
