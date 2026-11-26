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
	Search      string
	Status      string
	OwnerUserID string
	Limit       int
	Offset      int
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
	ID         string           `json:"id"`
	Title      string           `json:"title"`
	SortOrder  int              `json:"sortOrder"`
	UnlockMode string           `json:"unlockMode"`
	Items      []ProgramItemRow `json:"items"`
}

type ProgramItemRow struct {
	ID         string `json:"id"`
	ItemType   string `json:"itemType"`
	ItemID     string `json:"itemId"`
	Title      string `json:"title"`
	Status     string `json:"status"`
	SortOrder  int    `json:"sortOrder"`
	IsRequired bool   `json:"isRequired"`
}

type CreateProgramSectionInput struct {
	Title      string
	UnlockMode string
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
}

type CreateProgramItemInput struct {
	ItemType   string
	ItemID     string
	IsRequired *bool
}

type CreatedProgramItem struct {
	ID        string
	ItemType  string
	SortOrder int
}

type UpdateProgramItemInput struct {
	SortOrder  *int
	IsRequired *bool
}
