package web

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/imagvfx/wikied"
)

func TestErrorStatus(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{wikied.ErrInvalidSlug, http.StatusBadRequest},
		{wikied.ErrInvalidAuthor, http.StatusBadRequest},
		{wikied.ErrInvalidHash, http.StatusBadRequest},
		{wikied.ErrPageNotFound, http.StatusNotFound},
		{wikied.ErrRevisionNotFound, http.StatusNotFound},
		{wikied.ErrBlobNotFound, http.StatusNotFound},
		{wikied.ErrPageExists, http.StatusConflict},
		{wikied.ErrConflict, http.StatusConflict},
		{wikied.ErrPageNotDeleted, http.StatusConflict},
		{wikied.ErrNoChange, http.StatusConflict},
		{fmt.Errorf("%w: oz", wikied.ErrPageNotFound), http.StatusNotFound}, // wrapped with a target
		{errors.New("disk failure"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		got := errorStatus(tc.err)
		if got != tc.want {
			t.Errorf("errorStatus(%q) = %d, want %d", tc.err, got, tc.want)
		}
	}
}
