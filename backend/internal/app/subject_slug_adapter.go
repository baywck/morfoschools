package app

import domainsubjects "morfoschools/backend/internal/domain/subjects"

func slugifySubjectName(name string) string {
	return domainsubjects.SlugifyName(name)
}
