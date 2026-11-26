package ai

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDoChatRequestTreatsWhitespaceChoiceContentAsEmptyProviderResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"   "},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()

	req, err := http.NewRequest(http.MethodPost, server.URL, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}

	_, err = DoChatRequest(req)
	if !errors.Is(err, ErrEmptyProviderResponse) {
		t.Fatalf("expected ErrEmptyProviderResponse, got %v", err)
	}
}

func TestDoChatRequestTreatsEmptyStreamContentAsEmptyProviderResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"\"},\"finish_reason\":null}]}\n\ndata: [DONE]\n\n"))
	}))
	defer server.Close()

	req, err := http.NewRequest(http.MethodPost, server.URL, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}

	_, err = DoChatRequest(req)
	if !errors.Is(err, ErrEmptyProviderResponse) {
		t.Fatalf("expected ErrEmptyProviderResponse, got %v", err)
	}
}

func TestDoChatRequestReturnsTypedStatusErrorOn500(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"message":"Internal server error"}}`))
	}))
	defer server.Close()

	req, err := http.NewRequest(http.MethodPost, server.URL, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}

	_, err = DoChatRequest(req)
	var statusErr *ProviderStatusError
	if !errors.As(err, &statusErr) {
		t.Fatalf("expected *ProviderStatusError, got %v (%T)", err, err)
	}
	if statusErr.StatusCode != 500 {
		t.Fatalf("expected status 500, got %d", statusErr.StatusCode)
	}
	if !IsRetryableProviderError(err) {
		t.Fatalf("expected 500 to be retryable")
	}
}

func TestDoStreamChatRequestReturnsTypedStatusErrorOnGatewayFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":{"message":"bad gateway"}}`))
	}))
	defer server.Close()

	req, err := http.NewRequest(http.MethodPost, server.URL, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}

	_, err = doStreamChatRequest(req, "", nil, nil)
	var statusErr *ProviderStatusError
	if !errors.As(err, &statusErr) || statusErr.StatusCode != 502 {
		t.Fatalf("expected *ProviderStatusError{502}, got %v", err)
	}
	if !IsRetryableProviderError(err) {
		t.Fatalf("expected 502 to be retryable")
	}
}

// TestDoStreamChatRequestRetryableOnMislabeledUpstream400 reproduces a
// real observed failure: the gateway returns HTTP 400 invalid_request_error
// whose body says the *upstream* model call failed — a transient outage
// mislabeled with a client-error status, not an actual malformed request.
func TestDoStreamChatRequestRetryableOnMislabeledUpstream400(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"[400]: {\"error\":{\"message\":\"Error from provider (Console): Upstream request failed\",\"type\":\"invalid_request_error\",\"param\":null,\"code\":\"invalid_request_error\"}}"}}`))
	}))
	defer server.Close()

	req, err := http.NewRequest(http.MethodPost, server.URL, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}

	_, err = doStreamChatRequest(req, "", nil, nil)
	var statusErr *ProviderStatusError
	if !errors.As(err, &statusErr) || statusErr.StatusCode != 400 {
		t.Fatalf("expected *ProviderStatusError{400}, got %v", err)
	}
	if !IsRetryableProviderError(err) {
		t.Fatalf("expected mislabeled upstream-failure 400 to be retryable")
	}
}

func TestIsRetryableProviderError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"empty provider response", ErrEmptyProviderResponse, true},
		{"wrapped empty provider response", fmt.Errorf("x: %w", ErrEmptyProviderResponse), true},
		{"429 too many requests", &ProviderStatusError{StatusCode: 429}, true},
		{"500 internal server error", &ProviderStatusError{StatusCode: 500}, true},
		{"502 bad gateway", &ProviderStatusError{StatusCode: 502}, true},
		{"503 service unavailable", &ProviderStatusError{StatusCode: 503}, true},
		{"504 gateway timeout", &ProviderStatusError{StatusCode: 504}, true},
		{"400 bad request, no body", &ProviderStatusError{StatusCode: 400}, false},
		{"400 genuine schema error does not retry", &ProviderStatusError{StatusCode: 400, Body: `{"error":{"message":"Invalid parameter: tool_choice"}}`}, false},
		{"400 mislabeled upstream forwarding failure retries", &ProviderStatusError{StatusCode: 400, Body: `{"error":{"message":"Error from provider (Console): Upstream request failed","type":"invalid_request_error"}}`}, true},
		{"401 unauthorized", &ProviderStatusError{StatusCode: 401}, false},
		{"generic error", errors.New("boom"), false},
		{"nil error", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsRetryableProviderError(tc.err); got != tc.want {
				t.Fatalf("IsRetryableProviderError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
