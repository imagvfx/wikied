package web

import (
	"errors"
	"net/http"

	"github.com/imagvfx/wikied"
)

// errorStatus returns the HTTP status code for an error from the repository.
// It returns 500 for an error that the client did not cause.
func errorStatus(err error) int {
	switch {
	case errors.Is(err, wikied.ErrInvalid):
		return http.StatusBadRequest
	case errors.Is(err, wikied.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, wikied.ErrExists),
		errors.Is(err, wikied.ErrConflict),
		errors.Is(err, wikied.ErrPageNotDeleted),
		errors.Is(err, wikied.ErrNoChange):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}
