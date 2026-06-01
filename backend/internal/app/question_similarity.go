package app

import (
	"context"

	questiondomain "morfoschools/backend/internal/domain/questions"
)

func NormalizeQuestionContent(s string) string { return questiondomain.NormalizeQuestionContent(s) }

func normalizeQuestionContent(s string) string { return questiondomain.NormalizeQuestionContent(s) }

// findSimilarQuestion returns the (id, content, similarity) of the
// most-similar existing question in the exam, or zero values if no
// match crosses the threshold. Uses pg_trgm similarity() which is
// O(log N) thanks to the GIN index.
//
// threshold range: 0.0 (everything matches) → 1.0 (exact). Recommended:
//   - 0.95+ : near-certain duplicate, hard block
//   - 0.85+ : probable duplicate, return as warning
//   - 0.70+ : possible paraphrase, surface for AI review
func findSimilarQuestion(
	ctx context.Context, db dbExecer, examID, normalized string, threshold float64,
) (id, content string, similarity float64, found bool) {
	if normalized == "" || examID == "" {
		return "", "", 0, false
	}
	row := db.QueryRowContext(ctx, `
		SELECT id::text, content, similarity(content_normalized, $1) AS sim
		  FROM exam_questions
		 WHERE exam_id = $2
		   AND content_normalized % $1
		   AND similarity(content_normalized, $1) >= $3
		 ORDER BY sim DESC
		 LIMIT 1`,
		normalized, examID, threshold,
	)
	var sim float64
	err := row.Scan(&id, &content, &sim)
	if err != nil {
		return "", "", 0, false
	}
	return id, content, sim, true
}

// findSimilarQuestionsTopK returns up to k questions ordered by
// similarity descending. Used by the AI tool find_similar_questions
// so the model can scan top candidates before proposing.
type SimilarQuestionHit struct {
	ID         string  `json:"id"`
	Content    string  `json:"content"`
	Similarity float64 `json:"similarity"`
	SortOrder  int     `json:"sortOrder"`
}

func findSimilarQuestionsTopK(
	ctx context.Context, db dbExecer, examID, normalized string, threshold float64, k int,
) ([]SimilarQuestionHit, error) {
	if normalized == "" || examID == "" {
		return nil, nil
	}
	if k <= 0 || k > 20 {
		k = 5
	}
	rows, err := db.QueryContext(ctx, `
		SELECT id::text, content, similarity(content_normalized, $1) AS sim, sort_order
		  FROM exam_questions
		 WHERE exam_id = $2
		   AND content_normalized % $1
		   AND similarity(content_normalized, $1) >= $3
		 ORDER BY sim DESC
		 LIMIT $4`,
		normalized, examID, threshold, k,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SimilarQuestionHit
	for rows.Next() {
		var hit SimilarQuestionHit
		if err := rows.Scan(&hit.ID, &hit.Content, &hit.Similarity, &hit.SortOrder); err != nil {
			continue
		}
		out = append(out, hit)
	}
	return out, nil
}
