package exams

import "context"

// NextSectionPosition returns MAX over both display_order in groups
// (same section) and sort_order in standalone questions (same
// section, group_id IS NULL), then +1. Use this when creating a new
// group OR a standalone question inside a section.
func NextSectionPosition(ctx context.Context, db Queryer, sectionID string) int {
	if sectionID == "" {
		return 0
	}
	var pos int
	_ = db.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(pos), -1) + 1 FROM (
			SELECT display_order AS pos
			  FROM exam_question_groups
			 WHERE section_id = $1
			UNION ALL
			SELECT sort_order AS pos
			  FROM exam_questions
			 WHERE section_id = $1 AND group_id IS NULL
		) t`, sectionID,
	).Scan(&pos)
	return pos
}

// NextGroupPosition returns MAX(sort_order) + 1 over questions
// belonging to the given group. Use when inserting a new question
// into an existing group.
func NextGroupPosition(ctx context.Context, db Queryer, groupID string) int {
	if groupID == "" {
		return 0
	}
	var pos int
	_ = db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(sort_order), -1) + 1 FROM exam_questions WHERE group_id = $1`,
		groupID,
	).Scan(&pos)
	return pos
}

// NextExamPosition is the legacy fallback for the rare case of a
// section-less standalone question (pre-migration data). Computes
// MAX(sort_order)+1 across the entire exam.
func NextExamPosition(ctx context.Context, db Queryer, examID string) int {
	if examID == "" {
		return 0
	}
	var pos int
	_ = db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(sort_order), -1) + 1 FROM exam_questions WHERE exam_id = $1`,
		examID,
	).Scan(&pos)
	return pos
}

// ResolveQuestionPosition returns the proper sort_order for a new
// question based on its container hierarchy:
//   - If groupID set: scoped to that group
//   - Else if sectionID set: section-unified (groups + standalones)
//   - Else: exam-wide fallback
func ResolveQuestionPosition(ctx context.Context, db Queryer, examID, sectionID, groupID string) int {
	if groupID != "" {
		return NextGroupPosition(ctx, db, groupID)
	}
	if sectionID != "" {
		return NextSectionPosition(ctx, db, sectionID)
	}
	return NextExamPosition(ctx, db, examID)
}
