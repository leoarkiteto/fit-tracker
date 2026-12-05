package handler_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"fittracker-api/internal/aiplanning"
	"fittracker-api/internal/aiplanning/handler"
	"fittracker-api/internal/aiplanning/mock"
	"fittracker-api/internal/aiplanning/service"
	"fittracker-api/pkg/auth"
)

func TestGenerateUsesTokenProfile(t *testing.T) {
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

	setup := func() (*http.ServeMux, *mock.Planner) {
		profiles := mock.NewProfileRepository()
		profiles.Profiles["A"] = aiplanning.Profile{Name: "Alice"}
		profiles.Profiles["B"] = aiplanning.Profile{Name: "Bob"}
		planner := mock.NewPlanner()
		mux := http.NewServeMux()
		handler.Router(mux, signer, service.New(profiles, mock.NewWorkoutWriter(), planner))
		return mux, planner
	}

	post := func(mux *http.ServeMux, bearer, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/ai/planning/generate", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	t.Run("token profile wins over body", func(t *testing.T) {
		mux, planner := setup()
		rec := post(mux, token("A"), `{"userProfileId":"B","goal":"strength"}`)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}
		if !strings.Contains(planner.LastUserPrompt, "Alice") || strings.Contains(planner.LastUserPrompt, "Bob") {
			t.Errorf("prompt = %q, want the token profile (Alice), not the body one", planner.LastUserPrompt)
		}
	})

	t.Run("empty token profile is unauthorized", func(t *testing.T) {
		mux, planner := setup()
		rec := post(mux, token(""), `{"userProfileId":"B","goal":"strength"}`)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401 (body %q)", rec.Code, rec.Body.String())
		}
		if planner.PlanCalls != 0 {
			t.Errorf("planner called %d times, want 0", planner.PlanCalls)
		}
	})
}
