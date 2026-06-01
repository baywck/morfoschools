package curriculum

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

type KemendikCPResponse struct {
	Compiled struct {
		Params struct {
			Level   string `json:"level"`
			Subject string `json:"subject"`
			Phase   string `json:"phase"`
		} `json:"params"`
		Phase       string `json:"phase"`
		PDFList     []any  `json:"pdfList"`
		GeneralInfo string `json:"generalInfo"`
		Elements    []struct {
			Name    string `json:"name"`
			Content string `json:"content"`
		} `json:"elements"`
	} `json:"compiled"`
	Subject string `json:"subject"`
}

type KemendikCPFetchResult struct {
	URL      string
	Compiled map[string]any
	Payload  KemendikCPResponse
	Elements []SaveCPReferenceElement
}

func FetchKemendikCPReference(ctx context.Context, client HTTPDoer, levelCode, subjectCode, phase string) (KemendikCPFetchResult, map[string]string, error) {
	levelCode = NormalizeCPToken(levelCode)
	subjectCode = NormalizeCPToken(subjectCode)
	phase = strings.ToLower(strings.TrimSpace(phase))
	fields := map[string]string{}
	if levelCode == "" {
		fields["levelCode"] = "Level is required"
	}
	if subjectCode == "" {
		fields["subjectCode"] = "Subject is required"
	}
	if phase == "" {
		fields["phase"] = "Phase is required"
	}
	if len(fields) > 0 {
		return KemendikCPFetchResult{}, fields, nil
	}
	if client == nil {
		client = http.DefaultClient
	}
	url := KemendikCPReferenceURL(levelCode, subjectCode, phase)
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", "Morfoschools CP importer/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return KemendikCPFetchResult{}, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return KemendikCPFetchResult{}, nil, fmt.Errorf("provider status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return KemendikCPFetchResult{}, nil, err
	}
	var payload KemendikCPResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return KemendikCPFetchResult{}, nil, err
	}
	compiled := map[string]any{}
	_ = json.Unmarshal(body, &compiled)
	elements := make([]SaveCPReferenceElement, 0, len(payload.Compiled.Elements))
	for i, el := range payload.Compiled.Elements {
		elements = append(elements, SaveCPReferenceElement{Name: el.Name, Content: el.Content, SortOrder: i + 1})
	}
	return KemendikCPFetchResult{URL: url, Compiled: compiled, Payload: payload, Elements: elements}, nil, nil
}

func KemendikCPReferenceURL(levelCode, subjectCode, phase string) string {
	return fmt.Sprintf("https://guru.kemendikdasmen.go.id/kurikulum/referensi-penerapan/capaian-pembelajaran/%s/subject/%s/fase-%s.json", levelCode, subjectCode, phase)
}
