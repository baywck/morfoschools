package courses

type CourseRow struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Description *string `json:"description"`
	Status      string  `json:"status"`
	GradeLevel  *string `json:"gradeLevel"`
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
	GradeLevel  string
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
	GradeLevel  *string
}
