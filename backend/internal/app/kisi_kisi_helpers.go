package app

import (
	"context"
	"database/sql"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	examsmodule "morfoschools/backend/internal/modules/exams"
)

type autoKisiItem struct {
	CompetencyCode        string
	CompetencyDescription string
	Materi                string
	Indikator             string
	CognitiveLevel        string
	Difficulty            string
	QuestionType          string
	points                float64
}

func kisiItemFromQuestionMap(questionID string, qm map[string]any, pos int) autoKisiItem {
	return fromDomainAutoKisiItem(blueprintdomain.KisiItemFromQuestionMap(questionID, qm, pos))
}

func questionHasBlueprintSlot(ctx context.Context, tx *sql.Tx, questionID string) bool {
	return examsmodule.QuestionHasBlueprintSlot(ctx, tx, questionID)
}

func normalizeKisiKisiFields(code, desc, materi, indikator string) (string, string, string, string) {
	return blueprintdomain.NormalizeKisiKisiFields(code, desc, materi, indikator)
}

func stripKDLabelFromMateri(s string) string {
	return blueprintdomain.StripKDLabelFromMateri(s)
}

func normalizedKisiText(s string) string {
	return blueprintdomain.NormalizedKisiText(s)
}

func looksLikeGenericCompetencyDescription(desc, materi string) bool {
	return blueprintdomain.LooksLikeGenericCompetencyDescription(desc, materi)
}

func synthesizeCompetencyDescription(materi, indikator string) string {
	return blueprintdomain.SynthesizeCompetencyDescription(materi, indikator)
}

func fromDomainAutoKisiItem(item blueprintdomain.AutoKisiItem) autoKisiItem {
	return autoKisiItem{
		CompetencyCode:        item.CompetencyCode,
		CompetencyDescription: item.CompetencyDescription,
		Materi:                item.Materi,
		Indikator:             item.Indikator,
		CognitiveLevel:        item.CognitiveLevel,
		Difficulty:            item.Difficulty,
		QuestionType:          item.QuestionType,
		points:                item.Points,
	}
}
