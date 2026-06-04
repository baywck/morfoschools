package identity

import (
	"strings"
	"testing"
)

func TestArchivedEmailFormat(t *testing.T) {
	got := ArchivedEmailFor("user-123")
	if !strings.HasPrefix(got, "archived+user-123@") {
		t.Fatalf("unexpected archived email prefix: %q", got)
	}
	if !IsArchivedEmail(got) {
		t.Fatalf("archived email should be detected: %q", got)
	}
}

func TestArchivedEmailUniquePerUser(t *testing.T) {
	if ArchivedEmailFor("u1") == ArchivedEmailFor("u2") {
		t.Fatalf("archived email must embed user id to avoid collisions")
	}
}

func TestIsArchivedEmail(t *testing.T) {
	if IsArchivedEmail("teacher@example.com") {
		t.Fatalf("real email must not be classified as archived")
	}
	if !IsArchivedEmail("archived+u1@archived.morfoschools.local") {
		t.Fatalf("synthetic archived email should be detected")
	}
}
