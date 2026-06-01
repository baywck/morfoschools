package curriculum

import (
	"context"
	"database/sql"
	"strings"
)

type CPElementRow struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Content   string `json:"content"`
	SortOrder int    `json:"sortOrder"`
}

type CPReferenceRow struct {
	ID             string         `json:"id"`
	CurriculumCode string         `json:"curriculumCode"`
	LevelCode      string         `json:"levelCode"`
	LevelName      *string        `json:"levelName"`
	SubjectCode    string         `json:"subjectCode"`
	SubjectName    string         `json:"subjectName"`
	Phase          string         `json:"phase"`
	GeneralCP      string         `json:"generalCp"`
	SourceName     string         `json:"sourceName"`
	SourceURL      *string        `json:"sourceUrl"`
	Status         string         `json:"status"`
	ElementsCount  int            `json:"elementsCount"`
	Elements       []CPElementRow `json:"elements,omitempty"`
	CreatedAt      string         `json:"createdAt"`
	UpdatedAt      string         `json:"updatedAt"`
}

func LoadCPReference(ctx context.Context, db Queryer, id string) (CPReferenceRow, error) {
	var row CPReferenceRow
	err := db.QueryRowContext(ctx, `SELECT id::text,curriculum_code,level_code,level_name,subject_code,subject_name,phase,general_cp,source_name,source_url,status,created_at::text,updated_at::text FROM curriculum_cp_references WHERE id=$1`, id).Scan(&row.ID, &row.CurriculumCode, &row.LevelCode, &row.LevelName, &row.SubjectCode, &row.SubjectName, &row.Phase, &row.GeneralCP, &row.SourceName, &row.SourceURL, &row.Status, &row.CreatedAt, &row.UpdatedAt)
	if err != nil {
		return row, err
	}
	rows, err := db.QueryContext(ctx, `SELECT id::text,name,content,sort_order FROM curriculum_cp_elements WHERE reference_id=$1 ORDER BY sort_order,name`, id)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var el CPElementRow
			if rows.Scan(&el.ID, &el.Name, &el.Content, &el.SortOrder) == nil {
				row.Elements = append(row.Elements, el)
			}
		}
	}
	row.ElementsCount = len(row.Elements)
	return row, nil
}

func FindActiveCPReferenceIDBySubject(ctx context.Context, db Queryer, levelCode, subjectCode, phase string) (string, bool, error) {
	var id string
	err := db.QueryRowContext(ctx, `
		SELECT id::text
		FROM curriculum_cp_references
		WHERE curriculum_code = 'merdeka'
		  AND level_code = $1
		  AND subject_code = $2
		  AND phase = $3
		  AND status = 'active'
		LIMIT 1`, levelCode, strings.ToLower(strings.TrimSpace(subjectCode)), strings.ToLower(strings.TrimSpace(phase)),
	).Scan(&id)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return id, true, nil
}
