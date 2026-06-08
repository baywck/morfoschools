package app

func defaultInt(p *int, fallback int) int {
	if p != nil {
		return *p
	}
	return fallback
}
