package orchestrator

import "time"

func ProposalIsPending(status string) bool {
	return status == "pending"
}

func ProposalExpired(now, expiresAt time.Time) bool {
	return now.After(expiresAt)
}
