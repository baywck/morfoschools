package blueprint

import "strings"

func IsAuditRequest(messages ...string) bool {
	for _, message := range messages {
		lower := strings.ToLower(message)
		if strings.Contains(lower, "audit") || strings.Contains(lower, "cek") || strings.Contains(lower, "periksa") || strings.Contains(lower, "validasi") || strings.Contains(lower, "pastikan") {
			if strings.Contains(lower, "kisi") || strings.Contains(lower, "blueprint") || strings.Contains(lower, "slot") || strings.Contains(lower, "parameter") {
				return true
			}
		}
	}
	return false
}
