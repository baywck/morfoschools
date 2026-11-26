package exams

import (
	"context"

	questionsdomain "morfoschools/backend/internal/domain/questions"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

// ExamCompleteness summarizes a single-round-trip completeness scan over an
// exam's item rows (ADR-0017). Item numbers are 1-based display positions in
// sort_order (matching the number teachers see).
type ExamCompleteness struct {
	Total             int
	ContentCompatible int   // rows with publishable content
	IncompleteContent []int // 1-based item numbers lacking publishable content
	IncompleteSpec    []int // 1-based item numbers lacking a complete kisi-kisi spec
}

// LoadExamCompleteness scans every item row once and computes content/spec
// completeness in Go (reusing domain rules), avoiding a stored flag.
func LoadExamCompleteness(ctx context.Context, db Queryer, tenantID, examID string) (ExamCompleteness, error) {
	var out ExamCompleteness
	// Counts come from the live option rows (same source the list endpoint
	// uses) so the publish gate and the UI badges can never disagree; item
	// numbers are ordinals in the shared ItemOrderBy display order.
	rows, err := db.QueryContext(ctx, `
		SELECT q.question_type, q.content,
		       COALESCE(o.cnt, 0) AS option_count, COALESCE(o.correct, 0) AS correct_count,
		       COALESCE(q.elemen_cp, ''), COALESCE(q.tujuan_pembelajaran, ''),
		       COALESCE(q.indikator_soal, ''), COALESCE(q.indikator, ''),
		       COALESCE(q.cognitive_level, '')
		  FROM exam_questions q
		  LEFT JOIN (
		      SELECT question_id, COUNT(*) AS cnt,
		             COUNT(*) FILTER (WHERE is_correct) AS correct
		        FROM exam_question_options
		       GROUP BY question_id
		  ) o ON o.question_id = q.id
		 WHERE q.exam_id = $1 AND q.tenant_id = $2
		 ORDER BY `+blueprintsmodule.ItemOrderBy,
		examID, tenantID,
	)
	if err != nil {
		return out, err
	}
	defer rows.Close()

	num := 0
	for rows.Next() {
		num++
		var (
			qType, content                         string
			optionCount, correctCount              int
			elemenCP, tujuan, indikatorSoal, indik string
			cognitiveLevel                         string
		)
		if err := rows.Scan(
			&qType, &content, &optionCount, &correctCount,
			&elemenCP, &tujuan, &indikatorSoal, &indik, &cognitiveLevel,
		); err != nil {
			return out, err
		}
		out.Total++
		if questionsdomain.ContentComplete(questionsdomain.ContentInput{
			QuestionType: qType,
			Content:      content,
			OptionCount:  optionCount,
			CorrectCount: correctCount,
		}) {
			out.ContentCompatible++
		} else {
			out.IncompleteContent = append(out.IncompleteContent, num)
		}
		if !questionsdomain.SpecComplete(questionsdomain.SpecInput{
			ElemenCP:           elemenCP,
			TujuanPembelajaran: tujuan,
			IndikatorSoal:      indikatorSoal,
			Indikator:          indik,
			CognitiveLevel:     cognitiveLevel,
		}) {
			out.IncompleteSpec = append(out.IncompleteSpec, num)
		}
	}
	return out, rows.Err()
}
