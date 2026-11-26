package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	chatagent "morfoschools/backend/internal/agents/chat"
	identitymodule "morfoschools/backend/internal/modules/identity"
	"morfoschools/backend/internal/platform/airuntime"
)

func (a *App) registerAIChatRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/ai/chat/stream", a.handleAIChatStream)
	mux.HandleFunc("GET /api/v1/ai/sessions", a.handleListAISessions)
	mux.HandleFunc("GET /api/v1/ai/sessions/{id}/messages", a.handleGetAISessionMessages)
	mux.HandleFunc("DELETE /api/v1/ai/sessions/{id}", a.handleDeleteAISession)
}

type aiChatRequest struct {
	SessionID string `json:"sessionId"`
	Message   string `json:"message"`
	Model     string `json:"model,omitempty"`
	Shadow    struct {
		Route          string            `json:"route"`
		ActiveEntities map[string]string `json:"activeEntities"`
	} `json:"shadow"`
}

func (a *App) resolveOrCreateSession(ctx context.Context, suppliedID, tenantID, userID, scopeKey string) (string, error) {
	return airuntime.ResolveOrCreateSession(ctx, airuntime.NewSQLStore(a.db), suppliedID, tenantID, userID, scopeKey)
}

type aiChatActorContext struct {
	DisplayName string            `json:"displayName,omitempty"`
	Email       string            `json:"email,omitempty"`
	Roles       []string          `json:"roles,omitempty"`
	Tenant      map[string]string `json:"tenant,omitempty"`
	Teacher     map[string]any    `json:"teacher,omitempty"`
}

func compactAIActorContext(actor identitymodule.ActorContext) aiChatActorContext {
	out := aiChatActorContext{
		DisplayName: actor.DisplayName,
		Email:       actor.Email,
		Roles:       append([]string(nil), actor.Roles...),
	}
	if actor.Tenant != nil {
		out.Tenant = map[string]string{"name": actor.Tenant.Name, "code": actor.Tenant.Code}
	}
	if actor.Teacher != nil {
		subjects := make([]string, 0, len(actor.Teacher.Subjects))
		for _, subject := range actor.Teacher.Subjects {
			label := strings.TrimSpace(subject.Name)
			if label == "" {
				label = strings.TrimSpace(subject.Code)
			}
			if label != "" {
				subjects = append(subjects, label)
			}
			if len(subjects) >= 8 {
				break
			}
		}
		out.Teacher = map[string]any{"subjects": subjects}
		if actor.Teacher.Specialization != "" {
			out.Teacher["specialization"] = actor.Teacher.Specialization
		}
	}
	return out
}

// aiCompressionConcurrency caps background context-compression jobs.
const aiCompressionConcurrency = 4

// aiChatMaxBodyBytes bounds a chat request body. Deliberately generous (1 MiB):
// a legitimate turn can carry a pasted 50–70-row kisi-kisi set (~150–200 KB)
// that the teacher wants audited or saved, and live turn input must never be
// trimmed. The cap only blocks pathological multi-megabyte bodies (cost/DoS).
const aiChatMaxBodyBytes = 1 << 20

// aiChatTurnsPerMinute bounds chat turns per user. Interactive turns take
// seconds to minutes each, so a real teacher stays far below this; it only
// stops scripted hammering of the LLM budget.
const aiChatTurnsPerMinute = 20

// aiChatStreamWriteDeadline bounds one SSE chat turn end to end. Must exceed
// the worst realistic multi-round tool turn (up to maxToolRounds provider
// round trips with reasoning); the server-wide WriteTimeout stays at its
// tighter default for every other route.
const aiChatStreamWriteDeadline = 30 * time.Minute

// aiChatInterruptedPartialMsg is persisted as the assistant message (and sent
// as the SSE error) when a turn dies AFTER mutations were committed, so the
// transcript stays truthful and the next turn knows work already landed.
const aiChatInterruptedPartialMsg = "Maaf, prosesnya terputus di tengah jalan, tetapi sebagian perubahan sudah tersimpan. Ketik 'lanjutkan' untuk meneruskan dari kondisi terakhir."

// aiChatLimiter is a per-user sliding-window limiter for chat turns.
type aiChatLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func newAIChatLimiter() *aiChatLimiter {
	return &aiChatLimiter{hits: make(map[string][]time.Time)}
}

func (l *aiChatLimiter) allow(userID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	recent := l.hits[userID][:0]
	for _, t := range l.hits[userID] {
		if now.Sub(t) < time.Minute {
			recent = append(recent, t)
		}
	}
	if len(recent) >= aiChatTurnsPerMinute {
		l.hits[userID] = recent
		return false
	}
	l.hits[userID] = append(recent, now)
	return true
}

type aiChatTurn struct {
	TenantID   string
	SessionID  string
	Store      airuntime.CompressionStore
	Compressed airuntime.CompressedContextRow
	Agent      chatagent.Agent
	LLM        appChatLLM
	Registry   chatagent.ToolRegistry
	Budgets    chatagent.Budgets
	Request    chatagent.Request
	// Mutations is incremented by the audited registry for every mutation
	// durably committed during this turn; the handler reads it on failure.
	Mutations *int
	// AppLinks are the in-app URLs tool results actually returned this turn —
	// the only links the answer may legitimately contain (see verifyAnswerLinks).
	AppLinks *[]string
}

type aiChatPrepError struct {
	LogMessage string
	ClientMsg  string
	Err        error
}

func (e aiChatPrepError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.ClientMsg
}

func (a *App) prepareAIChatTurn(ctx context.Context, auth *AuthContext, req aiChatRequest) (aiChatTurn, error) {
	tenantID := ""
	if auth.EffectiveTenantID != nil {
		tenantID = *auth.EffectiveTenantID
	}
	budgets := chatagent.DefaultBudgets()
	scopeKey := deriveAIScopeKey(req.Shadow.Route, req.Shadow.ActiveEntities)
	a.enrichMagicFocus(ctx, tenantID, req.Shadow.ActiveEntities)
	sessionID, err := a.resolveOrCreateSession(ctx, req.SessionID, tenantID, auth.UserID, scopeKey)
	if err != nil {
		return aiChatTurn{}, aiChatPrepError{LogMessage: "resolve ai session failed", ClientMsg: "Could not create session", Err: err}
	}
	if _, err := airuntime.AppendMessageReturningID(ctx, airuntime.NewSQLStore(a.db), sessionID, "user", req.Message, 0); err != nil {
		return aiChatTurn{}, aiChatPrepError{LogMessage: "append ai user message failed", ClientMsg: "Could not save message", Err: err}
	}
	store := airuntime.NewCompressionStore(airuntime.NewSQLStore(a.db))
	compressed, err := store.Load(ctx, sessionID, auth.UserID)
	if err != nil {
		return aiChatTurn{}, aiChatPrepError{LogMessage: "load ai compressed context failed", ClientMsg: "Could not load conversation context", Err: err}
	}
	recentRows, err := store.LoadRecentForPrompt(ctx, sessionID, auth.UserID, budgets.RecentRawHardCapMessages)
	if err != nil {
		return aiChatTurn{}, aiChatPrepError{LogMessage: "load ai recent messages failed", ClientMsg: "Could not load conversation context", Err: err}
	}
	recentRows = chatagent.TrimRowsByTokenAndMessageCap(recentRows, budgets.RecentRawHardCapTokens, budgets.RecentRawHardCapMessages)
	actorContext, err := identitymodule.LoadAuthenticatedActorContext(ctx, a.db, identitymodule.ActorContextInput{
		UserID:            auth.UserID,
		Email:             auth.Email,
		DisplayName:       auth.DisplayName,
		IsPlatformAdmin:   auth.IsPlatformAdmin,
		EffectiveTenantID: auth.EffectiveTenantID,
		Roles:             auth.Roles,
	})
	if err != nil {
		return aiChatTurn{}, aiChatPrepError{LogMessage: "load ai actor context failed", ClientMsg: "Could not load user context", Err: err}
	}
	llm := appChatLLM{app: a, auth: auth, tenantID: tenantID, model: req.Model}
	agent := chatagent.NewWithBudgets(llm, budgets)
	skillRegistry := chatagent.NewSkillRegistry()
	mutations := new(int)
	appLinks := new([]string)
	registry := auditedToolRegistry{
		next: chatagent.NewCompositeRegistry(
			skillRegistry,
			a.cpLookupRegistry(),
			a.examToolRegistry(auth, tenantID),
			a.blueprintToolRegistry(auth, tenantID),
			a.questionToolRegistry(auth, tenantID),
			a.courseToolRegistry(auth, tenantID),
			a.programToolRegistry(auth, tenantID),
		),
		store:     airuntime.NewToolExecutionStore(a.db),
		logger:    a.logger,
		mutations: mutations,
		appLinks:  appLinks,
	}
	return aiChatTurn{
		TenantID:   tenantID,
		SessionID:  sessionID,
		Store:      store,
		Compressed: compressed,
		Agent:      agent,
		LLM:        llm,
		Registry:   registry,
		Budgets:    budgets,
		Mutations:  mutations,
		AppLinks:   appLinks,
		Request: chatagent.Request{
			TenantID:          tenantID,
			UserID:            auth.UserID,
			SessionID:         sessionID,
			RequestID:         RequestID(ctx),
			Message:           req.Message,
			Route:             req.Shadow.Route,
			ActiveEntities:    req.Shadow.ActiveEntities,
			ActorContext:      compactAIActorContext(actorContext),
			SkillCatalog:      skillRegistry.Catalog(),
			CompressedContext: compressed.Content,
			RecentMessages:    toChatAgentMessages(recentRows),
		},
	}, nil
}

func (a *App) writeAIChatPrepError(w http.ResponseWriter, r *http.Request, err error) {
	prep, ok := err.(aiChatPrepError)
	if !ok {
		a.logger.Error("prepare ai chat failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "ai_error", "Could not prepare AI chat", r)
		return
	}
	a.logger.Error(prep.LogMessage, "error", prep.Err)
	writeErrorJSON(w, http.StatusInternalServerError, "ai_error", prep.ClientMsg, r)
}

func (a *App) handleAIChatStream(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	if !a.aiChatLimiter.allow(auth.UserID) {
		writeErrorJSON(w, http.StatusTooManyRequests, "rate_limited", "Terlalu banyak permintaan chat. Coba lagi sebentar lagi.", r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, aiChatMaxBodyBytes)
	var req aiChatRequest
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Message is required", r)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErrorJSON(w, http.StatusInternalServerError, "stream_unavailable", "Streaming is not supported", r)
		return
	}
	// A multi-round tool turn can legitimately stream past the server-wide
	// WriteTimeout (10 min). Extend the write deadline for this response only
	// instead of loosening the global slow-client defense.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(aiChatStreamWriteDeadline))

	startedAt := time.Now()
	timings := map[string]int64{}
	stageStartedAt := startedAt
	markStage := func(name string) {
		timings[name+"Ms"] = time.Since(stageStartedAt).Milliseconds()
		stageStartedAt = time.Now()
	}
	elapsedMs := func() int64 { return time.Since(startedAt).Milliseconds() }

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	writeAIChatStatus(w, flusher, "preparing", "Menyiapkan percakapan...", elapsedMs())

	turn, err := a.prepareAIChatTurn(r.Context(), auth, req)
	markStage("prepare")
	if err != nil {
		a.logger.Error("prepare ai chat stream failed", "error", err)
		_ = writeSSE(w, "error", map[string]any{"code": "ai_error", "message": "Could not prepare AI chat"})
		flusher.Flush()
		return
	}
	writeSSE(w, "ready", map[string]any{"sessionId": turn.SessionID})
	flusher.Flush()

	writeAIChatStatus(w, flusher, "building_prompt", "Membaca konteks halaman...", elapsedMs())
	messages := chatagent.BuildMessages(turn.Request)
	markStage("buildPrompt")

	estimatedPromptTokens := chatagent.EstimateMessagesTokens(messages)
	timings["estimatedPromptTokens"] = int64(estimatedPromptTokens)

	writeAIChatStatus(w, flusher, "generating", "AI sedang mulai menyusun jawaban...", elapsedMs())
	providerStartedAt := time.Now()
	firstDeltaSent := false
	firstReasoningSent := false
	onDelta := func(delta string) error {
		if delta == "" {
			return nil
		}
		if !firstDeltaSent {
			firstDeltaSent = true
			timings["providerFirstDeltaMs"] = time.Since(providerStartedAt).Milliseconds()
			timings["firstDeltaTotalMs"] = elapsedMs()
		}
		if err := writeSSE(w, "delta", map[string]any{"content": delta}); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	}
	onReasoning := func(delta string) error {
		if delta == "" {
			return nil
		}
		if !firstReasoningSent {
			firstReasoningSent = true
			timings["providerFirstReasoningDeltaMs"] = time.Since(providerStartedAt).Milliseconds()
			timings["firstReasoningDeltaTotalMs"] = elapsedMs()
		}
		if err := writeSSE(w, "reasoning_delta", map[string]any{"content": delta}); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	}
	// RunTurn drives the full tool-calling loop: the model may load a skill (or,
	// in phase 2, call a mutation tool) before streaming its final answer. It
	// builds the prompt from turn.Request internally; `messages` above is kept
	// only for prompt-token estimation.
	resp, err := chatagent.RunTurn(r.Context(), turn.LLM, turn.Registry, turn.Request, 0.7, turn.Budgets.ChatMaxOutputTokens, onDelta, onReasoning)
	markStage("providerStream")
	if err != nil {
		a.logger.Error("ai chat stream failed", "error", err, "mutations", *turn.Mutations, "timings", timings)
		clientMsg := "AI service unavailable"
		if *turn.Mutations > 0 {
			// Mutations from earlier rounds are already durable. Persist an
			// assistant message saying so, otherwise the transcript ends on the
			// user's request and the next turn has no idea work already landed.
			clientMsg = aiChatInterruptedPartialMsg
			if _, saveErr := airuntime.AppendMessageReturningID(context.WithoutCancel(r.Context()), airuntime.NewSQLStore(a.db), turn.SessionID, "assistant", aiChatInterruptedPartialMsg, 0); saveErr != nil {
				a.logger.Error("append ai interrupted assistant message failed", "error", saveErr)
			}
		}
		_ = writeSSE(w, "error", map[string]any{"code": "ai_error", "message": clientMsg, "timings": timings})
		flusher.Flush()
		return
	}
	if !firstDeltaSent {
		timings["providerFirstDeltaMs"] = -1
		timings["firstDeltaTotalMs"] = -1
	}
	streamMetrics := resp.StreamMetrics
	if streamMetrics.FirstEventMs >= 0 {
		timings["providerFirstEventMs"] = streamMetrics.FirstEventMs
	}
	if streamMetrics.FirstContentMs >= 0 {
		timings["providerFirstContentMs"] = streamMetrics.FirstContentMs
	}
	timings["providerPreludeEvents"] = int64(streamMetrics.PreludeEventCount)
	timings["providerReasoningPreludeEvents"] = int64(streamMetrics.ReasoningPreludeCount)
	timings["providerEmptyPreludeEvents"] = int64(streamMetrics.EmptyContentPreludeCount)
	content := resp.Content
	// correctedContent is non-empty only when the answer had to be rewritten.
	// The raw text already streamed as deltas, so the client is told to replace
	// what it rendered — otherwise the teacher keeps seeing the bogus link.
	correctedContent := ""
	if verified := verifyAnswerLinks(content, *turn.AppLinks, *turn.Mutations); verified != content {
		a.logger.Warn("ai answer referenced links no tool produced this turn",
			"sessionId", turn.SessionID, "mutations", *turn.Mutations, "toolLinks", len(*turn.AppLinks))
		content = verified
		correctedContent = verified
	}
	writeAIChatStatus(w, flusher, "saving", "Menyimpan jawaban...", elapsedMs())
	assistantMessageID, err := airuntime.AppendMessageReturningID(r.Context(), airuntime.NewSQLStore(a.db), turn.SessionID, "assistant", content, resp.Tokens)
	markStage("persistAssistant")
	if err != nil {
		a.logger.Error("append ai stream assistant message failed", "error", err)
		_ = writeSSE(w, "error", map[string]any{"code": "ai_error", "message": "Could not save AI response", "timings": timings})
		flusher.Flush()
		return
	}
	_ = airuntime.TouchSessionForUser(r.Context(), a.db, turn.SessionID, auth.UserID)
	timings["totalMs"] = elapsedMs()
	a.logger.Info("ai chat stream timings", "sessionId", turn.SessionID, "timings", timings)
	donePayload := map[string]any{"sessionId": turn.SessionID, "tokensUsed": resp.Tokens, "contextMaintenance": chatagent.ContextMaintenance{CompressionStatus: "deferred"}, "providerModel": streamMetrics.ReportedModel, "streamMetrics": streamMetrics, "timings": timings}
	if correctedContent != "" {
		donePayload["correctedContent"] = correctedContent
	}
	_ = writeSSE(w, "done", donePayload)
	flusher.Flush()

	// Context compression runs in the background so it never blocks the client's
	// stream. It uses its own context (surviving request completion) and is
	// bounded by a.compressionSem.
	a.scheduleAIChatContextMaintenance(turn, auth.UserID, assistantMessageID, estimatedPromptTokens)
}

// scheduleAIChatContextMaintenance runs context compression off the request
// path. When the concurrency limiter is saturated it skips this turn; the next
// turn will re-attempt compression since the marker only advances on success.
func (a *App) scheduleAIChatContextMaintenance(turn aiChatTurn, userID, assistantMessageID string, estimatedPromptTokens int) {
	select {
	case a.compressionSem <- struct{}{}:
	default:
		a.logger.Warn("ai context compression skipped: concurrency limit reached", "sessionId", turn.SessionID)
		return
	}
	go func() {
		defer func() { <-a.compressionSem }()
		defer func() {
			if rec := recover(); rec != nil {
				a.logger.Error("ai context compression panic", "sessionId", turn.SessionID, "recover", rec)
			}
		}()
		timeout := time.Duration(turn.Budgets.CompressionTimeoutSeconds+5) * time.Second
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		maintenance := a.maintainAIChatContext(ctx, turn.Agent, turn.Store, turn.SessionID, userID, turn.Compressed, assistantMessageID, estimatedPromptTokens)
		a.logger.Info("ai context compression finished", "sessionId", turn.SessionID, "status", maintenance.CompressionStatus, "durationMs", maintenance.CompressionDurationMs)
	}()
}

func writeAIChatStatus(w http.ResponseWriter, flusher http.Flusher, stage, message string, elapsedMs int64) {
	_ = writeSSE(w, "status", map[string]any{"stage": stage, "message": message, "elapsedMs": elapsedMs})
	flusher.Flush()
}

func writeSSE(w http.ResponseWriter, event string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
	return err
}

func (a *App) maintainAIChatContext(ctx context.Context, agent chatagent.Agent, store airuntime.CompressionStore, sessionID, userID string, compressed airuntime.CompressedContextRow, assistantMessageID string, estimatedPromptTokens int) chatagent.ContextMaintenance {
	maintenance := agent.MaintainContext(ctx, store, chatagent.MaintenanceRequest{
		SessionID:                  sessionID,
		UserID:                     userID,
		ExistingCompressedContent:  compressed.Content,
		CompressedThroughMessageID: compressed.ThroughMessageID,
		AssistantMessageID:         assistantMessageID,
		EstimatedPromptTokens:      estimatedPromptTokens,
	})
	if maintenance.CompressionAttempted && maintenance.CompressionStatus != "success" && maintenance.CompressionStatus != "stale" {
		a.logger.Warn("ai context compression did not complete", "status", maintenance.CompressionStatus)
	}
	return maintenance
}

func deriveAIScopeKey(route string, active map[string]string) string {
	key := "global"
	if active != nil {
		for _, k := range []string{"examId", "examID", "exam_id"} {
			if value := strings.TrimSpace(active[k]); value != "" {
				key = "exam:" + value
				break
			}
		}
		if key == "global" {
			if value := strings.TrimSpace(active["courseId"]); value != "" {
				key = "course:" + value
			} else if value := strings.TrimSpace(active["programId"]); value != "" {
				key = "program:" + value
			}
		}
	}
	// Magic-button turns run silently outside the chat panel; give them their
	// own session per exam so they never pollute the panel's conversation.
	if strings.TrimSpace(route) == "magic" {
		return "magic:" + key
	}
	return key
}
