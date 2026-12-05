package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"fittracker-api/internal/loadprogression"
	"fittracker-api/internal/loadprogression/mock"
)

// acceptedSuggestion is a 10 -> 12.5 kg suggestion of exercise e1 accepted at
// the given instant; the exercise is already planned at 12.5 kg.
func acceptedSuggestion(id string, at time.Time) loadprogression.Suggestion {
	s := suggestion(id, "e1", loadprogression.StateAccepted, 10, 12.5)
	s.DecidedAt = &at

	return s
}

func newAppliedService() (*Service, *mock.SuggestionRepository) {
	svc, repo := newService()
	delete(repo.Suggestions, "s1")
	repo.Weights["e1"] = 12.5
	repo.ExerciseWorkouts["e1"] = mock.WorkoutKey(profileID, workoutID)

	return svc, repo
}

func TestListApplied(t *testing.T) {
	ctx := context.Background()
	decided := fixedNow.Add(-30 * time.Minute)

	t.Run("keeps an accepted suggestion still in effect", func(t *testing.T) {
		svc, repo := newAppliedService()
		repo.Suggestions["a1"] = acceptedSuggestion("a1", decided)

		got, err := svc.ListApplied(ctx, profileID, workoutID)
		if err != nil {
			t.Fatalf("ListApplied: %v", err)
		}
		if len(got) != 1 || got[0].ID != "a1" || got[0].State != loadprogression.StateAccepted {
			t.Errorf("got %v, want only a1", got)
		}
	})

	t.Run("empty is a non-nil slice", func(t *testing.T) {
		svc, _ := newAppliedService()

		got, err := svc.ListApplied(ctx, profileID, workoutID)
		if err != nil {
			t.Fatalf("ListApplied: %v", err)
		}
		if got == nil || len(got) != 0 {
			t.Errorf("got %#v, want empty non-nil slice", got)
		}
	})

	t.Run("a later execution ends it", func(t *testing.T) {
		svc, repo := newAppliedService()
		repo.Suggestions["a1"] = acceptedSuggestion("a1", decided)
		repo.Executions = []mock.Execution{
			{ProfileID: profileID, WorkoutID: workoutID, ExerciseID: "e1", CompletedAt: decided.Add(time.Minute)},
		}

		got, err := svc.ListApplied(ctx, profileID, workoutID)
		if err != nil {
			t.Fatalf("ListApplied: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("got %v, want none", got)
		}
	})

	t.Run("an earlier execution does not end it", func(t *testing.T) {
		svc, repo := newAppliedService()
		repo.Suggestions["a1"] = acceptedSuggestion("a1", decided)
		repo.Executions = []mock.Execution{
			{ProfileID: profileID, WorkoutID: workoutID, ExerciseID: "e1", CompletedAt: decided.Add(-time.Minute)},
		}

		got, err := svc.ListApplied(ctx, profileID, workoutID)
		if err != nil {
			t.Fatalf("ListApplied: %v", err)
		}
		if len(got) != 1 {
			t.Errorf("got %v, want a1", got)
		}
	})

	t.Run("instants are compared across offsets", func(t *testing.T) {
		svc, repo := newAppliedService()
		repo.Suggestions["a1"] = acceptedSuggestion("a1", decided)
		// Textually "later" (higher hour) but a chronologically earlier instant.
		zone := time.FixedZone("UTC+14", 14*3600)
		repo.Executions = []mock.Execution{
			{ProfileID: profileID, WorkoutID: workoutID, ExerciseID: "e1", CompletedAt: decided.Add(-time.Hour).In(zone)},
		}

		got, err := svc.ListApplied(ctx, profileID, workoutID)
		if err != nil {
			t.Fatalf("ListApplied: %v", err)
		}
		if len(got) != 1 {
			t.Errorf("got %v, want a1", got)
		}
	})

	t.Run("a later execution that skipped the exercise does not end it", func(t *testing.T) {
		svc, repo := newAppliedService()
		repo.Suggestions["a1"] = acceptedSuggestion("a1", decided)
		repo.Executions = []mock.Execution{
			{ProfileID: profileID, WorkoutID: workoutID, ExerciseID: "e1", Skipped: true, CompletedAt: decided.Add(time.Minute)},
		}

		got, err := svc.ListApplied(ctx, profileID, workoutID)
		if err != nil {
			t.Fatalf("ListApplied: %v", err)
		}
		if len(got) != 1 {
			t.Errorf("got %v, want a1", got)
		}
	})

	t.Run("an edited weight ends it", func(t *testing.T) {
		svc, repo := newAppliedService()
		repo.Suggestions["a1"] = acceptedSuggestion("a1", decided)
		repo.Weights["e1"] = 15

		got, err := svc.ListApplied(ctx, profileID, workoutID)
		if err != nil {
			t.Fatalf("ListApplied: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("got %v, want none", got)
		}
	})

	t.Run("an exercise no longer in the Treino is dropped", func(t *testing.T) {
		svc, repo := newAppliedService()
		repo.Suggestions["a1"] = acceptedSuggestion("a1", decided)
		// Still planned at 12.5 kg, but in another Treino now.
		repo.ExerciseWorkouts["e1"] = mock.WorkoutKey(profileID, "other-workout")

		got, err := svc.ListApplied(ctx, profileID, workoutID)
		if err != nil {
			t.Fatalf("ListApplied: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("got %v, want none", got)
		}
	})

	t.Run("only the latest accepted suggestion of an exercise counts", func(t *testing.T) {
		svc, repo := newAppliedService()
		repo.Suggestions["old"] = acceptedSuggestion("old", decided.Add(-time.Hour)) // 10 -> 12.5
		newer := suggestion("new", "e1", loadprogression.StateAccepted, 12.5, 15)
		newer.DecidedAt = &decided
		repo.Suggestions["new"] = newer

		// The weight matches only the older suggestion: the newer one decides, so none.
		got, err := svc.ListApplied(ctx, profileID, workoutID)
		if err != nil {
			t.Fatalf("ListApplied: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("got %v, want none", got)
		}

		repo.Weights["e1"] = 15
		got, err = svc.ListApplied(ctx, profileID, workoutID)
		if err != nil {
			t.Fatalf("ListApplied: %v", err)
		}
		if len(got) != 1 || got[0].ID != "new" {
			t.Errorf("got %v, want only new", got)
		}
	})

	t.Run("pending, rejected and other Treino suggestions are ignored", func(t *testing.T) {
		svc, repo := newAppliedService()
		repo.Suggestions["p"] = suggestion("p", "e1", loadprogression.StatePending, 10, 12.5)
		repo.Suggestions["r"] = suggestion("r", "e1", loadprogression.StateRejected, 10, 12.5)
		other := acceptedSuggestion("o", decided)
		other.WorkoutID = "other-workout"
		repo.Suggestions["o"] = other

		got, err := svc.ListApplied(ctx, profileID, workoutID)
		if err != nil {
			t.Fatalf("ListApplied: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("got %v, want none", got)
		}
	})

	t.Run("unknown Treino is a 404", func(t *testing.T) {
		svc, _ := newAppliedService()

		_, err := svc.ListApplied(ctx, profileID, "missing")
		requireStatus(t, err, 404)
	})

	t.Run("repository failure is a 500", func(t *testing.T) {
		svc, repo := newAppliedService()
		repo.ListAcceptedErr = errors.New("boom")

		_, err := svc.ListApplied(ctx, profileID, workoutID)
		requireStatus(t, err, 500)
	})
}
