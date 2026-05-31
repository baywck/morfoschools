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

type ProgramSectionRow struct {
	ID         string
	Title      string
	SortOrder  int
	UnlockMode string
	IsRequired bool
	ItemsJSON  *string
}

type CreateProgramSectionInput struct {
	Title      string
	UnlockMode string
	IsRequired *bool
}

type CreatedProgramSection struct {
	ID        string
	Title     string
	SortOrder int
}

type UpdateProgramSectionInput struct {
	Title      *string
	SortOrder  *int
	UnlockMode *string
	IsRequired *bool
}

type CreateProgramItemInput struct {
	ItemType     string
	ItemID       string
	IsRequired   *bool
	PassingGrade *int
	MaxAttempts  *int
}

type CreatedProgramItem struct {
	ID        string
	ItemType  string
	SortOrder int
}

type UpdateProgramItemInput struct {
	SortOrder    *int
	IsRequired   *bool
	PassingGrade *int
	MaxAttempts  *int
}
