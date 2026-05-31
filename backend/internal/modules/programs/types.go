package programs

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
