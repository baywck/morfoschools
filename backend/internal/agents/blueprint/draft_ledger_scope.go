package blueprint

func DraftLedgerScopeKey(examID string) string {
	if examID == "" {
		return "global"
	}
	return "exam:" + examID
}

func EnsureDraftLedgerVersion(ledger DraftLedger) DraftLedger {
	if ledger.Version == 0 {
		ledger.Version = 1
	}
	return ledger
}

func AppendDraftEntryWithDefaultLimit(ledger DraftLedger, entry DraftEntry) DraftLedger {
	return AppendDraftEntry(ledger, entry, 12)
}
