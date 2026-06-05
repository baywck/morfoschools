package blueprint

import (
	"sort"
	"time"
)

func NewDraftEntry(sessionID, examID string, slots []SlotDraft, source DraftSource, now time.Time) DraftEntry {
	return NewTenantDraftEntry("", sessionID, examID, slots, source, now)
}

func NewTenantDraftEntry(tenantID, sessionID, examID string, slots []SlotDraft, source DraftSource, now time.Time) DraftEntry {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return DraftEntry{
		ID:        "draft_" + int64String(now.UnixNano(), 36),
		SessionID: sessionID,
		TenantID:  tenantID,
		ExamID:    examID,
		Status:    DraftStatusActive,
		Source:    source,
		Slots:     normalizeDraftSlots(slots, now),
		CreatedAt: now,
	}
}

func LatestActiveDraft(ledger DraftLedger) (DraftEntry, bool) {
	for i := len(ledger.Entries) - 1; i >= 0; i-- {
		entry := ledger.Entries[i]
		if len(entry.Slots) > 0 && entry.Status == DraftStatusActive {
			return entry, true
		}
	}
	return DraftEntry{}, false
}

func SelectSlots(entry DraftEntry, positions []int) []SlotDraft {
	if len(entry.Slots) == 0 {
		return nil
	}
	if len(positions) == 0 {
		return append([]SlotDraft(nil), entry.Slots...)
	}
	wanted := map[int]bool{}
	for _, position := range positions {
		wanted[position] = true
	}
	out := []SlotDraft{}
	for _, slot := range entry.Slots {
		if wanted[slot.Position] {
			out = append(out, slot)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Position < out[j].Position })
	return out
}

func AppendDraftEntry(ledger DraftLedger, entry DraftEntry, maxEntries int) DraftLedger {
	if ledger.Version == 0 {
		ledger.Version = 1
	}
	ledger.Entries = append(ledger.Entries, entry)
	if maxEntries > 0 && len(ledger.Entries) > maxEntries {
		ledger.Entries = ledger.Entries[len(ledger.Entries)-maxEntries:]
	}
	return ledger
}

func normalizeDraftSlots(slots []SlotDraft, now time.Time) []SlotDraft {
	out := make([]SlotDraft, 0, len(slots))
	for i, slot := range slots {
		if slot.Position <= 0 {
			slot.Position = i + 1
		}
		if slot.CreatedAt.IsZero() {
			slot.CreatedAt = now
		}
		out = append(out, slot)
	}
	return out
}

func int64String(n int64, base int) string {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	if base < 2 || base > len(digits) {
		base = 10
	}
	if n == 0 {
		return "0"
	}
	negative := n < 0
	if negative {
		n = -n
	}
	buf := []byte{}
	b := int64(base)
	for n > 0 {
		buf = append([]byte{digits[n%b]}, buf...)
		n /= b
	}
	if negative {
		buf = append([]byte{'-'}, buf...)
	}
	return string(buf)
}
