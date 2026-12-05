package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"fittracker-api/internal/profile/mock"
)

func TestListOwn_ReturnsOwnProfile(t *testing.T) {
	repo, seeded := seededRepository(t)
	svc := newTestService(t, repo)

	profiles, err := svc.ListOwn(context.Background(), seeded.ID)
	if err != nil {
		t.Fatalf("ListOwn() error = %v, want nil", err)
	}

	if len(profiles) != 1 {
		t.Fatalf("len(profiles) = %d, want 1", len(profiles))
	}
	if profiles[0].ID != seeded.ID {
		t.Errorf("profiles[0].ID = %q, want %q", profiles[0].ID, seeded.ID)
	}
}

func TestListOwn_EmptyIDReturnsEmptyList(t *testing.T) {
	repo, _ := seededRepository(t)
	svc := newTestService(t, repo)

	profiles, err := svc.ListOwn(context.Background(), "")
	if err != nil {
		t.Fatalf("ListOwn() error = %v, want nil", err)
	}

	if profiles == nil || len(profiles) != 0 {
		t.Errorf("profiles = %#v, want empty non-nil slice", profiles)
	}
}

func TestListOwn_NotFoundReturnsEmptyList(t *testing.T) {
	svc := newTestService(t, mock.NewProfileRepository())

	profiles, err := svc.ListOwn(context.Background(), "missing")
	if err != nil {
		t.Fatalf("ListOwn() error = %v, want nil", err)
	}

	if profiles == nil || len(profiles) != 0 {
		t.Errorf("profiles = %#v, want empty non-nil slice", profiles)
	}
}

func TestListOwn_RepositoryFailure(t *testing.T) {
	repo, seeded := seededRepository(t)
	repo.GetByIDErr = errors.New("database is gone")
	svc := newTestService(t, repo)

	_, err := svc.ListOwn(context.Background(), seeded.ID)

	appErr := requireAppError(t, err)
	if appErr.Status != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", appErr.Status, http.StatusInternalServerError)
	}
}
