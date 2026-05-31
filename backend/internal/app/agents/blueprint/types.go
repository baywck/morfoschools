package blueprint

import "time"

type Mode string

const (
	ModeDiscuss        Mode = "discuss"
	ModeDraft          Mode = "draft"
	ModeAudit          Mode = "audit"
	ModeReviseDraft    Mode = "revise_draft"
	ModeCreateProposal Mode = "create_proposal"
	ModeEditProposal   Mode = "edit_proposal"
	ModeConfirm        Mode = "confirm"
)

type Request struct {
	TenantID  string
	UserID    string
	SessionID string
	ExamID    string
	Route     string
	Message   string
	Shadow    ShadowContext
}

type ShadowContext struct {
	Route          string
	ActiveEntities map[string]string
}

type Response struct {
	Message          Message
	SuggestedActions []SuggestedAction
	Proposal         *ProposalRef
	ProposalIDs      []string
	Mutated          bool
	Result           *WorkflowResult
	Tokens           int
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type SuggestedAction struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

type ProposalRef struct {
	ID               string `json:"id"`
	ProposalID       string `json:"proposalId"`
	Workflow         string `json:"workflow,omitempty"`
	ToolName         string `json:"toolName,omitempty"`
	Preview          string `json:"preview,omitempty"`
	ConfirmationText string `json:"confirmationText,omitempty"`
}

type WorkflowResult struct {
	Workflow string         `json:"workflow"`
	Data     map[string]any `json:"data,omitempty"`
}

type Context struct {
	Exam       ExamContext
	Curriculum CurriculumContext
	Blueprint  BlueprintContext
	Drafts     DraftLedger
	Audit      *AuditFacts
}

type ExamContext struct {
	ID          string
	SubjectName string
	GradeLevel  string
	Phase       string
	CPStatus    string
	CPSource    string
}

type CurriculumContext struct {
	Reference *CurriculumReference
	Elements  []CurriculumElement
	Warnings  []string
}

type CurriculumReference struct {
	GeneralCP string
}

type CurriculumElement struct {
	Name    string
	Content string
}

type BlueprintContext struct {
	ExistingSlotCount int
	Slots             []SlotSummary
	RequestedSlots    []SlotSummary
}

type SlotSummary struct {
	ID                  string
	Position            int
	ElemenCP            string
	CapaianPembelajaran string
	TujuanPembelajaran  string
	MateriPokok         string
	CognitiveLevel      string
	Difficulty          string
	IndikatorSoal       string
	QuestionType        string
	Connected           bool
}

type SlotDraft struct {
	Position            int       `json:"position"`
	CapaianPembelajaran string    `json:"capaianPembelajaran"`
	ElemenCP            string    `json:"elemenCp"`
	TujuanPembelajaran  string    `json:"tujuanPembelajaran"`
	MateriPokok         string    `json:"materiPokok"`
	CognitiveLevel      string    `json:"cognitiveLevel"`
	IndikatorSoal       string    `json:"indikatorSoal"`
	QuestionType        string    `json:"questionType"`
	Points              float64   `json:"points"`
	CreatedAt           time.Time `json:"createdAt,omitempty"`
}

type DraftLedger struct {
	Version int          `json:"version"`
	Entries []DraftEntry `json:"entries"`
}

type DraftEntry struct {
	ID              string      `json:"id"`
	SessionID       string      `json:"sessionId"`
	ExamID          string      `json:"examId"`
	Status          DraftStatus `json:"status"`
	Source          DraftSource `json:"source"`
	SourceMessageID string      `json:"sourceMessageId,omitempty"`
	Slots           []SlotDraft `json:"slots"`
	CreatedAt       time.Time   `json:"createdAt"`
}

type DraftStatus string

const (
	DraftStatusActive     DraftStatus = "active"
	DraftStatusProposed   DraftStatus = "proposed"
	DraftStatusConfirmed  DraftStatus = "confirmed"
	DraftStatusSuperseded DraftStatus = "superseded"
)

type DraftSource string

const (
	DraftSourceAssistant DraftSource = "assistant_draft"
	DraftSourceImported  DraftSource = "imported"
	DraftSourceRevised   DraftSource = "revised"
)

type AuditFacts struct {
	Source     string       `json:"source,omitempty"`
	TotalSlots int          `json:"totalSlots,omitempty"`
	TopIssues  []AuditIssue `json:"topIssues,omitempty"`
}

type AuditIssue struct {
	Severity  Severity `json:"severity"`
	Code      string   `json:"code"`
	Field     string   `json:"field,omitempty"`
	Positions []int    `json:"positions"`
	Message   string   `json:"message"`
}

type Severity string

const (
	SeverityCritical Severity = "critical"
	SeverityHigh     Severity = "high"
	SeverityMedium   Severity = "medium"
	SeverityLow      Severity = "low"
)

type ProposalPlan struct {
	Workflow string
	Source   ProposalSource
	Slots    []SlotDraft
	Items    []SlotEdit
	Notes    string
}

type ProposalSource string

const (
	ProposalSourceDraftLedger ProposalSource = "draft_ledger"
	ProposalSourceDB          ProposalSource = "db"
	ProposalSourceUserMessage ProposalSource = "user_message"
)

type SlotEdit struct {
	SlotID string
	Before SlotSummary
	After  SlotDraft
	Diff   []SlotEditDiff
}
