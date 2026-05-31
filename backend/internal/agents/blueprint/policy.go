package blueprint

// Policy is the single source of truth for Blueprint Agent workflow limits and safety rules.
type Policy struct {
	MaxDraftSlots       int
	MaxProposalSlots    int
	MaxAuditIssues      int
	MaxSuggestedActions int
	AllowDelete         bool
	RequireProposal     bool
	RequireConfirmation bool
}

var DefaultPolicy = Policy{
	MaxDraftSlots:       30,
	MaxProposalSlots:    5,
	MaxAuditIssues:      5,
	MaxSuggestedActions: 3,
	AllowDelete:         false,
	RequireProposal:     true,
	RequireConfirmation: true,
}
