package app

import examsmodule "morfoschools/backend/internal/modules/exams"

func toExamsAuth(auth *AuthContext) examsmodule.AuthContext {
	if auth == nil {
		return examsmodule.AuthContext{}
	}
	return examsmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}
}
