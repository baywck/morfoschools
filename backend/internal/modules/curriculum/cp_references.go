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

type UpsertCPReferenceCommand struct {
	LevelCode   string
	LevelName   string
	SubjectCode string
	SubjectName string
	Phase       string
	GeneralCP   string
	SourceName  string
	SourceURL   string
	Compiled    []byte
	FromSeed    bool
}

func UpsertCPReference(ctx context.Context, db Queryer, cmd UpsertCPReferenceCommand) (string, error) {
	if len(cmd.Compiled) == 0 {
		cmd.Compiled = []byte(`{}`)
	}
	var id string
	err := db.QueryRowContext(ctx, `INSERT INTO curriculum_cp_references (curriculum_code,level_code,level_name,subject_code,subject_name,phase,general_cp,source_name,source_url,compiled_json,status) VALUES ('merdeka',$1,NULLIF($2,''),$3,$4,$5,$6,$7,NULLIF($8,''),$9,'active') ON CONFLICT (curriculum_code,level_code,subject_code,phase) DO UPDATE SET level_name=EXCLUDED.level_name, subject_name=EXCLUDED.subject_name, general_cp=EXCLUDED.general_cp, source_url=EXCLUDED.source_url, compiled_json=CASE WHEN $10 THEN EXCLUDED.compiled_json ELSE curriculum_cp_references.compiled_json END, status='active', updated_at=now() RETURNING id::text`, cmd.LevelCode, cmd.LevelName, cmd.SubjectCode, cmd.SubjectName, cmd.Phase, cmd.GeneralCP, cmd.SourceName, cmd.SourceURL, cmd.Compiled, cmd.FromSeed).Scan(&id)
	return id, err
}

func UpsertCPElement(ctx context.Context, db Queryer, refID, name, content string, sortOrder int) (string, error) {
	var id string
	err := db.QueryRowContext(ctx, `INSERT INTO curriculum_cp_elements (reference_id,name,content,sort_order) VALUES ($1,$2,$3,$4) ON CONFLICT (reference_id,name) DO UPDATE SET content=EXCLUDED.content, sort_order=EXCLUDED.sort_order, updated_at=now() RETURNING id::text`, refID, name, content, sortOrder).Scan(&id)
	return id, err
}

func UpdateCPElement(ctx context.Context, db Execer, id string, name, content *string, sortOrder *int) (int64, error) {
	res, err := db.ExecContext(ctx, `UPDATE curriculum_cp_elements SET name=COALESCE(NULLIF($1,''),name), content=COALESCE(NULLIF($2,''),content), sort_order=COALESCE($3,sort_order), updated_at=now() WHERE id=$4`, ptrString(name), ptrString(content), sortOrder, id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func DeleteCPElement(ctx context.Context, db Execer, id string) (int64, error) {
	res, err := db.ExecContext(ctx, `DELETE FROM curriculum_cp_elements WHERE id=$1`, id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func ptrString(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

func UpdateCPReference(ctx context.Context, db Execer, id string, subjectName, generalCP, status *string) (int64, error) {
	res, err := db.ExecContext(ctx, `UPDATE curriculum_cp_references SET subject_name=COALESCE(NULLIF($1,''),subject_name), general_cp=COALESCE(NULLIF($2,''),general_cp), status=COALESCE(NULLIF($3,''),status), updated_at=now() WHERE id=$4`, ptrString(subjectName), ptrString(generalCP), ptrString(status), id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
