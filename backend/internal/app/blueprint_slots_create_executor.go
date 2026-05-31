package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

func (a *App) executeAgentCreateBlueprintSlots(ctx context.Context, tenantID, userID string, raw json.RawMessage) (agentWorkflowResult, error) {
	var args agentCreateBlueprintSlotsArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return agentWorkflowResult{}, err
	}
	if fields := a.validateAgentCreateBlueprintSlotsArgs(ctx, tenantID, userID, args); len(fields) > 0 {
		return agentWorkflowResult{}, fmt.Errorf("invalid blueprint slot proposal")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return agentWorkflowResult{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE exams SET uses_kisi_kisi=true, updated_at=now() WHERE id=$1 AND tenant_id=$2`, args.ExamID, tenantID); err != nil {
		return agentWorkflowResult{}, err
	}
	blueprintID, err := a.ensureExamBlueprintContainer(ctx, tx, tenantID, args.ExamID, "Kisi-Kisi")
	if err != nil {
		return agentWorkflowResult{}, err
	}
	usedPositions := map[int]bool{}
	rows, err := tx.QueryContext(ctx, `SELECT position FROM exam_blueprint_slots WHERE exam_blueprint_id=$1`, blueprintID)
	if err != nil {
		return agentWorkflowResult{}, err
	}
	for rows.Next() {
		var position int
		if err := rows.Scan(&position); err == nil && position > 0 {
			usedPositions[position] = true
		}
	}
	if err := rows.Close(); err != nil {
		return agentWorkflowResult{}, err
	}
	nextPosition := 1
	for usedPositions[nextPosition] {
		nextPosition++
	}
	created := 0
	for _, slot := range args.Slots {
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
		kelas := ""
		var grade sql.NullString
		_ = tx.QueryRowContext(ctx, `SELECT grade_level FROM exams WHERE id=$1 AND tenant_id=$2`, args.ExamID, tenantID).Scan(&grade)
		if grade.Valid {
			kelas = grade.String
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO exam_blueprint_slots (
				exam_blueprint_id, position, points, materi, indikator, cognitive_level, difficulty, question_type,
				capaian_pembelajaran, elemen_cp, tujuan_pembelajaran, materi_pokok, kelas, indikator_soal
			) VALUES ($1,$2,$3,$4,$5,$6,'sedang',$7,$8,$9,$10,$11,NULLIF($12,''),$13)`,
			blueprintID, position, points, slot.MateriPokok, slot.IndikatorSoal, normalizeCognitiveLevel(slot.CognitiveLevel), normalizeQuestionType(slot.QuestionType),
			slot.CapaianPembelajaran, slot.ElemenCP, slot.TujuanPembelajaran, slot.MateriPokok, kelas, slot.IndikatorSoal,
		)
		if err != nil {
			return agentWorkflowResult{}, err
		}
		created++
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE exam_blueprints b SET total_slots=s.cnt, total_points=s.points, updated_at=now()
		FROM (SELECT COUNT(*)::int cnt, COALESCE(SUM(points),0) points FROM exam_blueprint_slots WHERE exam_blueprint_id=$1) s
		WHERE b.id=$1`, blueprintID); err != nil {
		return agentWorkflowResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return agentWorkflowResult{}, err
	}
	return agentWorkflowResult{Workflow: agentWorkflowCreateBlueprintSlots, Data: map[string]any{"examId": args.ExamID, "blueprintId": blueprintID, "createdSlots": created}}, nil
}
