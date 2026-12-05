package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"fittracker-api/internal/profile"
	"fittracker-api/internal/profile/mock"
	"fittracker-api/internal/profile/service"
	"fittracker-api/pkg/auth"
)

func newServer(t *testing.T) (*http.ServeMux, *auth.Signer) {
	t.Helper()

	signer, err := auth.NewSigner("test-secret-test-secret-test-secret")
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}

	repo := mock.NewProfileRepository()
	repo.Seed(&profile.Profile{ID: "A", Name: "Ann"})
	repo.Seed(&profile.Profile{ID: "B", Name: "Bob"})

	mux := http.NewServeMux()
	Router(mux, signer, service.New(repo))
	return mux, signer
}

func call(t *testing.T, mux *http.ServeMux, signer *auth.Signer, method, path, profileID string) *httptest.ResponseRecorder {
	t.Helper()

	token, _, err := signer.GenerateToken(auth.Claims{UserID: "u1", Email: "a@b.com", Name: "A", ProfileID: profileID})
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestGetByIDOwnAndOtherProfile(t *testing.T) {
	mux, signer := newServer(t)

	if got := call(t, mux, signer, http.MethodGet, "/api/profiles/A", "A"); got.Code != http.StatusOK {
		t.Errorf("own profile status = %d, want 200", got.Code)
	}
	if got := call(t, mux, signer, http.MethodGet, "/api/profiles/B", "A"); got.Code != http.StatusForbidden {
		t.Errorf("other profile status = %d, want 403", got.Code)
	}
	if got := call(t, mux, signer, http.MethodDelete, "/api/profiles/B", "A"); got.Code != http.StatusForbidden {
		t.Errorf("DELETE other profile status = %d, want 403", got.Code)
	}
	if got := call(t, mux, signer, http.MethodPut, "/api/profiles/B", "A"); got.Code != http.StatusForbidden {
		t.Errorf("PUT other profile status = %d, want 403", got.Code)
	}
}

func TestGetAllReturnsOnlyTheCallersProfile(t *testing.T) {
	mux, signer := newServer(t)

	got := call(t, mux, signer, http.MethodGet, "/api/profiles", "A")
	if got.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", got.Code)
	}
	var list []map[string]any
	if err := json.Unmarshal(got.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode %q: %v", got.Body.String(), err)
	}
	if len(list) != 1 || list[0]["id"] != "A" {
		t.Errorf("list = %s, want only profile A", got.Body.String())
	}
}

func TestGetAllIsEmptyWhenTheProfileDoesNotExistOrIsMissing(t *testing.T) {
	mux, signer := newServer(t)

	for _, profileID := range []string{"", "ghost"} {
		got := call(t, mux, signer, http.MethodGet, "/api/profiles", profileID)
		if got.Code != http.StatusOK || got.Body.String() != "[]\n" {
			t.Errorf("profileId %q: status = %d, body = %q, want 200 and []", profileID, got.Code, got.Body.String())
		}
	}
}
