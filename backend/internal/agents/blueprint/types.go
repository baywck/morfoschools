package blueprint

import (
	"time"

	domainblueprints "morfoschools/backend/internal/domain/blueprints"
)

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
	TurnState  *TurnState `json:"turnState,omitempty"`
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

type SlotSummary = domainblueprints.SlotSummary

type SlotDraft = domainblueprints.SlotDraft

type DraftLedger struct {
	Version int          `json:"version"`
	Entries []DraftEntry `json:"entries"`
}

type DraftEntry struct {
	ID              string      `json:"id"`
	SessionID       string      `json:"sessionId"`
	TenantID        string      `json:"tenantId,omitempty"`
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

type ProposalPlan = domainblueprints.ProposalPlan

type ProposalSource = domainblueprints.ProposalSource

const (
	ProposalSourceDraftLedger ProposalSource = domainblueprints.ProposalSourceDraftLedger
	ProposalSourceDB          ProposalSource = domainblueprints.ProposalSourceDB
	ProposalSourceUserMessage ProposalSource = domainblueprints.ProposalSourceUserMessage
)

type SlotEdit = domainblueprints.SlotEdit
