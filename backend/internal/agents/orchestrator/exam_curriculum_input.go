package orchestrator

import curriculummodule "morfoschools/backend/internal/modules/curriculum"

func ExamCurriculumInputFromModule(curr curriculummodule.ExamCurriculumContext) ExamCurriculumContextInput {
	out := ExamCurriculumContextInput{SubjectName: curr.SubjectName, GradeLevel: curr.GradeLevel, Phase: curr.Phase, CPStatus: curr.Status, CPSource: curr.Source, Warnings: curr.Warnings}
	if curr.Reference != nil {
		out.GeneralCP = curr.Reference.GeneralCP
	}
	for _, element := range curr.Elements {
		out.Elements = append(out.Elements, CurriculumElementInput{Name: element.Name, Content: element.Content})
	}
	return out
}
