package blueprints

import (
	"context"
	"database/sql"

	"morfoschools/backend/internal/domain/curriculum"
	"morfoschools/backend/internal/domain/questions"
)

type AgentSlotDraft struct {
	Position            int
	CapaianPembelajaran string
	ElemenCP            string
	TujuanPembelajaran  string
	MateriPokok         string
	CognitiveLevel      string
	IndikatorSoal       string
	QuestionType        string
	Points              int
}

func CreateAgentBlueprintSlots(ctx context.Context, tx DBTX, tenantID, examID string, slots []AgentSlotDraft) (string, int, error) {
	if _, err := tx.ExecContext(ctx, `UPDATE exams SET uses_kisi_kisi=true, updated_at=now() WHERE id=$1 AND tenant_id=$2`, examID, tenantID); err != nil {
		return "", 0, err
	}
	blueprintID, err := EnsureExamBlueprint(ctx, tx, tenantID, examID)
	if err != nil {
		return "", 0, err
	}
	usedPositions, err := loadUsedSlotPositions(ctx, tx, blueprintID)
	if err != nil {
		return "", 0, err
	}
	grade := loadExamGrade(ctx, tx, examID, tenantID)
	nextPosition := 1
	for usedPositions[nextPosition] {
		nextPosition++
	}
	created := 0
	for _, slot := range slots {
		position := slot.Position
		if position <= 0 || usedPositions[position] {
			position = nextPosition
		}
		for usedPositions[position] {
			position++
		}
		usedPositions[position] = true
		for usedPositions[nextPosition] {
			nextPosition++
		}
		points := float64(slot.Points)
		if points <= 0 {
			points = 1
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO exam_blueprint_slots (
				exam_blueprint_id, position, points, materi, indikator, cognitive_level, difficulty, question_type,
				capaian_pembelajaran, elemen_cp, tujuan_pembelajaran, materi_pokok, kelas, indikator_soal
			) VALUES ($1,$2,$3,$4,$5,$6,'sedang',$7,$8,$9,$10,$11,NULLIF($12,''),$13)`,
			blueprintID, position, points, slot.MateriPokok, slot.IndikatorSoal, curriculum.NormalizeCognitiveLevel(slot.CognitiveLevel), questions.NormalizeQuestionType(slot.QuestionType),
			slot.CapaianPembelajaran, slot.ElemenCP, slot.TujuanPembelajaran, slot.MateriPokok, grade, slot.IndikatorSoal,
		); err != nil {
			return "", 0, err
		}
		created++
	}
	if err := RecomputeBlueprintTotals(ctx, tx, "exam_blueprints", "exam_blueprint_slots", "exam_blueprint_id", blueprintID); err != nil {
		return "", 0, err
	}
	return blueprintID, created, nil
}

func loadUsedSlotPositions(ctx context.Context, db Querier, blueprintID string) (map[int]bool, error) {
	used := map[int]bool{}
	rows, err := db.QueryContext(ctx, `SELECT position FROM exam_blueprint_slots WHERE exam_blueprint_id=$1`, blueprintID)
	if err != nil {
		return used, err
	}
	defer rows.Close()
	for rows.Next() {
		var position int
		if err := rows.Scan(&position); err == nil && position > 0 {
			used[position] = true
		}
	}
	return used, rows.Err()
}

func loadExamGrade(ctx context.Context, db Queryer, examID, tenantID string) string {
	var grade sql.NullString
	_ = db.QueryRowContext(ctx, `SELECT grade_level FROM exams WHERE id=$1 AND tenant_id=$2`, examID, tenantID).Scan(&grade)
	if grade.Valid {
		return grade.String
	}
	return ""
}
