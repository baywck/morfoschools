package exams

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"hash/fnv"
	"math/rand"
)

// The paper is the frozen copy of what one student sees, built once when the
// attempt starts and stored on exam_attempts.paper.
//
// It exists for two reasons, and both are load-bearing:
//   - Correctness. A published exam is still editable by its author, so
//     without a snapshot a teacher's edit would rewrite the paper underneath
//     a student who is midway through it.
//   - Cost. Resuming or refreshing then reads a single row instead of
//     re-running a four-table join with nested aggregation. That is what
//     makes a thousand concurrent students cheap.
//
// Nothing here may carry the answer key. PaperOption has no is_correct and no
// points_weight; PaperQuestion has no correct_answer and no explanation.
// TestPaperNeverLeaksAnswerKey guards that by marshalling a paper built from
// fully-keyed rows and asserting the key never appears.

type PaperOption struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

type PaperQuestion struct {
	ID           string  `json:"id"`
	Number       int     `json:"number"`
	QuestionType string  `json:"questionType"`
	Content      string  `json:"content"`
	Points       float64 `json:"points"`
	// CorrectCount tells the UI whether to render radios or checkboxes. It
	// reveals how many options are right, not which — the same thing a paper
	// exam prints as "pilih dua jawaban".
	CorrectCount int           `json:"correctCount"`
	Options      []PaperOption `json:"options,omitempty"`
}

type PaperGroup struct {
	ID            string          `json:"id"`
	StimulusTitle *string         `json:"stimulusTitle,omitempty"`
	StimulusBody  *string         `json:"stimulusBody,omitempty"`
	Questions     []PaperQuestion `json:"questions"`
}

type PaperSection struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Description *string      `json:"description"`
	Groups      []PaperGroup `json:"groups"`
}

type Paper struct {
	Sections      []PaperSection `json:"sections"`
	QuestionCount int            `json:"questionCount"`
	TotalPoints   float64        `json:"totalPoints"`
}

// paperSourceRow is one question as read from the database, before grouping.
type paperSourceRow struct {
	QuestionID    string
	SectionID     string
	SectionTitle  string
	SectionDesc   *string
	SectionOrder  int
	GroupID       *string
	GroupOrder    int
	StimulusTitle *string
	StimulusBody  *string
	QuestionType  string
	Content       string
	Points        float64
	CorrectCount  int
	SortOrder     int
	Options       []PaperOption
}

// loadPaperRows reads every question of an exam with its options, ordered the
// way the teacher authored it. Options arrive as JSON so one round-trip covers
// the whole paper; is_correct is simply not selected.
func loadPaperRows(ctx context.Context, db Queryer, tenantID, examID string) ([]paperSourceRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT q.id::text,
		       COALESCE(sec.id::text, ''), COALESCE(sec.title, 'Soal'), sec.description,
		       COALESCE(sec.sort_order, 0),
		       q.group_id::text, COALESCE(g.display_order, 0),
		       g.stimulus_title_snapshot, g.stimulus_body_snapshot,
		       q.question_type, q.content, q.points, q.correct_count, q.sort_order,
		       COALESCE((
		           SELECT json_agg(json_build_object('id', o.id, 'content', o.content)
		                           ORDER BY o.sort_order, o.id)
		             FROM exam_question_options o
		            WHERE o.question_id = q.id
		       ), '[]'::json)::text
		  FROM exam_questions q
		  LEFT JOIN exam_sections sec ON sec.id = q.section_id
		  LEFT JOIN exam_question_groups g ON g.id = q.group_id
		 WHERE q.exam_id = $1 AND q.tenant_id = $2
		 ORDER BY COALESCE(sec.sort_order, 0), COALESCE(g.display_order, 0), q.sort_order, q.id`,
		examID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []paperSourceRow
	for rows.Next() {
		var r paperSourceRow
		var optionsJSON string
		if err := rows.Scan(
			&r.QuestionID, &r.SectionID, &r.SectionTitle, &r.SectionDesc, &r.SectionOrder,
			&r.GroupID, &r.GroupOrder, &r.StimulusTitle, &r.StimulusBody,
			&r.QuestionType, &r.Content, &r.Points, &r.CorrectCount, &r.SortOrder,
			&optionsJSON,
		); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(optionsJSON), &r.Options); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// attemptRand seeds a PRNG from the attempt id, so every shuffle is stable
// across reloads for one student and different between students. Shuffling
// once at snapshot time would be enough on its own, but a deterministic seed
// also makes the ordering reproducible when investigating a disputed paper.
func attemptRand(attemptID string) *rand.Rand {
	h := fnv.New64a()
	_, _ = h.Write([]byte(attemptID))
	return rand.New(rand.NewSource(int64(binary.LittleEndian.Uint64(h.Sum(nil))))) //nolint:gosec // not cryptographic
}

// buildPaper assembles the student-facing paper. Questions are shuffled only
// within their group, and groups only within their section: a stimulus and
// the questions that read from it must never be torn apart, and a section
// ordered "warm-up then analysis" must keep that shape.
func buildPaper(rows []paperSourceRow, policy ExamPolicy, attemptID string) Paper {
	rng := attemptRand(attemptID)

	type groupKey struct {
		sectionID string
		groupID   string
	}
	sectionOrder := []string{}
	sections := map[string]*PaperSection{}
	groupOrder := map[string][]groupKey{}
	groups := map[groupKey]*PaperGroup{}

	for _, r := range rows {
		if _, ok := sections[r.SectionID]; !ok {
			sections[r.SectionID] = &PaperSection{ID: r.SectionID, Title: r.SectionTitle, Description: r.SectionDesc}
			sectionOrder = append(sectionOrder, r.SectionID)
		}
		// Ungrouped questions each become their own single-question group, so
		// downstream code has exactly one shape to walk.
		gid := "q:" + r.QuestionID
		if r.GroupID != nil {
			gid = *r.GroupID
		}
		key := groupKey{r.SectionID, gid}
		if _, ok := groups[key]; !ok {
			groups[key] = &PaperGroup{ID: gid, StimulusTitle: r.StimulusTitle, StimulusBody: r.StimulusBody}
			groupOrder[r.SectionID] = append(groupOrder[r.SectionID], key)
		}
		q := PaperQuestion{
			ID:           r.QuestionID,
			QuestionType: r.QuestionType,
			Content:      r.Content,
			Points:       r.Points,
			CorrectCount: r.CorrectCount,
			Options:      r.Options,
		}
		if policy.ShuffleOptions && len(q.Options) > 1 {
			rng.Shuffle(len(q.Options), func(i, j int) { q.Options[i], q.Options[j] = q.Options[j], q.Options[i] })
		}
		groups[key].Questions = append(groups[key].Questions, q)
	}

	paper := Paper{Sections: make([]PaperSection, 0, len(sectionOrder))}
	number := 0
	for _, sid := range sectionOrder {
		keys := groupOrder[sid]
		if policy.ShuffleQuestions && len(keys) > 1 {
			rng.Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
		}
		sec := *sections[sid]
		sec.Groups = make([]PaperGroup, 0, len(keys))
		for _, k := range keys {
			g := *groups[k]
			if policy.ShuffleQuestions && len(g.Questions) > 1 {
				rng.Shuffle(len(g.Questions), func(i, j int) { g.Questions[i], g.Questions[j] = g.Questions[j], g.Questions[i] })
			}
			// Numbering follows the shuffled order, so "soal nomor 7" means
			// the same thing to the student and to the proctor looking at it.
			for i := range g.Questions {
				number++
				g.Questions[i].Number = number
				paper.TotalPoints += g.Questions[i].Points
			}
			sec.Groups = append(sec.Groups, g)
		}
		paper.Sections = append(paper.Sections, sec)
	}
	paper.QuestionCount = number
	return paper
}
