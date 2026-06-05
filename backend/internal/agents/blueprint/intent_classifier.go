package blueprint

import (
	"context"
	"strings"
)

type TurnIntent string

const (
	IntentDraftBlueprintSlots           TurnIntent = "draft_blueprint_slots"
	IntentReviseActiveDraft             TurnIntent = "revise_active_draft"
	IntentCreateProposalFromActiveDraft TurnIntent = "create_proposal_from_active_draft"
	IntentConfirmPendingProposal        TurnIntent = "confirm_pending_proposal"
	IntentCancelPendingProposal         TurnIntent = "cancel_pending_proposal"
	IntentEditExistingSlots             TurnIntent = "edit_existing_slots"
	IntentCreateMoreSlots               TurnIntent = "create_more_slots"
	IntentAnswerQuestion                TurnIntent = "answer_question"
	IntentAskClarification              TurnIntent = "ask_clarification"
	IntentNoAction                      TurnIntent = "no_action"
)

type TurnIntentJSONOutput struct {
	Intent                TurnIntent `json:"intent"`
	Confidence            float64    `json:"confidence"`
	Reason                string     `json:"reason,omitempty"`
	DraftID               string     `json:"draftId,omitempty"`
	SlotPositions         []int      `json:"slotPositions,omitempty"`
	RevisionInstruction   string     `json:"revisionInstruction,omitempty"`
	RequiresClarification bool       `json:"requiresClarification,omitempty"`
}

type TurnState struct {
	HasActiveDraft     bool   `json:"hasActiveDraft"`
	ActiveDraftID      string `json:"activeDraftId,omitempty"`
	DraftSlotCount     int    `json:"draftSlotCount,omitempty"`
	HasPendingProposal bool   `json:"hasPendingProposal"`
	CurrentExamID      string `json:"currentExamId,omitempty"`
	CurrentRoute       string `json:"currentRoute,omitempty"`
}

func (a *Agent) classifyTurn(ctx context.Context, req Request, bpCtx Context) Mode {
	state := turnStateFromContext(req, bpCtx)
	prompt := IntentClassifierPrompt()
	var out TurnIntentJSONOutput
	if state.HasActiveDraft && isDraftProposalAcceptance(req.Message) {
		return ModeCreateProposal
	}
	if err := a.llm.CompleteJSON(ctx, LLMRequest{SystemPrompt: prompt, UserPrompt: req.Message, Context: contextWithTurnState(bpCtx, state), Mode: ModeDiscuss}, &out); err == nil {
		if mode, ok := modeFromTurnIntent(out.Intent, state); ok {
			return mode
		}
	}
	return classifyFallback(req, state)
}

func contextWithTurnState(bpCtx Context, state TurnState) Context {
	bpCtx.TurnState = &state
	return bpCtx
}

func turnStateFromContext(req Request, bpCtx Context) TurnState {
	state := TurnState{CurrentExamID: req.ExamID, CurrentRoute: req.Route}
	if entry, ok := LatestActiveDraft(bpCtx.Drafts); ok {
		state.HasActiveDraft = true
		state.ActiveDraftID = entry.ID
		state.DraftSlotCount = len(entry.Slots)
	}
	return state
}

func modeFromTurnIntent(intent TurnIntent, state TurnState) (Mode, bool) {
	switch intent {
	case IntentDraftBlueprintSlots, IntentCreateMoreSlots:
		return ModeDraft, true
	case IntentReviseActiveDraft:
		return ModeReviseDraft, true
	case IntentCreateProposalFromActiveDraft:
		if state.HasActiveDraft {
			return ModeCreateProposal, true
		}
		return ModeDiscuss, true
	case IntentEditExistingSlots:
		return ModeEditProposal, true
	case IntentConfirmPendingProposal:
		return ModeConfirm, true
	case IntentCancelPendingProposal, IntentNoAction, IntentAnswerQuestion, IntentAskClarification:
		return ModeDiscuss, true
	default:
		return "", false
	}
}

func classifyFallback(req Request, state TurnState) Mode {
	lower := strings.ToLower(req.Message)
	if state.HasActiveDraft && isShortAcceptance(lower) {
		return ModeCreateProposal
	}
	return Classify(req)
}

func IsDraftAcceptanceMessage(message string) bool {
	return isDraftProposalAcceptance(message)
}

func isDraftProposalAcceptance(message string) bool {
	lower := strings.ToLower(strings.TrimSpace(message))
	if lower == "" || containsDraftRevisionOrNegation(lower) {
		return false
	}
	if isShortAcceptance(lower) {
		return true
	}
	acceptancePhrases := []string{"simpan", "save", "ajukan", "proposal", "masukkan", "masukin", "pakai", "gunakan", "jadikan", "lanjut", "lanjutkan", "gas", "setuju"}
	return containsAny(lower, acceptancePhrases)
}

func containsDraftRevisionOrNegation(lower string) bool {
	blockers := []string{"jangan", "tidak", "nggak", "ga ", "gak", "belum", "nanti", "tunggu", "revisi", "perbaiki", "ubah", "ganti", "edit", "kurang"}
	return containsAny(lower, blockers)
}

func isShortAcceptance(lower string) bool {
	clean := strings.TrimSpace(strings.Trim(lower, ".!?,;: "))
	if clean == "" || len([]rune(clean)) > 24 {
		return false
	}
	acceptances := map[string]bool{
		"y": true, "ya": true, "iya": true, "yes": true, "yup": true,
		"ok": true, "oke": true, "okay": true, "sip": true, "gas": true,
		"lanjut": true, "lanjutkan": true, "boleh": true, "setuju": true,
		"simpan": true, "yes simpan": true, "oke simpan": true,
		"pakai itu": true, "yang tadi": true, "jadikan": true,
	}
	return acceptances[clean]
}

func IntentClassifierPrompt() string {
	return `You classify one Morfoschools blueprint chat turn into a strict JSON intent.
Return only JSON with keys: intent, confidence, reason, draftId, slotPositions, revisionInstruction, requiresClarification.
Allowed intent enum:
- draft_blueprint_slots
- revise_active_draft
- create_proposal_from_active_draft
- confirm_pending_proposal
- cancel_pending_proposal
- edit_existing_slots
- create_more_slots
- answer_question
- ask_clarification
- no_action

Decide semantically from the user's message and current context, not exact commands.
If the latest context contains an active blueprint draft and the user accepts it with words like y, ya, yes, oke, lanjut, gas, simpan, pakai itu, or similar, classify as create_proposal_from_active_draft.
If the user accepts but also asks to change/revise a draft item, classify as revise_active_draft.
If the user asks to create/generate new kisi-kisi or more slots, classify as draft_blueprint_slots or create_more_slots.
If the user asks to edit already-saved existing slots, classify as edit_existing_slots.
If the user says not to save, wait, cancel, or reject, classify as cancel_pending_proposal or no_action.
Never invent persistence. Backend will validate tenant, session, draft, proposal, RBAC, and CSRF.`
}
