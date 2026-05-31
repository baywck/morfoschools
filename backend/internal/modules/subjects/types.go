package subjects

type SubjectRow struct {
	ID          string  `json:"id"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Status      string  `json:"status"`
	CreatedAt   string  `json:"createdAt"`
}

type TeacherRef struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
}

type ListFilter struct {
	Search string
	Status string
	Limit  int
	Offset int
}

type CreateInput struct {
	Name        string
	Description string
}

type CreatedSubject struct {
	ID     string
	Code   string
	Name   string
	Status string
}

type UpdateInput struct {
	Name        *string
	Description *string
	Status      *string
}
