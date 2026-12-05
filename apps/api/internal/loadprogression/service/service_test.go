package service

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"fittracker-api/internal/loadprogression"
	"fittracker-api/internal/loadprogression/mock"
	"fittracker-api/pkg/apperror"
)

const (
	profileID = "profile-1"
	workoutID = "workout-1"
)

var fixedNow = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

// newService builds the service on a repository with one Treino, one exercise
// planned at 10 kg and one pending 10 -> 12.5 kg suggestion "s1".
func newService() (*Service, *mock.SuggestionRepository) {
	repo := mock.NewSuggestionRepository()
	repo.Workouts[mock.WorkoutKey(profileID, workoutID)] = true
	repo.Weights["e1"] = 10
	repo.Suggestions["s1"] = suggestion("s1", "e1", loadprogression.StatePending, 10, 12.5)

	svc := New(repo)
	svc.now = func() time.Time { return fixedNow }

	return svc, repo
}

func suggestion(id, exerciseID string, state loadprogression.State, previous, suggested float64) loadprogression.Suggestion {
	return loadprogression.Suggestion{
		ID:                 id,
		ProfileID:          profileID,
		WorkoutID:          workoutID,
		ExerciseID:         exerciseID,
		CompletedWorkoutID: "c1",
		Direction:          loadprogression.DirectionUp,
		Reason:             loadprogression.ReasonEasyMet,
		PreviousWeight:     previous,
		SuggestedWeight:    suggested,
		PlannedSets:        3,
		PlannedReps:        12,
		State:              state,
		CreatedAt:          fixedNow.Add(-time.Hour),
	}
}

func requireStatus(t *testing.T, err error, want int) {
	t.Helper()

	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("error = %v (%T), want *apperror.Error", err, err)
	}
	if appErr.Status != want {
		t.Errorf("status = %d, want %d (%s)", appErr.Status, want, appErr.Message)
	}
}

func TestGetPending(t *testing.T) {
	ctx := context.Background()

	t.Run("returns only the pending suggestions of the Treino", func(t *testing.T) {
		svc, repo := newService()
		repo.Suggestions["s2"] = suggestion("s2", "e2", loadprogression.StateRejected, 20, 22.5)
		other := suggestion("s3", "e3", loadprogression.StatePending, 20, 22.5)
		other.WorkoutID = "other-workout"
		repo.Suggestions["s3"] = other

		got, err := svc.GetPending(ctx, profileID, workoutID)
		if err != nil {
			t.Fatalf("GetPending: %v", err)
		}
		if len(got) != 1 || got[0].ID != "s1" {
			t.Errorf("pending = %+v, want only s1", got)
		}
	})

	t.Run("empty list, not nil, when none is pending", func(t *testing.T) {
		svc, repo := newService()
		delete(repo.Suggestions, "s1")

		got, err := svc.GetPending(ctx, profileID, workoutID)
		if err != nil {
			t.Fatalf("GetPending: %v", err)
		}
		if got == nil || len(got) != 0 {
			t.Errorf("pending = %#v, want empty non-nil slice", got)
		}
	})

	t.Run("404 for a Treino of another profile", func(t *testing.T) {
		svc, _ := newService()

		_, err := svc.GetPending(ctx, "profile-2", workoutID)
		requireStatus(t, err, http.StatusNotFound)
	})

	t.Run("500 when the repository fails", func(t *testing.T) {
		svc, repo := newService()
		repo.ListPendingErr = errors.New("db down")

		_, err := svc.GetPending(ctx, profileID, workoutID)
		requireStatus(t, err, http.StatusInternalServerError)
	})
}

func TestAccept(t *testing.T) {
	ctx := context.Background()

	t.Run("applies the suggested weight and returns the accepted suggestion", func(t *testing.T) {
		svc, repo := newService()

		got, err := svc.Accept(ctx, profileID, workoutID, "s1")
		if err != nil {
			t.Fatalf("Accept: %v", err)
		}
		if got.State != loadprogression.StateAccepted || got.DecidedAt == nil || !got.DecidedAt.Equal(fixedNow) {
			t.Errorf("suggestion = %+v, want accepted at %v", got, fixedNow)
		}
		if repo.Weights["e1"] != 12.5 {
			t.Errorf("weight = %v, want 12.5", repo.Weights["e1"])
		}
		if repo.Suggestions["s1"].State != loadprogression.StateAccepted {
			t.Errorf("stored state = %s, want accepted", repo.Suggestions["s1"].State)
		}
	})

	t.Run("a second accept is 409 and leaves the weight alone", func(t *testing.T) {
		svc, repo := newService()
		if _, err := svc.Accept(ctx, profileID, workoutID, "s1"); err != nil {
			t.Fatalf("first Accept: %v", err)
		}

		_, err := svc.Accept(ctx, profileID, workoutID, "s1")
		requireStatus(t, err, http.StatusConflict)
		if repo.Weights["e1"] != 12.5 {
			t.Errorf("weight = %v, want 12.5", repo.Weights["e1"])
		}
	})

	t.Run("a rejected suggestion cannot be accepted", func(t *testing.T) {
		svc, repo := newService()
		repo.Suggestions["s1"] = suggestion("s1", "e1", loadprogression.StateRejected, 10, 12.5)

		_, err := svc.Accept(ctx, profileID, workoutID, "s1")
		requireStatus(t, err, http.StatusConflict)
		if repo.AcceptCalls != 0 {
			t.Errorf("repository Accept calls = %d, want 0", repo.AcceptCalls)
		}
	})

	t.Run("409 when the planned weight changed", func(t *testing.T) {
		svc, repo := newService()
		repo.Weights["e1"] = 11

		_, err := svc.Accept(ctx, profileID, workoutID, "s1")
		if !errors.Is(err, loadprogression.ErrStaleWeight) {
			t.Fatalf("error = %v, want ErrStaleWeight", err)
		}
		requireStatus(t, err, http.StatusConflict)
		if repo.Weights["e1"] != 11 || repo.Suggestions["s1"].State != loadprogression.StatePending {
			t.Errorf("weight = %v, state = %s, want 11 and pending", repo.Weights["e1"], repo.Suggestions["s1"].State)
		}
	})

	t.Run("404 for an unknown suggestion", func(t *testing.T) {
		svc, _ := newService()

		_, err := svc.Accept(ctx, profileID, workoutID, "nope")
		if !errors.Is(err, loadprogression.ErrSuggestionNotFound) {
			t.Fatalf("error = %v, want ErrSuggestionNotFound", err)
		}
	})

	t.Run("404 for a suggestion of another Treino", func(t *testing.T) {
		svc, repo := newService()
		repo.Workouts[mock.WorkoutKey(profileID, "workout-2")] = true

		_, err := svc.Accept(ctx, profileID, "workout-2", "s1")
		requireStatus(t, err, http.StatusNotFound)
	})

	t.Run("404 for a Treino of another profile", func(t *testing.T) {
		svc, _ := newService()

		_, err := svc.Accept(ctx, "profile-2", workoutID, "s1")
		if !errors.Is(err, loadprogression.ErrWorkoutNotFound) {
			t.Fatalf("error = %v, want ErrWorkoutNotFound", err)
		}
	})

	t.Run("500 when the repository fails", func(t *testing.T) {
		svc, repo := newService()
		repo.AcceptErr = errors.New("db down")

		_, err := svc.Accept(ctx, profileID, workoutID, "s1")
		requireStatus(t, err, http.StatusInternalServerError)
	})
}

func TestReject(t *testing.T) {
	ctx := context.Background()

	t.Run("marks it rejected and keeps the weight", func(t *testing.T) {
		svc, repo := newService()

		got, err := svc.Reject(ctx, profileID, workoutID, "s1")
		if err != nil {
			t.Fatalf("Reject: %v", err)
		}
		if got.State != loadprogression.StateRejected || got.DecidedAt == nil || !got.DecidedAt.Equal(fixedNow) {
			t.Errorf("suggestion = %+v, want rejected at %v", got, fixedNow)
		}
		if repo.Weights["e1"] != 10 {
			t.Errorf("weight = %v, want 10", repo.Weights["e1"])
		}
	})

	t.Run("rejecting or accepting again is 409", func(t *testing.T) {
		svc, _ := newService()
		if _, err := svc.Reject(ctx, profileID, workoutID, "s1"); err != nil {
			t.Fatalf("first Reject: %v", err)
		}

		_, err := svc.Reject(ctx, profileID, workoutID, "s1")
		requireStatus(t, err, http.StatusConflict)
		_, err = svc.Accept(ctx, profileID, workoutID, "s1")
		requireStatus(t, err, http.StatusConflict)
	})

	t.Run("404 for an unknown suggestion", func(t *testing.T) {
		svc, _ := newService()

		_, err := svc.Reject(ctx, profileID, workoutID, "nope")
		requireStatus(t, err, http.StatusNotFound)
	})

	t.Run("404 for a Treino of another profile", func(t *testing.T) {
		svc, _ := newService()

		_, err := svc.Reject(ctx, "profile-2", workoutID, "s1")
		requireStatus(t, err, http.StatusNotFound)
	})

	t.Run("500 when the repository fails", func(t *testing.T) {
		svc, repo := newService()
		repo.GetErr = errors.New("db down")

		_, err := svc.Reject(ctx, profileID, workoutID, "s1")
		requireStatus(t, err, http.StatusInternalServerError)
	})
}
