package portalserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSecurityHeadersAllowAdminImageBlobs(t *testing.T) {
	handler := securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/discussion/1", nil))
	csp := recorder.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "img-src 'self' data: blob:") {
		t.Fatalf("CSP does not allow authenticated admin image blobs: %q", csp)
	}
	if !strings.Contains(csp, "script-src 'self';") {
		t.Fatalf("CSP script restriction changed: %q", csp)
	}
}
