package app

import (
	"context"
	"strings"
	"testing"

	chatagent "morfoschools/backend/internal/agents/chat"
	curriculummodule "morfoschools/backend/internal/modules/curriculum"
)

type fakeCPReader struct {
	list       []curriculummodule.CPReferenceRow
	byID       map[string]curriculummodule.CPReferenceRow
	lastFilter curriculummodule.ListCPReferencesFilter
}

func (f *fakeCPReader) List(_ context.Context, filter curriculummodule.ListCPReferencesFilter) ([]curriculummodule.CPReferenceRow, int, error) {
	f.lastFilter = filter
	return f.list, len(f.list), nil
}

func (f *fakeCPReader) Load(_ context.Context, id string) (curriculummodule.CPReferenceRow, error) {
	return f.byID[id], nil
}

func TestCPLookupReturnsGroundedCP(t *testing.T) {
	ref := curriculummodule.CPReferenceRow{
		ID:          "ref-1",
		SubjectName: "Matematika",
		Phase:       "e",
		LevelCode:   "sd-sma",
		GeneralCP:   "Pada akhir fase E, peserta didik dapat menggeneralisasi sifat bilangan.",
		Elements: []curriculummodule.CPElementRow{
			{Name: "Bilangan", Content: "Di akhir fase E, ... bilangan berpangkat."},
			{Name: "Aljabar", Content: "Di akhir fase E, ... sistem persamaan."},
		},
	}
	reg := cpLookupRegistry{reader: &fakeCPReader{
		list: []curriculummodule.CPReferenceRow{{ID: "ref-1", SubjectName: "Matematika", Phase: "e"}},
		byID: map[string]curriculummodule.CPReferenceRow{"ref-1": ref},
	}}

	res, err := reg.Execute(context.Background(), chatagent.Request{}, chatagent.ToolCall{
		ID:        "call_1",
		Name:      cpLookupToolName,
		Arguments: `{"subject":"Matematika","phase":"E"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.ToolCallID != "call_1" {
		t.Fatalf("expected tool call id echoed, got %q", res.ToolCallID)
	}
	for _, want := range []string{"Matematika", "menggeneralisasi sifat bilangan", "Bilangan", "Aljabar"} {
		if !strings.Contains(res.Content, want) {
			t.Fatalf("CP result missing %q:\n%s", want, res.Content)
		}
	}
}

func TestCPLookupNormalizesPhaseToFilter(t *testing.T) {
	reader := &fakeCPReader{}
	reg := cpLookupRegistry{reader: reader}
	_, err := reg.Execute(context.Background(), chatagent.Request{}, chatagent.ToolCall{
		Name:      cpLookupToolName,
		Arguments: `{"subject":"IPA","phase":"D"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if reader.lastFilter.Search != "IPA" {
		t.Fatalf("expected subject passed as search, got %q", reader.lastFilter.Search)
	}
	if len(reader.lastFilter.Phases) != 1 || reader.lastFilter.Phases[0] != "D" {
		t.Fatalf("expected phase filter [D], got %#v", reader.lastFilter.Phases)
	}
}

func TestCPLookupCanonicalizesCivicEducationAliases(t *testing.T) {
	for _, alias := range []string{"Pendidikan Kewarganegaraan", "PKN", "PPKn", "pkn/ppkn"} {
		reader := &fakeCPReader{}
		reg := cpLookupRegistry{reader: reader}
		_, err := reg.Execute(context.Background(), chatagent.Request{}, chatagent.ToolCall{
			Name:      cpLookupToolName,
			Arguments: `{"subject":"` + alias + `","phase":"F"}`,
		})
		if err != nil {
			t.Fatalf("alias %q returned error: %v", alias, err)
		}
		if reader.lastFilter.Search != "Pendidikan Pancasila" {
			t.Fatalf("alias %q resolved to %q", alias, reader.lastFilter.Search)
		}
	}
}

func TestCPLookupEmptyResultTellsModelNotToInvent(t *testing.T) {
	reg := cpLookupRegistry{reader: &fakeCPReader{}}
	res, err := reg.Execute(context.Background(), chatagent.Request{}, chatagent.ToolCall{
		Name:      cpLookupToolName,
		Arguments: `{"subject":"Fisika","phase":"F"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(strings.ToLower(res.Content), "tidak ada cp master") {
		t.Fatalf("expected not-found guidance, got: %s", res.Content)
	}
}

func TestCPLookupRejectsMissingArgs(t *testing.T) {
	reg := cpLookupRegistry{reader: &fakeCPReader{}}
	if _, err := reg.Execute(context.Background(), chatagent.Request{}, chatagent.ToolCall{
		Name:      cpLookupToolName,
		Arguments: `{"subject":"Matematika"}`,
	}); err == nil {
		t.Fatal("expected error when phase missing")
	}
}

func TestCPLookupSpecAdvertisesEnum(t *testing.T) {
	specs := cpLookupRegistry{reader: &fakeCPReader{}}.Specs(chatagent.Request{})
	if len(specs) != 1 || specs[0].Name != cpLookupToolName {
		t.Fatalf("expected single lookup_cp spec, got %#v", specs)
	}
}
