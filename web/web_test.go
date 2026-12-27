package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandler(t *testing.T) {
	cases := []struct {
		method   string
		path     string
		wantCode int
		wantBody string
	}{
		{"GET", "/", http.StatusOK, "wikied is running"},
		{"POST", "/", http.StatusMethodNotAllowed, ""},
		{"GET", "/@missing", http.StatusNotFound, ""},
	}
	h := NewHandler()
	for _, tc := range cases {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.wantCode {
			t.Errorf("%s %s code = %d, want %d", tc.method, tc.path, w.Code, tc.wantCode)
		}
		if !strings.Contains(w.Body.String(), tc.wantBody) {
			t.Errorf("%s %s body = %q, want %q", tc.method, tc.path, w.Body.String(), tc.wantBody)
		}
	}
}
