package exams

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	questionsdomain "morfoschools/backend/internal/domain/questions"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

type AICreateExamInput struct {
	TenantID   string
	ActorID    string
	Title      string
	SubjectID  string
	GradeLevel string
	ExamType   string
	SessionID  string
	ToolCallID string
	RequestID  string
}

// CreateExamByAI owns exam + default section + blueprint creation and domain
// audit in one transaction. Input is already selected by an LLM tool call;
// this service performs no semantic inference.
func CreateExamByAI(ctx context.Context, db *sql.DB, in AICreateExamInput) (string, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var examID string
	if err = tx.QueryRowContext(ctx, `
		INSERT INTO exams (tenant_id, title, subject_id, grade_level, exam_type,
		    max_score, passing_score, created_by, owner_user_id, status, uses_kisi_kisi)
		VALUES ($1, $2, NULLIF($3,'')::uuid, NULLIF($4,''), $5,
		    100, 70, $6, $6, 'draft', true)
		RETURNING id::text`,
		in.TenantID, in.Title, in.SubjectID, in.GradeLevel, in.ExamType, in.ActorID,
	).Scan(&examID); err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO exam_sections (tenant_id, exam_id, title, sort_order) VALUES ($1, $2, 'Section 1', 0)`, in.TenantID, examID); err != nil {
		return "", err
	}
	if _, err = blueprintsmodule.EnsureExamBlueprint(ctx, tx, in.TenantID, examID); err != nil {
		return "", err
	}
	metadata, _ := json.Marshal(map[string]string{"sessionId": in.SessionID, "toolCallId": in.ToolCallID})
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO audit_events (tenant_id, actor_id, actor_type, action, resource_type, resource_id, metadata, request_id)
		VALUES ($1, $2, 'ai_agent', 'exam.created', 'exam', $3, $4::jsonb, NULLIF($5, ''))`,
		in.TenantID, in.ActorID, examID, string(metadata), in.RequestID); err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return examID, nil
}

// AIItemOption is one answer option as the AI tools see it.
type AIItemOption struct {
	Content   string
	IsCorrect bool
}

// AIQuestionItem is one exam item (ADR-0017 row) in canonical display order.
// The item's teacher-facing number is its 1-based index in the returned slice
// (ItemOrderBy ordinal) — never sort_order.
type AIQuestionItem struct {
	ID             string
	SectionID      string
	GroupID        string
	GroupTitle     string
	StimulusID     string
	StimulusTitle  string
	QuestionType   string
	Content        string
	ContentHash    string
	Points         float64
	CognitiveLevel string
	IndikatorSoal  string
	Explanation    string
	CorrectAnswer  string
	Options        []AIItemOption
}

// ListExamItemsForAI loads every item of an exam (content + options + the spec
// fields the question tools show), ordered by the shared ItemOrderBy. Two
// queries total regardless of item count.
func ListExamItemsForAI(ctx context.Context, db Queryer, tenantID, examID string) ([]AIQuestionItem, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT q.id::text, COALESCE(q.section_id::text, ''), COALESCE(q.group_id::text, ''),
		       COALESCE(g.stimulus_title_snapshot, ''),
		       COALESCE(q.stimulus_id::text, ''), COALESCE(st.title, ''),
		       q.question_type, q.content, COALESCE(q.content_hash, ''),
		       q.points, COALESCE(q.cognitive_level, ''), COALESCE(q.indikator_soal, ''),
		       COALESCE(q.explanation, ''), COALESCE(q.correct_answer, '')
		  FROM exam_questions q
		  LEFT JOIN exam_question_groups g ON g.id = q.group_id
		  LEFT JOIN stimuli st ON st.id = q.stimulus_id
		 WHERE q.exam_id = $1 AND q.tenant_id = NULLIF($2, '')::uuid
		 ORDER BY `+blueprintsmodule.ItemOrderBy,
		examID, tenantID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]AIQuestionItem, 0)
	index := map[string]int{}
	for rows.Next() {
		var it AIQuestionItem
		if err := rows.Scan(&it.ID, &it.SectionID, &it.GroupID, &it.GroupTitle,
			&it.StimulusID, &it.StimulusTitle,
			&it.QuestionType, &it.Content, &it.ContentHash,
			&it.Points, &it.CognitiveLevel, &it.IndikatorSoal, &it.Explanation, &it.CorrectAnswer); err != nil {
			return nil, err
		}
		index[it.ID] = len(items)
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	optRows, err := db.QueryContext(ctx, `
		SELECT o.question_id::text, o.content, o.is_correct
		  FROM exam_question_options o
		  JOIN exam_questions q ON q.id = o.question_id
		 WHERE q.exam_id = $1 AND q.tenant_id = NULLIF($2, '')::uuid
		 ORDER BY o.question_id, o.sort_order`,
		examID, tenantID,
	)
	if err != nil {
		return nil, err
	}
	defer optRows.Close()
	for optRows.Next() {
		var qid string
		var opt AIItemOption
		if err := optRows.Scan(&qid, &opt.Content, &opt.IsCorrect); err != nil {
			return nil, err
		}
		if i, ok := index[qid]; ok {
			items[i].Options = append(items[i].Options, opt)
		}
	}
	return items, optRows.Err()
}

// AIQuestionWrite fills or replaces the CONTENT side of one existing item row.
// Spec columns (kisi-kisi) are never touched here — the blueprint tools own
// them. Empty CorrectAnswer/Explanation clear the column. A non-nil Stimulus
// creates an exam-scoped stimulus and points the row at it (grouped rows are
// refused: stimulus-XOR-group, same invariant as the HTTP question handlers).
type AIQuestionWrite struct {
	QuestionID    string
	Content       string
	CorrectAnswer string
	Explanation   string
	Stimulus      *AIStimulus
	Options       []OptionReplacement
}

// WriteQuestionsByAI persists a validated batch of content writes in ONE
// transaction (a teacher set is 30–70 items; per-item transactions would be
// both slow and non-atomic). Callers must have validated each payload with
// questionsdomain.ValidatePayload against the row's question_type.
func WriteQuestionsByAI(ctx context.Context, db *sql.DB, examID string, writes []AIQuestionWrite, audit blueprintsmodule.AIAudit) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, w := range writes {
		res, err := tx.ExecContext(ctx, `
			UPDATE exam_questions
			   SET content = $1, content_hash = $2, content_normalized = $3,
			       correct_answer = NULLIF($4, ''), explanation = NULLIF($5, ''),
			       updated_at = now()
			 WHERE id = $6 AND exam_id = $7 AND tenant_id = NULLIF($8, '')::uuid`,
			w.Content, questionsdomain.HashContent(w.Content), questionsdomain.NormalizeQuestionContent(w.Content),
			w.CorrectAnswer, w.Explanation, w.QuestionID, examID, audit.TenantID,
		)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("item %s tidak ditemukan pada exam ini", w.QuestionID)
		}
		if err := ReplaceQuestionOptions(ctx, tx, audit.TenantID, w.QuestionID, w.Options); err != nil {
			return err
		}
		if w.Stimulus != nil {
			var stimulusID string
			if err := tx.QueryRowContext(ctx, `
				INSERT INTO stimuli (tenant_id, owner_user_id, type, title, content, source, lifecycle, parent_exam_id)
				VALUES (NULLIF($1, '')::uuid, $2, 'text', $3, $4, NULLIF($5, ''), 'exam_scoped', $6)
				RETURNING id::text`,
				audit.TenantID, audit.ActorID, w.Stimulus.Title, w.Stimulus.Content, w.Stimulus.Source, examID,
			).Scan(&stimulusID); err != nil {
				return err
			}
			// ponytail: a replaced exam-scoped stimulus is left orphaned (no
			// usage trigger on questions); teachers can archive it in the UI.
			res, err := tx.ExecContext(ctx, `
				UPDATE exam_questions SET stimulus_id = $1, updated_at = now()
				 WHERE id = $2 AND exam_id = $3 AND tenant_id = NULLIF($4, '')::uuid AND group_id IS NULL`,
				stimulusID, w.QuestionID, examID, audit.TenantID,
			)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return fmt.Errorf("item %s tergabung dalam grup; stimulus per-soal tidak bisa dipakai bersamaan dengan grup", w.QuestionID)
			}
		}
	}
	metadata, _ := json.Marshal(map[string]any{"sessionId": audit.SessionID, "toolCallId": audit.ToolCallID, "count": len(writes)})
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO audit_events (tenant_id, actor_id, actor_type, action, resource_type, resource_id, metadata, request_id)
		VALUES (NULLIF($1, '')::uuid, $2, 'ai_agent', 'exam.questions.ai_written', 'exam', $3, $4::jsonb, NULLIF($5, ''))`,
		audit.TenantID, audit.ActorID, examID, string(metadata), audit.RequestID); err != nil {
		return err
	}
	return tx.Commit()
}

// AIQuestionCreate is one brand-new content-bearing question row (no kisi-kisi
// spec — ADR-0017 allows content-only rows; spec columns stay NULL).
type AIQuestionCreate struct {
	QuestionType  string
	Content       string
	CorrectAnswer string
	Explanation   string
	Points        float64
	Stimulus      *AIStimulus
	Options       []OptionReplacement
}

// CreateQuestionsByAI appends validated content-only question rows to the
// exam's first section in one transaction, for teachers who author questions
// directly without a kisi-kisi. Positions come from the section-unified
// allocator, matching manual creates.
func CreateQuestionsByAI(ctx context.Context, db *sql.DB, examID string, creates []AIQuestionCreate, audit blueprintsmodule.AIAudit) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	sectionID, err := FirstSectionID(ctx, tx, audit.TenantID, examID)
	if err != nil {
		return 0, fmt.Errorf("exam ini belum punya section: %w", err)
	}
	position := NextSectionPosition(ctx, tx, sectionID)
	for _, c := range creates {
		stimulusID := ""
		if c.Stimulus != nil {
			if err := tx.QueryRowContext(ctx, `
				INSERT INTO stimuli (tenant_id, owner_user_id, type, title, content, source, lifecycle, parent_exam_id)
				VALUES (NULLIF($1, '')::uuid, $2, 'text', $3, $4, NULLIF($5, ''), 'exam_scoped', $6)
				RETURNING id::text`,
				audit.TenantID, audit.ActorID, c.Stimulus.Title, c.Stimulus.Content, c.Stimulus.Source, examID,
			).Scan(&stimulusID); err != nil {
				return 0, err
			}
		}
		questionID, err := InsertQuestion(ctx, tx, CreateQuestionRow{
			TenantID: audit.TenantID, ExamID: examID, SectionID: sectionID,
			QuestionType: c.QuestionType, Content: c.Content,
			Explanation: c.Explanation, CorrectAnswer: c.CorrectAnswer,
			Points: c.Points, SortOrder: position, ScoringMode: "correct_all",
			ContentHash: questionsdomain.HashContent(c.Content),
			ContentNorm: questionsdomain.NormalizeQuestionContent(c.Content),
			CreatedBy:   audit.ActorID, StimulusID: stimulusID,
		})
		if err != nil {
			return 0, err
		}
		position++
		if err := InsertQuestionOptions(ctx, tx, audit.TenantID, questionID, c.Options); err != nil {
			return 0, err
		}
	}
	metadata, _ := json.Marshal(map[string]any{"sessionId": audit.SessionID, "toolCallId": audit.ToolCallID, "count": len(creates)})
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO audit_events (tenant_id, actor_id, actor_type, action, resource_type, resource_id, metadata, request_id)
		VALUES (NULLIF($1, '')::uuid, $2, 'ai_agent', 'exam.questions.ai_created', 'exam', $3, $4::jsonb, NULLIF($5, ''))`,
		audit.TenantID, audit.ActorID, examID, string(metadata), audit.RequestID); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return len(creates), nil
}

// AIStimulus is the shared reading/data passage a question group renders once.
type AIStimulus struct {
	Title   string
	Content string
	Source  string
}

// GroupQuestionsByAI creates an exam-scoped stimulus + a stimulus question
// group and attaches the given (ungrouped) question rows to it, all in one
// transaction. Mirrors HandleCreateQuestionGroup semantics: snapshot title/body
// frozen at create time, display_order from the section-unified position space.
// Member sort_order is left untouched, so teacher-facing numbering is stable.
//
// A member's own stimulus_id is CLEARED (absorbed): the group's shared stimulus
// replaces it, which is what the caller asked for and is the only state the DB
// check constraint exam_questions_stimulus_xor_group_chk allows. The count of
// absorbed stimuli is returned so the caller can report it.
func GroupQuestionsByAI(ctx context.Context, db *sql.DB, examID string, questionIDs []string, stim AIStimulus, audit blueprintsmodule.AIAudit) (groupID string, absorbed int, err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", 0, err
	}
	defer tx.Rollback()
	// Re-validate membership inside the tx (the tool layer pre-checks against a
	// snapshot that may have gone stale): all rows exist in this exam+tenant,
	// are ungrouped, and share one section.
	var count, sections int
	var sectionID string
	if err = tx.QueryRowContext(ctx, `
		SELECT COUNT(*), COUNT(DISTINCT COALESCE(section_id::text, '')), COALESCE(MIN(section_id::text), ''),
		       COUNT(*) FILTER (WHERE stimulus_id IS NOT NULL)
		  FROM exam_questions
		 WHERE id = ANY($1::uuid[]) AND exam_id = $2 AND tenant_id = NULLIF($3, '')::uuid
		   AND group_id IS NULL`,
		questionIDs, examID, audit.TenantID,
	).Scan(&count, &sections, &sectionID, &absorbed); err != nil {
		return "", 0, err
	}
	if count != len(questionIDs) {
		return "", 0, fmt.Errorf("sebagian soal tidak ditemukan atau sudah tergabung dalam grup lain")
	}
	if sections != 1 {
		return "", 0, fmt.Errorf("soal-soal target berada di section berbeda dan tidak bisa digabung dalam satu grup")
	}
	var stimulusID string
	if err = tx.QueryRowContext(ctx, `
		INSERT INTO stimuli (tenant_id, owner_user_id, type, title, content, source, lifecycle, parent_exam_id)
		VALUES (NULLIF($1, '')::uuid, $2, 'text', $3, $4, NULLIF($5, ''), 'exam_scoped', $6)
		RETURNING id::text`,
		audit.TenantID, audit.ActorID, stim.Title, stim.Content, stim.Source, examID,
	).Scan(&stimulusID); err != nil {
		return "", 0, err
	}
	displayOrder := NextSectionPosition(ctx, tx, sectionID)
	if err = tx.QueryRowContext(ctx, `
		INSERT INTO exam_question_groups (
		    tenant_id, exam_id, section_id, stimulus_id,
		    stimulus_title_snapshot, stimulus_body_snapshot, group_type, display_order)
		VALUES (NULLIF($1, '')::uuid, $2, NULLIF($3, '')::uuid, $4, $5, $6, 'stimulus', $7)
		RETURNING id::text`,
		audit.TenantID, examID, sectionID, stimulusID, stim.Title, stim.Content, displayOrder,
	).Scan(&groupID); err != nil {
		return "", 0, err
	}
	// stimulus_id = NULL: the group's shared stimulus takes over (XOR constraint).
	// ponytail: the replaced exam-scoped stimulus row is left orphaned; teachers
	// can archive it from the stimulus library.
	if _, err = tx.ExecContext(ctx, `
		UPDATE exam_questions SET group_id = $1, stimulus_id = NULL, updated_at = now()
		 WHERE id = ANY($2::uuid[]) AND exam_id = $3 AND tenant_id = NULLIF($4, '')::uuid`,
		groupID, questionIDs, examID, audit.TenantID,
	); err != nil {
		return "", 0, err
	}
	metadata, _ := json.Marshal(map[string]any{"sessionId": audit.SessionID, "toolCallId": audit.ToolCallID, "count": len(questionIDs), "stimulusId": stimulusID, "absorbedStimuli": absorbed})
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO audit_events (tenant_id, actor_id, actor_type, action, resource_type, resource_id, metadata, request_id)
		VALUES (NULLIF($1, '')::uuid, $2, 'ai_agent', 'exam.questions.ai_grouped', 'exam_question_group', $3, $4::jsonb, NULLIF($5, ''))`,
		audit.TenantID, audit.ActorID, groupID, string(metadata), audit.RequestID); err != nil {
		return "", 0, err
	}
	if err = tx.Commit(); err != nil {
		return "", 0, err
	}
	return groupID, absorbed, nil
}
