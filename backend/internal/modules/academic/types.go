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
