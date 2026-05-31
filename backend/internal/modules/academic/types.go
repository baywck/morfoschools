package academic

type AuthContext struct {
	UserID string
}

type AcademicYearRow struct {
	ID        string  `json:"id"`
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	StartsOn  *string `json:"startsOn"`
	EndsOn    *string `json:"endsOn"`
	Status    string  `json:"status"`
	CreatedAt string  `json:"createdAt"`
}

type AcademicYearListFilter struct {
	Status string
	Limit  int
	Offset int
}

type CreateAcademicYearInput struct {
	Code     string
	Name     string
	StartsOn string
	EndsOn   string
}

type CreatedAcademicYear struct {
	ID     string
	Code   string
	Name   string
	Status string
}

type UpdateAcademicYearInput struct {
	Name     *string
	StartsOn *string
	EndsOn   *string
	Status   *string
}

type ClassSectionRow struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	GradeLevel        string  `json:"gradeLevel"`
	HomeroomTeacherID *string `json:"homeroomTeacherId"`
	Capacity          *int    `json:"capacity"`
	Status            string  `json:"status"`
	CreatedAt         string  `json:"createdAt"`
	TeacherName       string  `json:"teacherName"`
}

type ClassSectionListFilter struct {
	Search string
	Status string
	Limit  int
	Offset int
}

type CreateClassSectionInput struct {
	Name              string
	GradeLevel        string
	AcademicYearID    string
	HomeroomTeacherID *string
	Capacity          *int
}

type CreatedClassSection struct {
	ID         string
	Name       string
	GradeLevel string
	Status     string
}

type UpdateClassSectionInput struct {
	Name              *string
	GradeLevel        *string
	HomeroomTeacherID *string
	Capacity          *int
	Status            *string
}

type SubjectRef struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type CourseRow struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Description *string `json:"description"`
	Status      string  `json:"status"`
	PublishedAt *string `json:"publishedAt"`
	CreatedAt   string  `json:"createdAt"`
}

type CourseListFilter struct {
	Search string
	Status string
	Limit  int
	Offset int
}

type CreateCourseInput struct {
	Title       string
	Description string
	SubjectID   string
	UserID      string
}

type CreatedCourse struct {
	ID     string
	Title  string
	Status string
}

type UpdateCourseInput struct {
	Title       *string
	Description *string
}

type ProgramRow struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Description *string `json:"description"`
	Kind        string  `json:"kind"`
	Status      string  `json:"status"`
	GradeLevel  *string `json:"gradeLevel"`
	PublishedAt *string `json:"publishedAt"`
	CreatedAt   string  `json:"createdAt"`
}

type ProgramListFilter struct {
	Search string
	Status string
	Limit  int
	Offset int
}

type CreateProgramInput struct {
	Title       string
	Description string
	Kind        string
	GradeLevel  string
	SubjectID   string
	UserID      string
}

type CreatedProgram struct {
	ID     string
	Title  string
	Kind   string
	Status string
}

type UpdateProgramInput struct {
	Title       *string
	Description *string
	Kind        *string
	GradeLevel  *string
}
