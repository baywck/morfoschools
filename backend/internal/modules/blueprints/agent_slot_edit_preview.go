package blueprints

import (
	"context"
	"database/sql"
	"fmt"
)

func BlueprintSlotEditWarnings(ctx context.Context, db Queryer, slotID string) []string {
	var sort sql.NullInt64
	err := db.QueryRowContext(ctx, `SELECT sort_order FROM exam_questions WHERE blueprint_slot_id=$1 LIMIT 1`, slotID).Scan(&sort)
	if err == nil {
		if sort.Valid {
			return []string{fmt.Sprintf("Slot ini terhubung ke soal nomor %d. Soal perlu ditinjau ulang setelah perubahan.", sort.Int64+1)}
		}
		return []string{"Slot ini terhubung ke soal. Soal perlu ditinjau ulang setelah perubahan."}
	}
	return nil
}
