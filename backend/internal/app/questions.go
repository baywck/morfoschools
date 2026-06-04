package app

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	questionsdomain "morfoschools/backend/internal/domain/questions"
	"net/http"

	examsmodule "morfoschools/backend/internal/modules/exams"
)

// Exam Questions — the core authoring surface. Supports four types:
//
//   multiple_choice : exactly 1 correct option, minimum 2 total (5 is UI default)
//   true_false      : two options, exactly one correct
//   short_answer    : free-text, optional reference answer for manual grading
//   essay           : free-text, no auto-grading
//
// Scoring modes (multiple_choice only):
//
//   correct_all  default: must select exactly all correct, no extras
//   correct_one  any single correct selection scores full points
//   percentage   score = points * (correct_selected / total_correct)
//                with optional wrong_penalty_pct subtracting
//                points * wrong_penalty_pct per wrong selection (clamped >=0)
//                or per-option points_weight when explicitly set
//
// Per-question shuffle override: if shuffle_options_override IS NOT NULL it
// wins over the parent exam.shuffle_options.
//
// Content hash: md5(lower(trim(content))) is stored in content_hash so the AI
// dupe-guard can ask "did I already create or propose this question text in
// this exam?" without scanning rows.

func (a *App) registerExamQuestionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/exams/{id}/questions", a.handleListQuestions)
	mux.HandleFunc("POST /api/v1/exams/{id}/questions", a.handleCreateQuestion)
	mux.HandleFunc("POST /api/v1/exams/{id}/questions/from-slot", a.handleCreateQuestionFromSlot)
	mux.HandleFunc("GET /api/v1/questions/{questionId}", a.handleGetQuestion)
	mux.HandleFunc("PATCH /api/v1/questions/{questionId}", a.handleUpdateQuestion)
	mux.HandleFunc("DELETE /api/v1/questions/{questionId}", a.handleDeleteQuestion)
	mux.HandleFunc("POST /api/v1/questions/{questionId}/options", a.handleCreateOption)
	mux.HandleFunc("PATCH /api/v1/options/{optionId}", a.handleUpdateOption)
	mux.HandleFunc("DELETE /api/v1/options/{optionId}", a.handleDeleteOption)
}

// --- Types ---

type questionOption struct {
	ID           string   `json:"id"`
	Content      string   `json:"content"`
	IsCorrect    bool     `json:"isCorrect"`
	SortOrder    int      `json:"sortOrder"`
	PointsWeight *float64 `json:"pointsWeight,omitempty"`
}

type questionStimulusRef struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type questionGroupRef struct {
	ID            string  `json:"id"`
	StimulusTitle *string `json:"stimulusTitle,omitempty"`
}

type questionRow struct {
	ID              string               `json:"id"`
	ExamID          string               `json:"examId"`
	SectionID       *string              `json:"sectionId"`
	GroupID         *string              `json:"groupId,omitempty"`
	QuestionType    string               `json:"questionType"`
	Content         string               `json:"content"`
	Explanation     *string              `json:"explanation"`
	CorrectAnswer   *string              `json:"correctAnswer,omitempty"`
	Rubric          json.RawMessage      `json:"rubric,omitempty"`
	Points          float64              `json:"points"`
	SortOrder       int                  `json:"sortOrder"`
	ScoringMode     string               `json:"scoringMode"`
	WrongPenaltyPct *float64             `json:"wrongPenaltyPct,omitempty"`
	ShuffleOpts     *bool                `json:"shuffleOptionsOverride,omitempty"`
	CorrectCount    int                  `json:"correctCount"`
	BlueprintSlotID *string              `json:"blueprintSlotId,omitempty"`
	StimulusID      *string              `json:"stimulusId,omitempty"`
	Slot            *questionSlotRef     `json:"slot,omitempty"`
	Stimulus        *questionStimulusRef `json:"stimulus,omitempty"`
	Group           *questionGroupRef    `json:"group,omitempty"`
	Options         []questionOption     `json:"options,omitempty"`
	CreatedAt       string               `json:"createdAt"`
}

// questionSlotRef is the embedded slot summary returned alongside a
// question whose blueprint_slot_id is set. Lets the frontend render the
// slot-first canvas without an N+1 lookup per question.
type questionSlotRef struct {
	ID                    string  `json:"id"`
	Position              int     `json:"position"`
	CompetencyCode        *string `json:"competencyCode,omitempty"`
	CompetencyDescription *string `json:"competencyDescription,omitempty"`
	Materi                *string `json:"materi,omitempty"`
	Indikator             *string `json:"indikator,omitempty"`
	CPElementID           *string `json:"cpElementId,omitempty"`
	CapaianPembelajaran   *string `json:"capaianPembelajaran,omitempty"`
	ElemenCP              *string `json:"elemenCp,omitempty"`
	TujuanPembelajaran    *string `json:"tujuanPembelajaran,omitempty"`
	MateriPokok           *string `json:"materiPokok,omitempty"`
	Kelas                 *string `json:"kelas,omitempty"`
	Semester              *string `json:"semester,omitempty"`
	IndikatorSoal         *string `json:"indikatorSoal,omitempty"`
	CognitiveLevel        *string `json:"cognitiveLevel,omitempty"`
	Difficulty            *string `json:"difficulty,omitempty"`
	QuestionType          *string `json:"questionType,omitempty"`
	Points                float64 `json:"points"`
	// Set when the parent blueprint was cloned from a template. The
	// frontend uses this signal to lock metadata edits on the slot
	// (template-locked vs auto-blueprint).
	FromTemplate bool `json:"fromTemplate"`
}

// HashContent is the exported alias for tools that need it (e.g. the
// one-shot normalize-questions cmd). Mirrors hashContent.
func HashContent(s string) string { return hashContent(s) }

// hashContent normalizes question text before hashing using
// questionsdomain.NormalizeQuestionContent() (Phase 9.13). The normalize step strips
// HTML, LaTeX wrappers, punctuation, polite prefixes, and collapses
// whitespace so paraphrase duplicates collide on hash. The hash is
// stored in content_hash; the same normalized form is also stored
// in content_normalized for trigram similarity.
func hashContent(s string) string {
	s = questionsdomain.NormalizeQuestionContent(s)
	if s == "" {
		return ""
	}
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

// --- List ---

// From questions_read_handlers.go
func (a *App) handleListQuestions(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleListQuestions(w, r)
}

func (a *App) handleGetQuestion(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleGetQuestion(w, r)
}

func (a *App) loadOptions(r *http.Request, questionID string) []questionOption {
	items := examsmodule.NewHandler(a.examModuleDeps()).LoadOptions(r, questionID)
	out := make([]questionOption, 0, len(items))
	for _, item := range items {
		out = append(out, questionOption(item))
	}
	return out
}

// From questions_delete_handler.go
func (a *App) handleDeleteQuestion(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleDeleteQuestion(w, r)
}

// --- Options CRUD ---

// validateOptionsAfterMutation simulates the option set after a CRUD
// mutation and runs validateQuestionPayload to catch invariant breaks.
// E.g. cannot reduce MCQ below 2 options or away from 1 correct option,
// cannot mark both true/false options correct.
//
// `simulated` is the post-mutation option list. The function loads the
// parent question type/content/scoringMode and validates against it.
func (a *App) validateOptionsAfterMutation(
	ctx context.Context, tenantID, questionID string, simulated []questionOption,
) (map[string]string, error) {
	converted := make([]examsmodule.QuestionOption, 0, len(simulated))
	for _, option := range simulated {
		converted = append(converted, examsmodule.QuestionOption{Content: option.Content, IsCorrect: option.IsCorrect, SortOrder: option.SortOrder, PointsWeight: option.PointsWeight})
	}
	return examsmodule.NewHandler(a.examModuleDeps()).ValidateOptionsAfterMutation(ctx, tenantID, questionID, converted)
}

// From question_options_handlers.go
func (a *App) handleCreateOption(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateOption(w, r)
}

func (a *App) handleUpdateOption(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUpdateOption(w, r)
}

func (a *App) handleDeleteOption(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleDeleteOption(w, r)
}

// From questions_create_from_slot_handler.go
func (a *App) handleCreateQuestionFromSlot(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateQuestionFromSlot(w, r)
}

// From question_moves.go
func (a *App) registerQuestionMoveRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/exams/{id}/questions/move", a.handleMoveQuestion)
	mux.HandleFunc("GET /api/v1/exams/{id}/groups", a.handleListExamGroups)
	mux.HandleFunc("POST /api/v1/exams/{id}/groups", a.handleCreateQuestionGroup)
	mux.HandleFunc("PATCH /api/v1/groups/{groupId}", a.handleUpdateQuestionGroup)
	mux.HandleFunc("DELETE /api/v1/groups/{groupId}", a.handleDeleteQuestionGroup)
}

func (a *App) handleListExamGroups(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleListExamGroups(w, r)
}

func (a *App) handleMoveQuestion(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleMoveQuestion(w, r)
}

func (a *App) handleCreateQuestionGroup(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateQuestionGroup(w, r)
}

func (a *App) handleUpdateQuestionGroup(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUpdateQuestionGroup(w, r)
}

func (a *App) handleDeleteQuestionGroup(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleDeleteQuestionGroup(w, r)
}
