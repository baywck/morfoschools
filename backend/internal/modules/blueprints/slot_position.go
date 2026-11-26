package blueprints

import "context"

// ItemOrderBy is THE canonical display order for exam items (matches the
// canvas's list-questions ordering). The teacher-facing item number is the
// 1-based ordinal of a row in this order. sort_order alone is NOT unique
// (section-scoped manual creates vs exam-wide appends), so every position
// lookup and numbered listing must use this same ORDER BY + ordinal.
const ItemOrderBy = `COALESCE(q.section_id::text, ''), q.sort_order, q.id`

// HasKisiSpec is THE canonical SQL predicate for "this exam_questions row
// carries kisi-kisi spec" (i.e. it is a numbered blueprint item, not a bare
// content question). Aliased as `q`. Keep every caller on this one definition
// so coverage counts, lock checks, and delete semantics can never disagree.
//
// The column set mirrors the read model's `slot` projection
// (questions_read_handler.go) exactly: if the UI shows a row as a kisi-kisi
// item, deleting its question must preserve the row — and vice versa. Any
// authored spec field counts; this deliberately errs toward preserving data.
const HasKisiSpec = `(q.cp_element_id IS NOT NULL OR q.elemen_cp IS NOT NULL
	 OR q.tujuan_pembelajaran IS NOT NULL OR q.materi_pokok IS NOT NULL
	 OR q.indikator_soal IS NOT NULL OR q.cognitive_level IS NOT NULL
	 OR q.competency_code IS NOT NULL)`

// FindExamBlueprintSlotIDByPosition returns the exam item (question) id at the
// given 0-based ordinal in ItemOrderBy order. ADR-0017: items are
// exam_questions rows; addressing is ordinal, not sort_order equality.
func FindExamBlueprintSlotIDByPosition(ctx context.Context, db Queryer, tenantID, examID string, position int) (string, error) {
	var questionID string
	err := db.QueryRowContext(ctx, `
		SELECT q.id::text
		  FROM exam_questions q
		 WHERE (NULLIF($1,'')::uuid IS NULL OR q.tenant_id=NULLIF($1,'')::uuid)
		   AND q.exam_id=$2
		 ORDER BY `+ItemOrderBy+`
		 OFFSET $3 LIMIT 1`, tenantID, examID, position).Scan(&questionID)
	return questionID, err
}
