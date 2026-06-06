package blueprint

import (
	"context"
	"testing"
	"time"
)

func TestAgentReviseDraftPersistsRevisedLedger(t *testing.T) {
	entry := NewTenantDraftEntry("tenant-1", "session-1", "exam-1", []SlotDraft{{Position: 6, CapaianPembelajaran: "CP", ElemenCP: "Menyimak", TujuanPembelajaran: "TP", MateriPokok: "Materi", CognitiveLevel: "C4", IndikatorSoal: "Indikator", QuestionType: "multiple_choice", Points: 1}}, DraftSourceAssistant, time.Now().UTC())
	store := &draftTestStore{ledger: DraftLedger{Version: 1, Entries: []DraftEntry{entry}}}
	agent := New(Deps{Policy: DefaultPolicy, Store: store, LLM: draftTestLLM{}})
	resp, err := agent.Handle(context.Background(), Request{TenantID: "tenant-1", SessionID: "session-1", ExamID: "exam-1", Route: "/app/exams/exam-1/kisi-kisi", Message: "revisi draft slot 1: ubah level kognitif menjadi C6 dan bentuk soal essay"})
	if err != nil {
		t.Fatal(err)
	}
	if store.saved.Status != DraftStatusActive || store.saved.Source != DraftSourceRevised {
		t.Fatalf("saved entry = %#v", store.saved)
	}
	if got := store.saved.Slots[0].Position; got != 6 {
		t.Fatalf("position = %d, want mapped actual position 6", got)
	}
	if got := store.saved.Slots[0].CognitiveLevel; got != "C6" {
		t.Fatalf("level = %s", got)
	}
	if got := store.saved.Slots[0].QuestionType; got != "essay" {
		t.Fatalf("questionType = %s", got)
	}
	if resp.Message.Content == "" {
		t.Fatal("empty response")
	}
}
