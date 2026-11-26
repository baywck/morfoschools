package app

import (
	"context"
	"strings"
	"testing"

	chatagent "morfoschools/backend/internal/agents/chat"
	coursesmodule "morfoschools/backend/internal/modules/courses"
	"morfoschools/backend/internal/platform/aiaudit"
)

type fakeCourseStore struct {
	matches       []courseMatch
	status        string
	canWrite      bool
	outline       *coursesmodule.CourseDetail
	createdID     string
	targetSetTo   string
	sessionTarget string

	lastCreateInput coursesmodule.AICreateCourseInput
	createCalled    bool
	modulesCalled   bool
	lessonsCalled   bool
	updateCalled    bool
	lastLessons     []coursesmodule.AILessonCreate
	lastModuleID    string
	lessonModuleIDs []string
	lastLessonID    string
	lastPatch       coursesmodule.AILessonPatch
}

func (f *fakeCourseStore) FindCourses(context.Context, string, string, string, string, int) ([]courseMatch, error) {
	return f.matches, nil
}

func (f *fakeCourseStore) CourseStatusAndAccess(context.Context, string, string, []string, string) (string, bool, error) {
	return f.status, f.canWrite, nil
}

func (f *fakeCourseStore) CourseOutline(context.Context, string, string) (*coursesmodule.CourseDetail, error) {
	return f.outline, nil
}

func (f *fakeCourseStore) ResolveSubjectID(context.Context, string, string) (string, string, bool, error) {
	return "", "", false, nil
}

func (f *fakeCourseStore) CreateCourse(_ context.Context, in coursesmodule.AICreateCourseInput) (string, error) {
	f.createCalled = true
	f.lastCreateInput = in
	return f.createdID, nil
}

func (f *fakeCourseStore) CreateModules(context.Context, string, string, []coursesmodule.AIModuleCreate, aiaudit.Audit) (int, error) {
	f.modulesCalled = true
	return 1, nil
}

func (f *fakeCourseStore) CreateLessons(_ context.Context, _, _, moduleID string, lessons []coursesmodule.AILessonCreate, _ aiaudit.Audit) (int, error) {
	f.lessonsCalled = true
	f.lastModuleID = moduleID
	f.lessonModuleIDs = append(f.lessonModuleIDs, moduleID)
	f.lastLessons = lessons
	return len(lessons), nil
}

func (f *fakeCourseStore) UpdateLesson(_ context.Context, _, _, lessonID string, patch coursesmodule.AILessonPatch, _ aiaudit.Audit) error {
	f.updateCalled = true
	f.lastLessonID = lessonID
	f.lastPatch = patch
	return nil
}

func (f *fakeCourseStore) SetSessionTargetCourse(_ context.Context, _, _, courseID string) error {
	f.targetSetTo = courseID
	return nil
}

func (f *fakeCourseStore) LoadSessionTargetCourse(context.Context, string, string) (string, error) {
	return f.sessionTarget, nil
}

func newCourseRegistry(store courseToolStore, canWrite bool) courseToolRegistry {
	return courseToolRegistry{store: store, tenantID: "tenant-1", userID: "user-1", canWrite: canWrite}
}

func strp(s string) *string { return &s }

func sampleOutline() *coursesmodule.CourseDetail {
	d := &coursesmodule.CourseDetail{}
	d.Title = "Kursus A"
	d.Status = "draft"
	d.Modules = []coursesmodule.ModuleRow{{
		ID:    "mod-1",
		Title: "Bab 1",
		Lessons: []coursesmodule.LessonRow{{
			ID: "les-1", Title: "Pengantar", ContentType: "text", CompletionMode: "manual", Content: strp("<p>isi</p>"),
		}},
	}, {
		ID:    "mod-2",
		Title: "Bab 2",
	}}
	return d
}

func TestCourseSpecsHideMutationsWithoutPermission(t *testing.T) {
	reg := newCourseRegistry(&fakeCourseStore{}, false)
	for _, spec := range reg.Specs(chatagent.Request{}) {
		if spec.Mutating {
			t.Fatalf("mutating tool %q advertised without courses:write", spec.Name)
		}
	}
	reg = newCourseRegistry(&fakeCourseStore{}, true)
	names := map[string]bool{}
	for _, spec := range reg.Specs(chatagent.Request{}) {
		names[spec.Name] = true
	}
	for _, want := range []string{findCoursesToolName, getCourseOutlineToolName, createCourseToolName, createCourseModulesToolName, createCourseLessonsToolName, updateCourseLessonToolName} {
		if !names[want] {
			t.Fatalf("missing tool %q with write permission", want)
		}
	}
}

func TestFindCoursesSingleMatchSetsTargetWithoutLeakingID(t *testing.T) {
	store := &fakeCourseStore{matches: []courseMatch{{ID: "course-9", Title: "IPA Kelas 7", Status: "draft"}}}
	reg := newCourseRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{ID: "c", Name: findCoursesToolName, Arguments: `{}`})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.targetSetTo != "course-9" {
		t.Fatalf("expected target course-9, got %q", store.targetSetTo)
	}
	if strings.Contains(res.Content, "course-9") {
		t.Fatalf("result leaks raw id:\n%s", res.Content)
	}
}

// grade_level is optional metadata: it must reach the store when the teacher
// mentions a class (so the phase can be derived for CP lookup later), and stay
// empty — never blocking creation — when they don't.
func TestCreateCourseCarriesOptionalGradeLevel(t *testing.T) {
	store := &fakeCourseStore{createdID: "course-1"}
	reg := newCourseRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: createCourseToolName,
		Arguments: `{"title":"Pendidikan Pancasila Kelas 10","grade_level":"10"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if store.lastCreateInput.GradeLevel != "10" {
		t.Fatalf("expected grade_level 10 forwarded to store, got %q", store.lastCreateInput.GradeLevel)
	}
	if !strings.Contains(res.Content, "kelas: 10") {
		t.Fatalf("result should report the grade back to the agent, got: %s", res.Content)
	}

	// Omitted grade must not reject or invent a value.
	store = &fakeCourseStore{createdID: "course-2"}
	reg = newCourseRegistry(store, true)
	res, err = reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: createCourseToolName, Arguments: `{"title":"Orientasi Belajar"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome == "rejected" {
		t.Fatalf("course without grade must still be created, got: %s", res.Content)
	}
	if store.lastCreateInput.GradeLevel != "" {
		t.Fatalf("expected empty grade_level, got %q", store.lastCreateInput.GradeLevel)
	}
}

func TestCreateLessonsResolvesModuleByPositionAndTarget(t *testing.T) {
	store := &fakeCourseStore{status: "draft", canWrite: true, outline: sampleOutline(), sessionTarget: "course-1"}
	reg := newCourseRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: createCourseLessonsToolName,
		Arguments: `{"modules":[
			{"module_position":1,"lessons":[{"title":"Materi Inti","content_type":"text","content":"<p>a</p>"}]},
			{"module_position":2,"lessons":[{"title":"Lanjutan","content_type":"text","content":"<p>b</p>"}]}
		]}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome == "rejected" {
		t.Fatalf("unexpected rejection: %s", res.Content)
	}
	// One store call per module group, each resolved to the right module ID.
	if got := strings.Join(store.lessonModuleIDs, ","); got != "mod-1,mod-2" {
		t.Fatalf("expected lessons written to mod-1 then mod-2, got %q", got)
	}
	if store.lastLessons[0].CompletionMode != "manual" {
		t.Fatalf("expected default manual completion, got %q", store.lastLessons[0].CompletionMode)
	}
	if !strings.Contains(res.Content, "BERHASIL") || !strings.Contains(res.Content, "/app/courses/course-1") {
		t.Fatalf("expected BERHASIL + view link, got: %s", res.Content)
	}
}

func TestCreateLessonsStructuralRejectionsWithoutStoreCall(t *testing.T) {
	// Only STRUCTURAL / security errors reject; missing content/URL is an
	// allowed placeholder (covered by TestCreateVideoLessonPlaceholderAllowed).
	cases := []struct {
		name string
		args string
		want string
	}{
		{"javascript url refused", `{"modules":[{"module_position":1,"lessons":[{"title":"V","content_type":"video","content_url":"javascript:alert(1)"}]}]}`, "http(s)"},
		{"video_end only for video", `{"modules":[{"module_position":1,"lessons":[{"title":"T","content_type":"text","content":"x","completion_mode":"video_end"}]}]}`, "video"},
		{"read_through only for document", `{"modules":[{"module_position":1,"lessons":[{"title":"T","content_type":"text","content":"x","completion_mode":"read_through"}]}]}`, "document"},
		{"read_through provided non-pdf url", `{"modules":[{"module_position":1,"lessons":[{"title":"D","content_type":"document","content_url":"https://x.id/a.docx","completion_mode":"read_through"}]}]}`, "PDF"},
		{"timer provided zero minutes", `{"modules":[{"module_position":1,"lessons":[{"title":"T","content_type":"text","content":"x","completion_mode":"timer","min_view_minutes":0}]}]}`, "min_view_minutes"},
		{"position out of range", `{"modules":[{"module_position":9,"lessons":[{"title":"T","content_type":"text","content":"x"}]}]}`, "jangkauan"},
		// Validate-all-first: a bad SECOND module must leave the valid first
		// module unwritten too.
		{"invalid second module writes nothing", `{"modules":[
			{"module_position":1,"lessons":[{"title":"OK","content_type":"text","content":"x"}]},
			{"module_position":9,"lessons":[{"title":"T","content_type":"text","content":"x"}]}
		]}`, "jangkauan"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeCourseStore{status: "draft", canWrite: true, outline: sampleOutline(), sessionTarget: "course-1"}
			reg := newCourseRegistry(store, true)
			res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{ID: "c", Name: createCourseLessonsToolName, Arguments: tc.args})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if res.Outcome != "rejected" {
				t.Fatalf("expected rejection, got: %s", res.Content)
			}
			if !strings.Contains(res.Content, tc.want) {
				t.Fatalf("rejection should mention %q, got: %s", tc.want, res.Content)
			}
			if store.lessonsCalled {
				t.Fatal("store must not be called on validation failure")
			}
		})
	}
}

func TestCreateVideoLessonPlaceholderAllowed(t *testing.T) {
	// A video lesson without a URL is a valid draft placeholder; the result
	// tells the agent to gather the URL and fill it later.
	store := &fakeCourseStore{status: "draft", canWrite: true, outline: sampleOutline(), sessionTarget: "course-1"}
	reg := newCourseRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: createCourseLessonsToolName,
		Arguments: `{"modules":[{"module_position":2,"lessons":[{"title":"Video Fotosintesis","content_type":"video"}]}]}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome == "rejected" {
		t.Fatalf("video placeholder should be accepted, got rejection: %s", res.Content)
	}
	if !store.lessonsCalled {
		t.Fatal("store should be called for a valid placeholder lesson")
	}
	// Incomplete lessons are addressed by the group's module_position.
	if !strings.Contains(res.Content, "lesson 2.1") || !strings.Contains(res.Content, "perlu URL video") {
		t.Fatalf("result should flag the missing video URL at lesson 2.1, got: %s", res.Content)
	}
}

func TestCourseMutationsRejectedWhenNotDraft(t *testing.T) {
	store := &fakeCourseStore{status: "published", canWrite: true, sessionTarget: "course-1"}
	reg := newCourseRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: createCourseModulesToolName, Arguments: `{"modules":[{"title":"Bab"}]}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "published") {
		t.Fatalf("expected non-draft rejection, got: %s", res.Content)
	}
	if store.modulesCalled {
		t.Fatal("store must not be called for non-draft course")
	}
}

func TestCourseTargetFallsBackToSessionThenErrors(t *testing.T) {
	store := &fakeCourseStore{status: "draft", canWrite: true, sessionTarget: ""}
	reg := newCourseRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: createCourseModulesToolName, Arguments: `{"modules":[{"title":"Bab"}]}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "find_courses") {
		t.Fatalf("expected no-target rejection pointing at find_courses, got: %s", res.Content)
	}

	// Active page course wins even when the model passes nothing.
	store = &fakeCourseStore{status: "draft", canWrite: true, outline: sampleOutline()}
	reg = newCourseRegistry(store, true)
	res, err = reg.Execute(context.Background(),
		chatagent.Request{SessionID: "s1", ActiveEntities: map[string]string{"courseId": "course-7"}},
		chatagent.ToolCall{ID: "c", Name: getCourseOutlineToolName, Arguments: `{}`})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome == "rejected" {
		t.Fatalf("expected outline via active page target, got rejection: %s", res.Content)
	}
}

func TestUpdateLessonValidatesMergedState(t *testing.T) {
	// Setting completion_mode video_end on a lesson that stays type text is a
	// STRUCTURAL violation caught via the merged end state (the current text
	// lesson + the video_end field). Switching type to video without a URL is
	// deliberately NOT rejected — that's a valid placeholder edit.
	store := &fakeCourseStore{status: "draft", canWrite: true, outline: sampleOutline(), sessionTarget: "course-1"}
	reg := newCourseRegistry(store, true)
	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: updateCourseLessonToolName,
		Arguments: `{"module_position":1,"lesson_position":1,"fields":{"completion_mode":"video_end"}}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome != "rejected" || !strings.Contains(res.Content, "video") {
		t.Fatalf("expected merged-state structural rejection, got: %s", res.Content)
	}
	if store.updateCalled {
		t.Fatal("store must not be called on merged-state validation failure")
	}

	// Switching a text lesson to a video placeholder (no URL yet) is allowed.
	store = &fakeCourseStore{status: "draft", canWrite: true, outline: sampleOutline(), sessionTarget: "course-1"}
	reg = newCourseRegistry(store, true)
	res, err = reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: updateCourseLessonToolName,
		Arguments: `{"module_position":1,"lesson_position":1,"fields":{"content_type":"video"}}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome == "rejected" {
		t.Fatalf("switching to a video placeholder should be allowed, got: %s", res.Content)
	}
	if !store.updateCalled {
		t.Fatal("store should be called for a valid placeholder edit")
	}

	// Valid partial update addresses the lesson by position → resolved ID.
	store = &fakeCourseStore{status: "draft", canWrite: true, outline: sampleOutline(), sessionTarget: "course-1"}
	reg = newCourseRegistry(store, true)
	res, err = reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, chatagent.ToolCall{
		ID: "c", Name: updateCourseLessonToolName,
		Arguments: `{"module_position":1,"lesson_position":1,"fields":{"title":"Pengantar Baru"}}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Outcome == "rejected" {
		t.Fatalf("unexpected rejection: %s", res.Content)
	}
	if !store.updateCalled || store.lastLessonID != "les-1" {
		t.Fatalf("expected update of les-1, got called=%v id=%q", store.updateCalled, store.lastLessonID)
	}
}
