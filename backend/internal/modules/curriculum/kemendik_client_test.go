package curriculum

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fakeHTTPDoer struct {
	status int
	body   string
	err    error
	req    *http.Request
}

func (f *fakeHTTPDoer) Do(req *http.Request) (*http.Response, error) {
	f.req = req
	if f.err != nil {
		return nil, f.err
	}
	status := f.status
	if status == 0 {
		status = http.StatusOK
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(f.body))}, nil
}

func TestKemendikCPReferenceURL(t *testing.T) {
	got := KemendikCPReferenceURL("sd-sma", "matematika", "c")
	want := "https://guru.kemendikdasmen.go.id/kurikulum/referensi-penerapan/capaian-pembelajaran/sd-sma/subject/matematika/fase-c.json"
	if got != want {
		t.Fatalf("unexpected URL %q", got)
	}
}

func TestFetchKemendikCPReferenceValidatesInput(t *testing.T) {
	client := &fakeHTTPDoer{}
	_, fields, err := FetchKemendikCPReference(context.Background(), client, "", "", "")
	if err != nil {
		t.Fatalf("expected validation without error, got %v", err)
	}
	if client.req != nil {
		t.Fatal("expected validation to stop before HTTP request")
	}
	wantKeys := []string{"levelCode", "subjectCode", "phase"}
	for _, key := range wantKeys {
		if fields[key] == "" {
			t.Fatalf("expected validation field %q in %#v", key, fields)
		}
	}
}

func TestFetchKemendikCPReferenceParsesPayload(t *testing.T) {
	client := &fakeHTTPDoer{body: `{
		"compiled": {
			"params": {"level": "sd-sma", "subject": "matematika", "phase": "c"},
			"phase": "C",
			"pdfList": [],
			"generalInfo": "CP umum",
			"elements": [
				{"name": "Bilangan", "content": "Memahami bilangan"},
				{"name": "Aljabar", "content": "Memahami pola"}
			]
		},
		"subject": "Matematika"
	}`}

	result, fields, err := FetchKemendikCPReference(context.Background(), client, " SD-SMA ", " MATEMATIKA ", " C ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fields) != 0 {
		t.Fatalf("unexpected validation fields: %#v", fields)
	}
	if client.req == nil {
		t.Fatal("expected HTTP request")
	}
	if got := client.req.Header.Get("User-Agent"); got != "Morfoschools CP importer/1.0" {
		t.Fatalf("unexpected user agent %q", got)
	}
	if result.URL != KemendikCPReferenceURL("sd-sma", "matematika", "c") {
		t.Fatalf("unexpected URL %q", result.URL)
	}
	if result.Payload.Subject != "Matematika" {
		t.Fatalf("unexpected subject %q", result.Payload.Subject)
	}
	if result.Payload.Compiled.GeneralInfo != "CP umum" {
		t.Fatalf("unexpected general info %q", result.Payload.Compiled.GeneralInfo)
	}
	if len(result.Elements) != 2 {
		t.Fatalf("expected 2 elements, got %#v", result.Elements)
	}
	if result.Elements[0].Name != "Bilangan" || result.Elements[0].SortOrder != 1 {
		t.Fatalf("unexpected first element %#v", result.Elements[0])
	}
	if result.Elements[1].Name != "Aljabar" || result.Elements[1].SortOrder != 2 {
		t.Fatalf("unexpected second element %#v", result.Elements[1])
	}
	if result.Compiled["compiled"] == nil {
		t.Fatalf("expected compiled map to retain raw payload, got %#v", result.Compiled)
	}
}

func TestFetchKemendikCPReferenceProviderStatusError(t *testing.T) {
	client := &fakeHTTPDoer{status: http.StatusNotFound, body: `{}`}
	_, fields, err := FetchKemendikCPReference(context.Background(), client, "sd-sma", "matematika", "c")
	if len(fields) != 0 {
		t.Fatalf("unexpected validation fields: %#v", fields)
	}
	if err == nil || !strings.Contains(err.Error(), "provider status 404") {
		t.Fatalf("expected provider status error, got %v", err)
	}
}
