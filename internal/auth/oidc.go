package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
)

type Principal struct {
	Subject  string   `json:"sub"`
	TenantID string   `json:"tenant_id"`
	Roles    []string `json:"roles,omitempty"`
}

type contextKey struct{}

func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(contextKey{}).(Principal)
	return p, ok
}

// WithPrincipal attaches a verified principal to a context. It is intended for
// trusted middleware composition and tests; never populate it from request data.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, contextKey{}, p)
}

// NewMiddleware validates bearer tokens against the configured OIDC issuer and audience.
// Development identity is available only when explicitly selected by AUTH_MODE=development.
func NewMiddleware(ctx context.Context, mode, issuer, audience string) (func(http.Handler) http.Handler, error) {
	if mode == "development" {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				p := Principal{Subject: "local-developer", TenantID: "local-development", Roles: []string{"developer"}}
				next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
			})
		}, nil
	}
	if mode != "oidc" {
		return nil, errors.New("AUTH_MODE must be explicitly set to oidc or development")
	}
	if strings.TrimSpace(issuer) == "" || strings.TrimSpace(audience) == "" {
		return nil, errors.New("OIDC_ISSUER and OIDC_AUDIENCE are required when AUTH_MODE=oidc")
	}
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, errors.New("could not initialize configured OIDC issuer")
	}
	verifier := provider.Verifier(&oidc.Config{ClientID: audience})
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			parts := strings.SplitN(header, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
				writeUnauthorized(w)
				return
			}
			token, err := verifier.Verify(r.Context(), strings.TrimSpace(parts[1]))
			if err != nil {
				writeUnauthorized(w)
				return
			}
			var claims struct {
				TenantID string   `json:"tenant_id"`
				Roles    []string `json:"roles"`
			}
			if err := token.Claims(&claims); err != nil || strings.TrimSpace(claims.TenantID) == "" {
				writeUnauthorized(w)
				return
			}
			p := Principal{Subject: token.Subject, TenantID: claims.TenantID, Roles: claims.Roles}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), contextKey{}, p)))
		})
	}, nil
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]string{"error":"unauthorized","message":"valid OIDC bearer token with tenant_id claim is required"})
}
