package app

import (
	"context"
	"strings"
)

func isBlueprintAuditRequest(messages ...string) bool {
	for _, message := range messages {
		lower := strings.ToLower(message)
		if strings.Contains(lower, "audit") || strings.Contains(lower, "cek") || strings.Contains(lower, "periksa") || strings.Contains(lower, "validasi") || strings.Contains(lower, "pastikan") {
			if strings.Contains(lower, "kisi") || strings.Contains(lower, "blueprint") || strings.Contains(lower, "slot") || strings.Contains(lower, "parameter") {
				return true
			}
		}
	}
	return false
}

func (a *App) auditAgentBlueprintSlots(ctx context.Context, tenantID, examID string) agentContextBlueprintAudit {
	audit := agentContextBlueprintAudit{Source: "db", TopIssues: []agentContextBlueprintIssue{}}
	if a.db == nil || strings.TrimSpace(examID) == "" {
		return audit
	}
	validElements := map[string]bool{}
	if ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID); err == nil {
		for _, el := range ctxResp.Elements {
			name := strings.TrimSpace(strings.ToLower(el.Name))
			if name != "" {
				validElements[name] = true
			}
		}
	}
	type row struct {
		Position  int
		Elemen    string
		CP        string
		TP        string
		Materi    string
		Indikator string
		Level     string
		QType     string
	}
	rows, err := a.db.QueryContext(ctx, `
		SELECT s.position,
		       COALESCE(s.elemen_cp, '') AS elemen_cp,
		       COALESCE(s.capaian_pembelajaran, '') AS capaian_pembelajaran,
		       COALESCE(s.tujuan_pembelajaran, '') AS tujuan_pembelajaran,
		       COALESCE(s.materi_pokok, s.materi, '') AS materi,
		       COALESCE(s.indikator_soal, s.indikator, '') AS indikator,
		       COALESCE(s.cognitive_level, '') AS cognitive_level,
		       COALESCE(s.question_type, '') AS question_type
		  FROM exam_blueprint_slots s
		  JOIN exam_blueprints b ON b.id=s.exam_blueprint_id
		 WHERE (NULLIF($1,'')::uuid IS NULL OR b.tenant_id=NULLIF($1,'')::uuid) AND b.exam_id=$2
		 ORDER BY s.position ASC`, tenantID, examID)
	if err != nil {
		return audit
	}
	defer rows.Close()
	slots := []row{}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.Position, &r.Elemen, &r.CP, &r.TP, &r.Materi, &r.Indikator, &r.Level, &r.QType); err != nil {
			continue
		}
		r.Elemen = strings.TrimSpace(r.Elemen)
		r.CP = strings.TrimSpace(r.CP)
		r.TP = strings.TrimSpace(r.TP)
		r.Materi = strings.TrimSpace(r.Materi)
		r.Indikator = strings.TrimSpace(r.Indikator)
		r.Level = strings.TrimSpace(r.Level)
		r.QType = strings.TrimSpace(r.QType)
		slots = append(slots, r)
	}
	audit.TotalSlots = len(slots)
	add := func(severity, code, field string, positions []int, message string) {
		if len(audit.TopIssues) >= 5 {
			return
		}
		audit.TopIssues = append(audit.TopIssues, agentContextBlueprintIssue{Severity: severity, Code: code, Field: field, Positions: positions, Message: message})
	}
	for _, s := range slots {
		if s.CP == "" {
			add("critical", "missing_cp", "capaianPembelajaran", []int{s.Position}, "CP kosong di DB; proposal perbaikan harus mengisi CP resmi, bukan asumsi.")
		}
		if s.Elemen == "" || strings.EqualFold(s.Elemen, "unknown") {
			add("critical", "missing_elemen_cp", "elemenCp", []int{s.Position}, "Elemen CP kosong di DB.")
		} else if len(validElements) > 0 && !validElements[strings.ToLower(s.Elemen)] {
			add("critical", "invalid_elemen_cp", "elemenCp", []int{s.Position}, "Elemen CP tidak cocok dengan elemen kurikulum resmi.")
		}
		if s.TP == "" {
			add("high", "missing_tp", "tujuanPembelajaran", []int{s.Position}, "Tujuan Pembelajaran kosong di DB.")
		}
		if s.Materi == "" {
			add("high", "missing_materi", "materiPokok", []int{s.Position}, "Materi pokok kosong di DB.")
		}
		if s.Indikator == "" {
			add("high", "missing_indikator", "indikatorSoal", []int{s.Position}, "Indikator soal kosong di DB.")
		}
		if len(audit.TopIssues) >= 5 {
			return audit
		}
	}
	seen := map[string][]int{}
	for _, s := range slots {
		key := strings.ToLower(strings.Join([]string{s.Materi, s.TP, s.Indikator}, "|"))
		if strings.Trim(key, "|") == "" {
			continue
		}
		seen[key] = append(seen[key], s.Position)
	}
	for _, positions := range seen {
		if len(positions) > 1 {
			add("high", "duplicate_slot_content", "materiPokok/tujuanPembelajaran/indikatorSoal", positions, "Materi, TP, dan indikator duplikat persis antar slot di DB.")
			if len(audit.TopIssues) >= 5 {
				return audit
			}
		}
	}
	for _, s := range slots {
		lowerIndicator := strings.ToLower(s.Indikator)
		if s.Indikator != "" && !strings.Contains(lowerIndicator, "disajikan") {
			add("medium", "indicator_without_stimulus", "indikatorSoal", []int{s.Position}, "Indikator belum eksplisit berbasis stimulus ('Disajikan ...').")
		}
		if len(audit.TopIssues) >= 5 {
			return audit
		}
	}
	return audit
}
