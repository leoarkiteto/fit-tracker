package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"fittracker-api/pkg/auth"
	"fittracker-api/pkg/httpx"
)

func TestRequireAuthProfileOwnership(t *testing.T) {
	signer, err := auth.NewSigner("test-secret-test-secret-test-secret")
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}

	token := func(profileID string) string {
		tok, _, err := signer.GenerateToken(auth.Claims{UserID: "u1", Email: "a@b.com", Name: "A", ProfileID: profileID})
		if err != nil {
			t.Fatalf("generate token: %v", err)
		}
		return tok
	}

	ok := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/profiles/{profileId}/things", httpx.RequireAuth(signer, ok))
	mux.HandleFunc("GET /api/auth/me", httpx.RequireAuth(signer, ok))
	mux.HandleFunc("GET /api/profiles/{pid}/x", httpx.RequireAuth(signer, ok))

	cases := []struct {
		name   string
		path   string
		header string
		want   int
	}{
		{"own profile", "/api/profiles/A/things", "Bearer " + token("A"), http.StatusOK},
		{"other profile", "/api/profiles/B/things", "Bearer " + token("A"), http.StatusForbidden},
		{"token without profile", "/api/profiles/A/things", "Bearer " + token(""), http.StatusForbidden},
		{"plain route without profile", "/api/auth/me", "Bearer " + token(""), http.StatusOK},
		{"profile route with misnamed wildcard", "/api/profiles/A/x", "Bearer " + token("A"), http.StatusForbidden},
		{"no token", "/api/profiles/A/things", "", http.StatusUnauthorized},
		{"bad token", "/api/profiles/A/things", "Bearer nope", http.StatusUnauthorized},
		{"bad token on other profile", "/api/profiles/B/things", "Bearer nope", http.StatusUnauthorized},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, c.path, nil)
			if c.header != "" {
				req.Header.Set("Authorization", c.header)
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != c.want {
				t.Fatalf("status = %d, want %d (body %q)", rec.Code, c.want, rec.Body.String())
			}
			if c.want == http.StatusForbidden && strings.TrimSpace(rec.Body.String()) == "" {
				t.Errorf("403 body is empty, want the apperror message")
			}
		})
	}
}
