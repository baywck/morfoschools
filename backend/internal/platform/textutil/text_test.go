package textutil

import "testing"

func TestStringValue(t *testing.T) {
	if got := StringValue(nil); got != "" {
		t.Fatalf("expected nil string pointer to return empty string, got %q", got)
	}
	value := "kelas-7"
	if got := StringValue(&value); got != value {
		t.Fatalf("expected pointer value %q, got %q", value, got)
	}
}

func TestStringPtrIfNotEmpty(t *testing.T) {
	if got := StringPtrIfNotEmpty("   "); got != nil {
		t.Fatalf("expected blank string to return nil, got %q", *got)
	}
	got := StringPtrIfNotEmpty("  mapel  ")
	if got == nil || *got != "mapel" {
		t.Fatalf("expected trimmed pointer value, got %#v", got)
	}
}
