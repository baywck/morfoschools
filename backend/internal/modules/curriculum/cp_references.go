package curriculum

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

const CPSourceName = "Kemendikdasmen Capaian Pembelajaran"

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

func SeedKemendikCPReference(ctx context.Context, db Queryer, client *http.Client, levelCode, subjectCode, phase string) (CPReferenceRow, map[string]string, error) {
	result, fields, err := FetchKemendikCPReference(ctx, client, levelCode, subjectCode, phase)
	if len(fields) > 0 || err != nil {
		return CPReferenceRow{}, fields, err
	}
	refID, vfields, err := SaveValidatedCPReferenceWithElements(ctx, db, SaveCPReferenceCommand{
		Reference: UpsertCPReferenceCommand{LevelCode: result.Payload.Compiled.Params.Level, LevelName: CPLevelName(result.Payload.Compiled.Params.Level), SubjectCode: result.Payload.Compiled.Params.Subject, SubjectName: result.Payload.Subject, Phase: result.Payload.Compiled.Params.Phase, GeneralCP: result.Payload.Compiled.GeneralInfo, SourceName: CPSourceName, SourceURL: result.URL, CompiledAny: result.Compiled, FromSeed: true},
		Elements:  result.Elements,
	})
	if len(vfields) > 0 || err != nil {
		return CPReferenceRow{}, vfields, err
	}
	row, err := LoadCPReference(ctx, db, refID)
	return row, nil, err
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

func FindActiveCPReferenceBySubject(ctx context.Context, db Queryer, levelCode, subjectCode, phase string) (CPReferenceRow, bool, error) {
	id, found, err := FindActiveCPReferenceIDBySubject(ctx, db, levelCode, subjectCode, phase)
	if err != nil || !found {
		return CPReferenceRow{}, found, err
	}
	ref, err := LoadCPReference(ctx, db, id)
	return ref, err == nil, err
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
	CompiledAny any
	FromSeed    bool
}

func UpsertCPReference(ctx context.Context, db Queryer, cmd UpsertCPReferenceCommand) (string, error) {
	if len(cmd.Compiled) == 0 && cmd.CompiledAny != nil {
		cmd.Compiled, _ = json.Marshal(cmd.CompiledAny)
	}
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

type ListCPReferencesFilter struct {
	Search string
	Level  string
	Phases []string
	Limit  int
	Offset int
}

func ListCPReferences(ctx context.Context, db Queryer, filter ListCPReferencesFilter) ([]CPReferenceRow, int, error) {
	where, args := buildCPReferenceListWhere(filter)
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM curriculum_cp_references WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	idx := len(args) + 1
	query := `SELECT r.id::text, r.curriculum_code, r.level_code, r.level_name, r.subject_code, r.subject_name, r.phase, r.general_cp, r.source_name, r.source_url, r.status, COUNT(e.id)::int, r.created_at::text, r.updated_at::text
		FROM curriculum_cp_references r LEFT JOIN curriculum_cp_elements e ON e.reference_id = r.id
		WHERE ` + whereSQL + ` GROUP BY r.id ORDER BY r.level_code, r.subject_name, r.phase LIMIT $` + strconv.Itoa(idx) + ` OFFSET $` + strconv.Itoa(idx+1)
	args = append(args, filter.Limit, filter.Offset)

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []CPReferenceRow{}
	for rows.Next() {
		var row CPReferenceRow
		if err := rows.Scan(&row.ID, &row.CurriculumCode, &row.LevelCode, &row.LevelName, &row.SubjectCode, &row.SubjectName, &row.Phase, &row.GeneralCP, &row.SourceName, &row.SourceURL, &row.Status, &row.ElementsCount, &row.CreatedAt, &row.UpdatedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func buildCPReferenceListWhere(filter ListCPReferencesFilter) ([]string, []any) {
	where := []string{"1=1"}
	args := []any{}
	idx := 1
	search := strings.TrimSpace(filter.Search)
	if search != "" {
		where = append(where, `(subject_name ILIKE $`+strconv.Itoa(idx)+` OR subject_code ILIKE $`+strconv.Itoa(idx)+` OR general_cp ILIKE $`+strconv.Itoa(idx)+`)`)
		args = append(args, "%"+search+"%")
		idx++
	}
	level := strings.TrimSpace(filter.Level)
	if level != "" {
		where = append(where, `level_code = $`+strconv.Itoa(idx))
		args = append(args, level)
		idx++
	}
	phases := normalizePhases(filter.Phases)
	if len(phases) == 1 {
		where = append(where, `phase = $`+strconv.Itoa(idx))
		args = append(args, phases[0])
	} else if len(phases) > 1 {
		placeholders := make([]string, 0, len(phases))
		for _, phase := range phases {
			placeholders = append(placeholders, `$`+strconv.Itoa(idx))
			args = append(args, phase)
			idx++
		}
		where = append(where, `phase IN (`+strings.Join(placeholders, ",")+`)`)
	}
	return where, args
}

func normalizePhases(phases []string) []string {
	out := make([]string, 0, len(phases))
	seen := map[string]bool{}
	for _, phase := range phases {
		phase = strings.ToLower(strings.TrimSpace(phase))
		if phase == "" || seen[phase] {
			continue
		}
		seen[phase] = true
		out = append(out, phase)
	}
	return out
}

type SaveCPReferenceElement struct {
	Name      string
	Content   string
	SortOrder int
}

type SaveCPReferenceCommand struct {
	Reference UpsertCPReferenceCommand
	Elements  []SaveCPReferenceElement
}

func ValidateSaveCPReferenceCommand(cmd *SaveCPReferenceCommand) map[string]string {
	cmd.Reference.LevelCode = NormalizeCPToken(cmd.Reference.LevelCode)
	cmd.Reference.SubjectCode = NormalizeCPToken(cmd.Reference.SubjectCode)
	cmd.Reference.Phase = strings.ToLower(strings.TrimSpace(cmd.Reference.Phase))
	cmd.Reference.SubjectName = strings.TrimSpace(cmd.Reference.SubjectName)
	cmd.Reference.GeneralCP = NormalizeCPText(cmd.Reference.GeneralCP)
	fields := map[string]string{}
	if cmd.Reference.LevelCode == "" {
		fields["levelCode"] = "Level is required"
	}
	if cmd.Reference.SubjectCode == "" {
		fields["subjectCode"] = "Subject is required"
	}
	if cmd.Reference.SubjectName == "" {
		fields["subjectName"] = "Subject name is required"
	}
	if cmd.Reference.Phase == "" {
		fields["phase"] = "Phase is required"
	}
	if cmd.Reference.GeneralCP == "" {
		fields["generalCp"] = "General CP is required"
	}
	return fields
}

func SaveValidatedCPReferenceWithElements(ctx context.Context, db Queryer, cmd SaveCPReferenceCommand) (string, map[string]string, error) {
	fields := ValidateSaveCPReferenceCommand(&cmd)
	if len(fields) > 0 {
		return "", fields, nil
	}
	id, err := SaveCPReferenceWithElements(ctx, db, cmd)
	return id, nil, err
}

func SaveCPReferenceWithElements(ctx context.Context, db Queryer, cmd SaveCPReferenceCommand) (string, error) {
	refID, err := UpsertCPReference(ctx, db, cmd.Reference)
	if err != nil {
		return "", err
	}
	for i, el := range cmd.Elements {
		sortOrder := el.SortOrder
		if sortOrder <= 0 {
			sortOrder = i + 1
		}
		if _, err := UpsertCPElement(ctx, db, refID, el.Name, el.Content, sortOrder); err != nil {
			return "", err
		}
	}
	return refID, nil
}

type SaveCPElementCommand struct {
	ReferenceID string
	Name        string
	Content     string
	SortOrder   int
}

func SaveCPElement(ctx context.Context, db Queryer, cmd SaveCPElementCommand) (string, map[string]string, error) {
	cmd.ReferenceID = strings.TrimSpace(cmd.ReferenceID)
	cmd.Name = normalizeCPText(cmd.Name)
	cmd.Content = normalizeCPText(cmd.Content)
	if cmd.SortOrder <= 0 {
		cmd.SortOrder = 1
	}
	fields := map[string]string{}
	if cmd.ReferenceID == "" {
		fields["referenceId"] = "CP reference is required"
	}
	if cmd.Name == "" {
		fields["name"] = "Element name is required"
	}
	if cmd.Content == "" {
		fields["content"] = "Element content is required"
	}
	if len(fields) > 0 {
		return "", fields, nil
	}
	id, err := UpsertCPElement(ctx, db, cmd.ReferenceID, cmd.Name, cmd.Content, cmd.SortOrder)
	return id, nil, err
}

var cpWhitespace = regexp.MustCompile(`\s+`)

func NormalizeCPText(s string) string {
	return cpWhitespace.ReplaceAllString(strings.TrimSpace(s), " ")
}

func normalizeCPText(s string) string {
	return NormalizeCPText(s)
}

func NormalizeCPToken(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func CPLevelName(code string) string {
	switch code {
	case "sd-sma":
		return "SD-SMA/Sederajat"
	case "smk":
		return "SMK/Sederajat"
	default:
		return code
	}
}
