package exams

// Live smoke for the AI question mutations against a real Postgres. Runs only
// when AISMOKE_DSN is set; creates its own scratch exam and deletes it after.

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

func TestLiveSmokeCreateQuestionsWithoutKisiKisi(t *testing.T) {
	dsn := os.Getenv("AISMOKE_DSN")
	if dsn == "" {
		t.Skip("AISMOKE_DSN not set")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	var tenantID, actorID string
	if err := db.QueryRowContext(ctx,
		`SELECT t.id::text, u.id::text FROM tenants t, users u
		  WHERE u.id IN (SELECT owner_user_id FROM exams WHERE tenant_id = t.id) LIMIT 1`,
	).Scan(&tenantID, &actorID); err != nil {
		t.Fatalf("no seeded tenant/teacher: %v", err)
	}
	audit := blueprintsmodule.AIAudit{TenantID: tenantID, ActorID: actorID, SessionID: "smoke", ToolCallID: "smoke-1", RequestID: "smoke"}

	examID, err := CreateExamByAI(ctx, db, AICreateExamInput{
		TenantID: tenantID, ActorID: actorID, Title: "SMOKE ai non-kisi", ExamType: "quiz",
		SessionID: "smoke", ToolCallID: "smoke-0", RequestID: "smoke",
	})
	if err != nil {
		t.Fatalf("create exam: %v", err)
	}
	defer db.ExecContext(ctx, `DELETE FROM exams WHERE id = $1`, examID)
	defer db.ExecContext(ctx, `DELETE FROM stimuli WHERE parent_exam_id = $1`, examID)

	n, err := CreateQuestionsByAI(ctx, db, examID, []AIQuestionCreate{
		{
			QuestionType: "multiple_choice", Content: "SMOKE: Berapakah 2+2?", Points: 5,
			Options:  []OptionReplacement{{Content: "3"}, {Content: "4", IsCorrect: true}, {Content: "5"}},
			Stimulus: &AIStimulus{Title: "Data Smoke", Content: "Tabel tabungan ..."},
		},
		{
			QuestionType: "essay", Content: "SMOKE: Jelaskan fotosintesis.", Points: 10,
			Explanation: "Pedoman: cahaya 5, klorofil 5",
		},
	}, audit)
	if err != nil {
		t.Fatalf("create questions: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2 created, got %d", n)
	}

	items, err := ListExamItemsForAI(ctx, db, tenantID, examID)
	if err != nil {
		t.Fatalf("list items: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	mc := items[0]
	if mc.QuestionType != "multiple_choice" || len(mc.Options) != 3 || !mc.Options[1].IsCorrect {
		t.Fatalf("MC row wrong: %+v", mc)
	}
	if mc.StimulusID == "" || mc.StimulusTitle != "Data Smoke" {
		t.Fatalf("stimulus not attached: %+v", mc)
	}
	if items[1].QuestionType != "essay" || items[1].Explanation == "" {
		t.Fatalf("essay row wrong: %+v", items[1])
	}
	// Spec columns must be NULL (content-only rows) → SpecComplete false is fine;
	// verify via raw column check.
	var elemenCP sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT elemen_cp FROM exam_questions WHERE id = $1`, mc.ID).Scan(&elemenCP); err != nil {
		t.Fatal(err)
	}
	if elemenCP.Valid {
		t.Fatalf("expected NULL spec column, got %q", elemenCP.String)
	}

	// Content write on an existing row (overwrite path) also against live DB.
	if err := WriteQuestionsByAI(ctx, db, examID, []AIQuestionWrite{{
		QuestionID: items[1].ID, Content: "SMOKE: Jelaskan respirasi.", Explanation: "Pedoman baru",
	}}, audit); err != nil {
		t.Fatalf("write question: %v", err)
	}

	// Grouping ABSORBS a member's per-question stimulus (items[0] carries one):
	// the shared group stimulus replaces it, satisfying the DB constraint
	// exam_questions_stimulus_xor_group_chk instead of deadlocking the model.
	groupID, absorbed, err := GroupQuestionsByAI(ctx, db, examID, []string{items[0].ID, items[1].ID},
		AIStimulus{Title: "Teks Smoke", Content: "Bacaan bersama ..."}, audit)
	if err != nil {
		t.Fatalf("group questions: %v", err)
	}
	if absorbed != 1 {
		t.Fatalf("expected 1 absorbed per-item stimulus, got %d", absorbed)
	}
	items, err = ListExamItemsForAI(ctx, db, tenantID, examID)
	if err != nil || len(items) != 2 {
		t.Fatalf("relist after group: %v (%d items)", err, len(items))
	}
	for _, it := range items {
		if it.GroupID != groupID || it.GroupTitle != "Teks Smoke" {
			t.Fatalf("group not attached: %+v", it)
		}
		if it.StimulusID != "" {
			t.Fatalf("per-item stimulus must be cleared on group members: %+v", it)
		}
	}

	// A standalone row that still carries its own stimulus must not be moved
	// into a group by the UI path either — typed error, not a raw 23514.
	stimRowID, err := CreateQuestionsByAI(ctx, db, examID, []AIQuestionCreate{
		{QuestionType: "short_answer", Content: "SMOKE: Ibukota Indonesia?", CorrectAnswer: "Jakarta", Points: 5,
			Stimulus: &AIStimulus{Title: "Peta Smoke", Content: "Peta ..."}},
	}, audit)
	if err != nil || stimRowID != 1 {
		t.Fatalf("create standalone stimulus question: %v", err)
	}
	items, err = ListExamItemsForAI(ctx, db, tenantID, examID)
	if err != nil || len(items) != 3 {
		t.Fatalf("relist: %v (%d items)", err, len(items))
	}
	standalone := items[2].ID

	if _, err := MoveQuestion(ctx, db, MoveQuestionInput{
		TenantID: tenantID, QuestionID: standalone, GroupID: &groupID,
	}); err == nil || !errors.Is(err, ErrStimulusGroupConflict) {
		t.Fatalf("expected ErrStimulusGroupConflict, got %v", err)
	}

	// Deleting a bare content question (no kisi-kisi spec) removes the row.
	outcome, err := DeleteQuestionContent(ctx, db, tenantID, standalone)
	if err != nil || outcome != DeleteOutcomeRowDeleted {
		t.Fatalf("spec-less delete: outcome=%q err=%v", outcome, err)
	}
	if items, err := ListExamItemsForAI(ctx, db, tenantID, examID); err != nil || len(items) != 2 {
		t.Fatalf("row should be gone: %v (%d items)", err, len(items))
	}
}

// Deleting a question that belongs to a kisi-kisi item must keep the numbered
// slot (spec) and only strip the authored content + options.
func TestLiveSmokeDeleteQuestionKeepsKisiKisiSlot(t *testing.T) {
	dsn := os.Getenv("AISMOKE_DSN")
	if dsn == "" {
		t.Skip("AISMOKE_DSN not set")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	var tenantID, actorID string
	if err := db.QueryRowContext(ctx,
		`SELECT t.id::text, u.id::text FROM tenants t, users u
		  WHERE u.id IN (SELECT owner_user_id FROM exams WHERE tenant_id = t.id) LIMIT 1`,
	).Scan(&tenantID, &actorID); err != nil {
		t.Fatalf("no seeded tenant/teacher: %v", err)
	}
	audit := blueprintsmodule.AIAudit{TenantID: tenantID, ActorID: actorID, SessionID: "smoke", ToolCallID: "smoke-del", RequestID: "smoke"}
	examID, err := CreateExamByAI(ctx, db, AICreateExamInput{
		TenantID: tenantID, ActorID: actorID, Title: "SMOKE delete keeps slot", ExamType: "quiz",
		SessionID: "smoke", ToolCallID: "smoke-del-0", RequestID: "smoke",
	})
	if err != nil {
		t.Fatalf("create exam: %v", err)
	}
	defer db.ExecContext(ctx, `DELETE FROM exams WHERE id = $1`, examID)

	// A kisi-kisi row (spec) that the teacher then filled with content.
	var sectionID string
	if err := db.QueryRowContext(ctx, `SELECT id::text FROM exam_sections WHERE exam_id = $1`, examID).Scan(&sectionID); err != nil {
		t.Fatal(err)
	}
	var qid string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO exam_questions (tenant_id, exam_id, section_id, question_type, content, points, sort_order,
		    elemen_cp, indikator_soal, cognitive_level, created_by)
		VALUES ($1, $2, $3, 'multiple_choice', 'SMOKE: soal terisi', 5, 0,
		    'Bilangan', 'Disajikan tabel, peserta didik dapat ...', 'C3', $4)
		RETURNING id::text`, tenantID, examID, sectionID, actorID).Scan(&qid); err != nil {
		t.Fatal(err)
	}
	if err := InsertQuestionOptions(ctx, db, tenantID, qid, []OptionReplacement{
		{Content: "A", IsCorrect: true}, {Content: "B"},
	}); err != nil {
		t.Fatal(err)
	}

	outcome, err := DeleteQuestionContent(ctx, db, tenantID, qid)
	if err != nil || outcome != DeleteOutcomeContentCleared {
		t.Fatalf("expected content_cleared, got %q err=%v", outcome, err)
	}
	items, err := ListExamItemsForAI(ctx, db, tenantID, examID)
	if err != nil || len(items) != 1 {
		t.Fatalf("kisi-kisi slot must survive: %v (%d items)", err, len(items))
	}
	if items[0].Content != "" || len(items[0].Options) != 0 {
		t.Fatalf("content/options must be cleared: %+v", items[0])
	}
	if items[0].Points != 5 || items[0].IndikatorSoal == "" || items[0].CognitiveLevel != "C3" {
		t.Fatalf("spec must be preserved: %+v", items[0])
	}
	var correctCount int
	if err := db.QueryRowContext(ctx, `SELECT correct_count FROM exam_questions WHERE id = $1`, qid).Scan(&correctCount); err != nil {
		t.Fatal(err)
	}
	if correctCount != 0 {
		t.Fatalf("correct_count trigger should be back to 0, got %d", correctCount)
	}
	_ = audit
}
