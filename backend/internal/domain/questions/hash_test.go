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

func TestOptionalContentFingerprintHelpers(t *testing.T) {
	if h := HashContentValue(nil); h != "" {
		t.Errorf("expected nil content hash to be empty, got %q", h)
	}
	if n := NormalizeQuestionContentValue(nil); n != "" {
		t.Errorf("expected nil normalized content to be empty, got %q", n)
	}
	content := "  Apa  Ibukota Indonesia?  "
	if HashContentValue(&content) != HashContent(content) {
		t.Errorf("expected optional hash helper to delegate to HashContent")
	}
	if NormalizeQuestionContentValue(&content) != NormalizeQuestionContent(content) {
		t.Errorf("expected optional normalize helper to delegate to NormalizeQuestionContent")
	}
}
