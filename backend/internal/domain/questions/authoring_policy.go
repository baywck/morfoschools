package questions

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	KDPatternNumericDot = "numeric_dot"
	KDPatternUnknown    = "unknown"
)

type KDPattern struct {
	Kind      string
	Prefix    string
	MaxSuffix int
}

type AuthoringPolicy struct {
	TenantID      string
	ExamID        string
	UsesKisiKisi  bool
	KDPattern     KDPattern
	QuestionRules QuestionRules
}

func DefaultAuthoringPolicy(tenantID, examID string) AuthoringPolicy {
	return AuthoringPolicy{
		TenantID:     tenantID,
		ExamID:       examID,
		UsesKisiKisi: false,
		KDPattern:    DetectKDPattern(nil),
		QuestionRules: QuestionRules{
			DefaultQuestionType:       "multiple_choice",
			MinStandaloneWords:        35,
			MinStandaloneSent:         2,
			RequireExplanation:        true,
			DefaultOptionCount:        5,
			AllowConstructedResponse:  false,
			RequireHomogeneousOptions: true,
		},
	}
}

func DetectKDPattern(codes []string) KDPattern {
	p := KDPattern{Kind: KDPatternUnknown}
	for _, raw := range codes {
		code := strings.TrimSpace(raw)
		if code == "" || strings.HasPrefix(code, "KOMP-") {
			continue
		}
		lastDot := strings.LastIndex(code, ".")
		if lastDot < 0 || lastDot >= len(code)-1 {
			continue
		}
		n, err := strconv.Atoi(code[lastDot+1:])
		if err != nil {
			continue
		}
		if n > p.MaxSuffix {
			p.Kind = KDPatternNumericDot
			p.Prefix = code[:lastDot+1]
			p.MaxSuffix = n
		}
	}
	return p
}

func (p AuthoringPolicy) NextCompetencyCode(fallbackPos int) string {
	if p.KDPattern.Kind == KDPatternNumericDot && p.KDPattern.Prefix != "" && p.KDPattern.MaxSuffix > 0 {
		return fmt.Sprintf("%s%d", p.KDPattern.Prefix, p.KDPattern.MaxSuffix+1)
	}
	return FallbackCompetencyCode(fallbackPos)
}

func InferNextCompetencyCode(codes []string, fallbackPos int) string {
	pattern := DetectKDPattern(codes)
	return AuthoringPolicy{KDPattern: pattern}.NextCompetencyCode(fallbackPos)
}

func FallbackCompetencyCode(pos int) string {
	return fmt.Sprintf("KD-%d", pos+1)
}
