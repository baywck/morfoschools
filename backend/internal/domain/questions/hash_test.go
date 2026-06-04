package questions

import "testing"

func TestHashContent_NormalizesWhitespace(t *testing.T) {
	a := HashContent("Apa ibukota Indonesia?")
	b := HashContent("  Apa  ibukota  Indonesia?  ")
	c := HashContent("apa ibukota indonesia?")
	d := HashContent("APA IBUKOTA INDONESIA?")
	if a != b {
		t.Errorf("expected hash to ignore extra whitespace; %q vs %q", a, b)
	}
	if a != c || a != d {
		t.Errorf("expected hash to be case-insensitive; got %q / %q / %q", a, c, d)
	}
}

func TestHashContent_DistinguishesDifferentTexts(t *testing.T) {
	a := HashContent("Apa ibukota Indonesia?")
	b := HashContent("Apa ibukota Malaysia?")
	if a == b {
		t.Errorf("expected different content to hash differently")
	}
}

func TestHashContent_EmptyStringReturnsEmpty(t *testing.T) {
	if h := HashContent(""); h != "" {
		t.Errorf("expected empty hash for empty input, got %q", h)
	}
	if h := HashContent("   "); h != "" {
		t.Errorf("expected empty hash for whitespace-only input, got %q", h)
	}
}
