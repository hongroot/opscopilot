package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDevelopmentModeInjectsExplicitLocalIdentity(t *testing.T) {
	middleware, err := NewMiddleware(context.Background(), "development", "", "")
	if err != nil { t.Fatal(err) }
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := FromContext(r.Context())
		if !ok || p.Subject != "local-developer" || p.TenantID != "local-development" { t.Fatalf("unexpected principal: %#v, ok=%v", p, ok) }
		w.WriteHeader(http.StatusNoContent)
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNoContent { t.Fatalf("status=%d", rec.Code) }
}

func TestOIDCModeRequiresIssuerAndAudience(t *testing.T) {
	_, err := NewMiddleware(context.Background(), "oidc", "", "")
	if err == nil { t.Fatal("expected missing OIDC configuration to fail closed") }
}

func TestUnknownAuthModeFailsClosed(t *testing.T) {
	_, err := NewMiddleware(context.Background(), "none", "", "")
	if err == nil { t.Fatal("expected unknown auth mode to fail closed") }
}
