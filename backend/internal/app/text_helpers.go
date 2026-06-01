package app

import "morfoschools/backend/internal/platform/textutil"

func truncateForPrompt(s string, max int) string {
	return textutil.TruncateForPrompt(s, max)
}

func strPtrIfNotEmpty(value string) *string {
	return textutil.StringPtrIfNotEmpty(value)
}
