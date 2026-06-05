package exams

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
)

type PromoteQuestionGroupSnapshotInput struct {
	TenantID    string
	GroupID     string
	ActorUserID string
}

func PromoteQuestionGroupSnapshotToLibrary(ctx context.Context, db QueryExecer, input PromoteQuestionGroupSnapshotInput) (*string, map[string]string, error) {
	var curTitle, curBody string
	var curStimulusID sql.NullString
	var curLifecycle sql.NullString
	if err := db.QueryRowContext(ctx, `
		SELECT COALESCE(g.stimulus_title_snapshot,''), COALESCE(g.stimulus_body_snapshot,''), g.stimulus_id, s.lifecycle
		  FROM exam_question_groups g
		  LEFT JOIN stimuli s ON s.id = g.stimulus_id
		 WHERE g.id = $1 AND g.tenant_id = $2`,
		input.GroupID, input.TenantID,
	).Scan(&curTitle, &curBody, &curStimulusID, &curLifecycle); err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(curTitle) == "" || strings.TrimSpace(curBody) == "" {
		return nil, map[string]string{"stimulus": "Stimulus title + body harus diisi sebelum dimasukkan ke library"}, nil
	}
	if curStimulusID.Valid && curLifecycle.String == "shared" {
		if _, err := db.ExecContext(ctx,
			`UPDATE stimuli SET title=$1, content=$2, updated_at=now() WHERE id=$3 AND tenant_id=$4`,
			curTitle, curBody, curStimulusID.String, input.TenantID); err != nil {
			return nil, nil, err
		}
		return &curStimulusID.String, nil, nil
	}

	var newStimID string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO stimuli (tenant_id, owner_user_id, type, title, content, lifecycle)
		VALUES ($1, $2, 'text', $3, $4, 'shared')
		RETURNING id::text`,
		input.TenantID, input.ActorUserID, curTitle, curBody,
	).Scan(&newStimID); err != nil {
		return nil, nil, err
	}
	if _, err := db.ExecContext(ctx,
		`UPDATE exam_question_groups SET stimulus_id = $1, group_type = 'stimulus', updated_at = now()
		 WHERE id = $2 AND tenant_id = $3`,
		newStimID, input.GroupID, input.TenantID); err != nil {
		return nil, nil, err
	}
	return &newStimID, nil, nil
}

func (h *Handler) promoteQuestionGroupSnapshotToLibrary(r *http.Request, db QueryExecer, tenantID, groupID, actorUserID string) (*string, map[string]string, error) {
	return PromoteQuestionGroupSnapshotToLibrary(r.Context(), db, PromoteQuestionGroupSnapshotInput{
		TenantID:    tenantID,
		GroupID:     groupID,
		ActorUserID: actorUserID,
	})
}
