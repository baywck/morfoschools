package blueprint

func ApplyCreateSlotsCurriculum[T any](args T, status, source string, warnings []string, set func(T, string, string, []string) T) T {
	allWarnings := append([]string{}, warnings...)
	if ShouldWarnOfficialCPNotReady(status) {
		allWarnings = append(allWarnings, OfficialCPNotReadyWarning())
	}
	return set(args, status, source, allWarnings)
}
