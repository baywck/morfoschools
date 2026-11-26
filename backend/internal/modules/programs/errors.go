package programs

import (
	"encoding/json"
	"errors"
	"net/http"
)

type ValidationError struct {
	Fields map[string]string
}

func (e ValidationError) Error() string { return "validation failed" }

type NotFoundError struct {
	Resource string
}

func (e NotFoundError) Error() string { return e.Resource + " not found" }

// ConflictError is a lifecycle transition the current state does not allow,
// e.g. unpublishing a program that is not published.
type ConflictError struct {
	Message string
}

func (e ConflictError) Error() string { return e.Message }

func (h *Handler) writeServiceError(w http.ResponseWriter, r *http.Request, err error, notFoundMessage string) bool {
	var validationErr ValidationError
	if errors.As(err, &validationErr) {
		h.deps.WriteValidation(w, validationErr.Fields, r)
		return true
	}
	var notFoundErr NotFoundError
	if errors.As(err, &notFoundErr) {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", notFoundMessage, r)
		return true
	}
	var conflictErr ConflictError
	if errors.As(err, &conflictErr) {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state", conflictErr.Message, r)
		return true
	}
	return false
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
