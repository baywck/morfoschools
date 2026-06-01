package blueprints

import (
	"context"
	"database/sql"
	"strings"
)

type AgentContextSlotSummary struct {
	Position            int
	ElemenCP            string
	CapaianPembelajaran string
	TujuanPembelajaran  string
	MateriPokok         string
	CognitiveLevel      string
	QuestionType        string
	IndikatorSoal       string
	Connected           bool
}

type AgentContextBlueprint struct {
	ExistingSlotCount      int
	ByElement              map[string]int
	ByCognitiveLevel       map[string]int
	ByQuestionType         map[string]int
	Slots                  []AgentContextSlotSummary
	RecentMaterials        []string
	RecentIndicators       []string
	PotentialDuplicateHint []string
}

func LoadAgentContextSlotByPosition(ctx context.Context, db Queryer, tenantID, examID string, position int) (AgentContextSlotSummary, bool) {
	var slot AgentContextSlotSummary
	var cp, tp, material, indicator sql.NullString
	err := db.QueryRowContext(ctx, agentContextSlotsQuery+` AND s.position=$3 LIMIT 1`, tenantID, examID, position).Scan(&slot.Position, &slot.ElemenCP, &slot.CognitiveLevel, &slot.QuestionType, &material, &indicator, &cp, &tp, &slot.Connected)
	if err != nil {
		return AgentContextSlotSummary{}, false
	}
	slot.CapaianPembelajaran = truncateNullString(cp, 360)
	slot.TujuanPembelajaran = truncateNullString(tp, 280)
	slot.MateriPokok = truncateNullString(material, 160)
	slot.IndikatorSoal = truncateNullString(indicator, 320)
	return slot, true
}

func LoadAgentBlueprintContext(ctx context.Context, db Querier, tenantID, examID string) (AgentContextBlueprint, error) {
	bp := AgentContextBlueprint{ByElement: map[string]int{}, ByCognitiveLevel: map[string]int{}, ByQuestionType: map[string]int{}}
	rows, err := db.QueryContext(ctx, agentContextSlotsQuery+` ORDER BY s.position ASC LIMIT 80`, tenantID, examID)
	if err != nil {
		return bp, err
	}
	defer rows.Close()
	seenMaterial := map[string]bool{}
	seenIndicator := map[string]bool{}
	for rows.Next() {
		var position int
		var element, level, qType string
		var material, indicator, cp, tp sql.NullString
		var connected bool
		if err := rows.Scan(&position, &element, &level, &qType, &material, &indicator, &cp, &tp, &connected); err != nil {
			continue
		}
		bp.ExistingSlotCount++
		bp.ByElement[element]++
		bp.ByCognitiveLevel[level]++
		bp.ByQuestionType[qType]++
		bp.Slots = append(bp.Slots, AgentContextSlotSummary{Position: position, ElemenCP: element, CapaianPembelajaran: truncateNullString(cp, 360), TujuanPembelajaran: truncateNullString(tp, 280), MateriPokok: truncateNullString(material, 160), CognitiveLevel: level, QuestionType: qType, IndikatorSoal: truncateNullString(indicator, 320), Connected: connected})
		if material.Valid {
			m := strings.TrimSpace(material.String)
			key := strings.ToLower(m)
			if m != "" && !seenMaterial[key] && len(bp.RecentMaterials) < 20 {
				seenMaterial[key] = true
				bp.RecentMaterials = append(bp.RecentMaterials, truncateString(m, 180))
			} else if m != "" && seenMaterial[key] && len(bp.PotentialDuplicateHint) < 10 {
				bp.PotentialDuplicateHint = append(bp.PotentialDuplicateHint, "materi repeated: "+truncateString(m, 120))
			}
		}
		if indicator.Valid {
			ind := strings.TrimSpace(indicator.String)
			key := strings.ToLower(ind)
			if ind != "" && !seenIndicator[key] && len(bp.RecentIndicators) < 20 {
				seenIndicator[key] = true
				bp.RecentIndicators = append(bp.RecentIndicators, truncateString(ind, 220))
			} else if ind != "" && seenIndicator[key] && len(bp.PotentialDuplicateHint) < 10 {
				bp.PotentialDuplicateHint = append(bp.PotentialDuplicateHint, "indikator repeated: "+truncateString(ind, 120))
			}
		}
	}
	return bp, rows.Err()
}

const agentContextSlotsQuery = `
	SELECT s.position,
	       COALESCE(NULLIF(TRIM(s.elemen_cp), ''), 'unknown') AS elemen_cp,
	       COALESCE(NULLIF(TRIM(s.cognitive_level), ''), 'unknown') AS cognitive_level,
	       COALESCE(NULLIF(TRIM(s.question_type), ''), 'unknown') AS question_type,
	       NULLIF(TRIM(COALESCE(s.materi_pokok, s.materi, '')), '') AS materi,
	       NULLIF(TRIM(COALESCE(s.indikator_soal, s.indikator, '')), '') AS indikator,
	       NULLIF(TRIM(s.capaian_pembelajaran), '') AS capaian_pembelajaran,
	       NULLIF(TRIM(s.tujuan_pembelajaran), '') AS tujuan_pembelajaran,
	       EXISTS(SELECT 1 FROM exam_questions eq WHERE eq.blueprint_slot_id=s.id) AS connected
	FROM exam_blueprint_slots s
	JOIN exam_blueprints b ON b.id = s.exam_blueprint_id
	WHERE (NULLIF($1,'')::uuid IS NULL OR b.tenant_id=NULLIF($1,'')::uuid) AND b.exam_id=$2`

func truncateNullString(value sql.NullString, maxChars int) string {
	if !value.Valid {
		return ""
	}
	return truncateString(strings.TrimSpace(value.String), maxChars)
}

func truncateString(s string, maxChars int) string {
	if maxChars <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= maxChars {
		return s
	}
	return string(r[:maxChars]) + "…"
}
