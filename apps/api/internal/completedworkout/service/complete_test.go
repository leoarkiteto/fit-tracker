package service

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"fittracker-api/internal/completedworkout"
	"fittracker-api/internal/completedworkout/mock"
)

func ptr[T any](v T) *T { return &v }

// validSet builds a set that passes validation.
func validSet(number int) completedworkout.SetLog {
	return completedworkout.SetLog{
		SetNumber:     number,
		PlannedReps:   ptr(10),
		PlannedWeight: ptr(60.0),
		Reps:          10,
		Weight:        ptr(60.0),
	}
}

// validExercises builds two performed exercises (3 + 2 sets, five in total)
// and one skipped exercise.
func validExercises() []completedworkout.ExecutedExercise {
	return []completedworkout.ExecutedExercise{
		{
			ExerciseID:  ptr("e1"),
			Name:        "Supino reto",
			MuscleGroup: "chest",
			Sets:        []completedworkout.SetLog{validSet(1), validSet(2), validSet(3)},
		},
		{
			ExerciseID:  ptr("e2"),
			Name:        "Crucifixo",
			MuscleGroup: "chest",
			Sets:        []completedworkout.SetLog{validSet(1), validSet(2)},
		},
		{
			ExerciseID:  ptr("e3"),
			Name:        "Triceps",
			MuscleGroup: "arms",
			Skipped:     true,
		},
	}
}

func TestComplete_LegacyShape(t *testing.T) {
	repo := mock.NewCompletedWorkoutRepository()
	svc := newTestService(t, repo)

	before := time.Now()
	entry, created, err := svc.Complete(context.Background(), testProfileID, CompleteInput{
		WorkoutID:       "workout-1",
		DurationSeconds: 1845,
	})
	if err != nil {
		t.Fatalf("Complete() error = %v, want nil", err)
	}

	if !created {
		t.Error("created = false, want true")
	}
	if repo.SaveCalls != 1 {
		t.Errorf("SaveCalls = %d, want 1", repo.SaveCalls)
	}
	if entry.ID == "" {
		t.Error("ID = empty, want a generated id")
	}
	if entry.WorkoutID != "workout-1" {
		t.Errorf("WorkoutID = %q, want %q", entry.WorkoutID, "workout-1")
	}
	if entry.UserProfileID != testProfileID {
		t.Errorf("UserProfileID = %q, want %q", entry.UserProfileID, testProfileID)
	}
	if entry.DurationSeconds != 1845 {
		t.Errorf("DurationSeconds = %d, want 1845", entry.DurationSeconds)
	}
	if entry.Feedback != nil {
		t.Errorf("Feedback = %v, want nil", *entry.Feedback)
	}
	if entry.SessionID != nil {
		t.Errorf("SessionID = %v, want nil", *entry.SessionID)
	}
	if entry.CompletedAt.Before(before) || entry.CompletedAt.After(time.Now()) {
		t.Errorf("CompletedAt = %v, want the moment of the call", entry.CompletedAt)
	}
	// Stored in UTC, so executions compare by instant whatever the server's
	// zone. time.Now() carries time.Local even when the zone is UTC, so this
	// also fails on a UTC machine.
	if entry.CompletedAt.Location() != time.UTC {
		t.Errorf("CompletedAt location = %v, want UTC", entry.CompletedAt.Location())
	}
	if repo.Saved == nil || repo.Saved.ID != entry.ID {
		t.Error("the repository did not receive the created entry")
	} else if repo.Saved.CompletedAt.Location() != time.UTC {
		t.Errorf("saved CompletedAt location = %v, want UTC", repo.Saved.CompletedAt.Location())
	}
	if len(repo.SavedExercises) != 0 {
		t.Errorf("len(SavedExercises) = %d, want 0", len(repo.SavedExercises))
	}
	if repo.GetBySessionIDCalls != 0 {
		t.Errorf("GetBySessionIDCalls = %d, want 0 without a session id", repo.GetBySessionIDCalls)
	}
}

func TestComplete_StoresExercisesAndSets(t *testing.T) {
	repo := mock.NewCompletedWorkoutRepository()
	svc := newTestService(t, repo)
	input := CompleteInput{
		WorkoutID:       "workout-1",
		DurationSeconds: 2710,
		SessionID:       ptr("session-1"),
		Feedback:        ptr("ok"),
		Exercises:       validExercises(),
	}

	entry, created, err := svc.Complete(context.Background(), testProfileID, input)
	if err != nil {
		t.Fatalf("Complete() error = %v, want nil", err)
	}

	if !created {
		t.Error("created = false, want true")
	}
	if entry.Feedback == nil || *entry.Feedback != completedworkout.FeedbackOK {
		t.Errorf("Feedback = %v, want ok", entry.Feedback)
	}
	if entry.SessionID == nil || *entry.SessionID != "session-1" {
		t.Errorf("SessionID = %v, want session-1", entry.SessionID)
	}

	if len(repo.SavedExercises) != 3 {
		t.Fatalf("len(SavedExercises) = %d, want 3", len(repo.SavedExercises))
	}

	ids := map[string]bool{}
	sets := 0
	for i, exercise := range repo.SavedExercises {
		if exercise.ID == "" || ids[exercise.ID] {
			t.Errorf("exercise %d id = %q, want a unique generated id", i, exercise.ID)
		}
		ids[exercise.ID] = true

		if exercise.Position != i {
			t.Errorf("exercise %d Position = %d, want %d", i, exercise.Position, i)
		}

		for _, set := range exercise.Sets {
			sets++
			if set.ID == "" || ids[set.ID] {
				t.Errorf("exercise %d set id = %q, want a unique generated id", i, set.ID)
			}
			ids[set.ID] = true
		}
	}
	if sets != 5 {
		t.Errorf("sets = %d, want 5", sets)
	}

	if repo.SavedExercises[0].Name != "Supino reto" || !repo.SavedExercises[2].Skipped {
		t.Error("the snapshot data was not passed on to the repository")
	}
	if input.Exercises[0].ID != "" {
		t.Error("the caller's exercises were mutated")
	}
}

func TestComplete_EmptySessionIDIsIgnored(t *testing.T) {
	repo := mock.NewCompletedWorkoutRepository()
	svc := newTestService(t, repo)

	entry, created, err := svc.Complete(context.Background(), testProfileID, CompleteInput{
		WorkoutID: "workout-1",
		SessionID: ptr(""),
	})
	if err != nil {
		t.Fatalf("Complete() error = %v, want nil", err)
	}

	if !created || entry.SessionID != nil {
		t.Errorf("created = %v, SessionID = %v, want true and nil", created, entry.SessionID)
	}
}

func TestComplete_Validation(t *testing.T) {
	negative := -1.0
	negativeInt := -1

	tests := []struct {
		name      string
		input     CompleteInput
		exercises []completedworkout.ExecutedExercise
	}{
		{name: "empty workout id", input: CompleteInput{WorkoutID: "", DurationSeconds: 10}},
		{name: "negative duration", input: CompleteInput{WorkoutID: "w", DurationSeconds: -1}},
		{name: "unknown feedback", input: CompleteInput{WorkoutID: "w", Feedback: ptr("great")}},
		{name: "empty feedback", input: CompleteInput{WorkoutID: "w", Feedback: ptr("")}},
		{
			name: "exercise without name",
			exercises: []completedworkout.ExecutedExercise{
				{Name: "", Sets: []completedworkout.SetLog{validSet(1)}},
			},
		},
		{
			name: "skipped exercise with sets",
			exercises: []completedworkout.ExecutedExercise{
				{Name: "A", Skipped: true, Sets: []completedworkout.SetLog{validSet(1)}},
			},
		},
		{
			name:      "performed exercise without sets",
			exercises: []completedworkout.ExecutedExercise{{Name: "A"}},
		},
		{
			name: "set number zero",
			exercises: []completedworkout.ExecutedExercise{
				{Name: "A", Sets: []completedworkout.SetLog{validSet(0)}},
			},
		},
		{
			name: "negative set number",
			exercises: []completedworkout.ExecutedExercise{
				{Name: "A", Sets: []completedworkout.SetLog{validSet(-2)}},
			},
		},
		{
			name: "duplicate set number",
			exercises: []completedworkout.ExecutedExercise{
				{Name: "A", Sets: []completedworkout.SetLog{validSet(1), validSet(1)}},
			},
		},
		{
			name: "negative reps",
			exercises: []completedworkout.ExecutedExercise{
				{Name: "A", Sets: []completedworkout.SetLog{{SetNumber: 1, Reps: -1}}},
			},
		},
		{
			name: "negative weight",
			exercises: []completedworkout.ExecutedExercise{
				{Name: "A", Sets: []completedworkout.SetLog{{SetNumber: 1, Reps: 5, Weight: &negative}}},
			},
		},
		{
			name: "negative planned reps",
			exercises: []completedworkout.ExecutedExercise{
				{Name: "A", Sets: []completedworkout.SetLog{{SetNumber: 1, Reps: 5, PlannedReps: &negativeInt}}},
			},
		},
		{
			name: "negative planned weight",
			exercises: []completedworkout.ExecutedExercise{
				{Name: "A", Sets: []completedworkout.SetLog{{SetNumber: 1, Reps: 5, PlannedWeight: &negative}}},
			},
		},
		{
			name: "invalid exercise after a valid one",
			exercises: []completedworkout.ExecutedExercise{
				{Name: "A", Sets: []completedworkout.SetLog{validSet(1)}},
				{Name: "B", Sets: []completedworkout.SetLog{{SetNumber: 1, Reps: -1}}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mock.NewCompletedWorkoutRepository()
			svc := newTestService(t, repo)

			in := tt.input
			if tt.exercises != nil {
				in.WorkoutID = "workout-1"
				in.Exercises = tt.exercises
			}
			in.SessionID = ptr("session-1")

			_, created, err := svc.Complete(context.Background(), testProfileID, in)

			requireStatus(t, err, http.StatusBadRequest)
			if created {
				t.Error("created = true, want false")
			}
			if repo.SaveCalls != 0 {
				t.Errorf("SaveCalls = %d, want 0: nothing may be stored", repo.SaveCalls)
			}
			if repo.GetBySessionIDCalls != 0 {
				t.Errorf("GetBySessionIDCalls = %d, want 0: validation comes first", repo.GetBySessionIDCalls)
			}
		})
	}
}

func TestComplete_AcceptsEveryFeedback(t *testing.T) {
	for _, value := range []string{"light", "ok", "heavy"} {
		t.Run(value, func(t *testing.T) {
			svc := newTestService(t, mock.NewCompletedWorkoutRepository())

			entry, _, err := svc.Complete(context.Background(), testProfileID, CompleteInput{
				WorkoutID: "workout-1",
				Feedback:  ptr(value),
			})
			if err != nil {
				t.Fatalf("Complete() error = %v, want nil", err)
			}
			if entry.Feedback == nil || string(*entry.Feedback) != value {
				t.Errorf("Feedback = %v, want %q", entry.Feedback, value)
			}
		})
	}
}

func TestComplete_ReplaysKnownSession(t *testing.T) {
	repo := mock.NewCompletedWorkoutRepository()
	stored := completedworkout.CompletedWorkout{
		ID:              "completed-1",
		WorkoutID:       "workout-1",
		UserProfileID:   testProfileID,
		DurationSeconds: 100,
	}
	repo.Sessions[mock.SessionKey(testProfileID, "session-1")] = stored
	svc := newTestService(t, repo)

	entry, created, err := svc.Complete(context.Background(), testProfileID, CompleteInput{
		WorkoutID:       "workout-1",
		DurationSeconds: 999,
		SessionID:       ptr("session-1"),
		Exercises:       validExercises(),
	})
	if err != nil {
		t.Fatalf("Complete() error = %v, want nil", err)
	}

	if created {
		t.Error("created = true, want false on replay")
	}
	if entry.ID != "completed-1" || entry.DurationSeconds != 100 {
		t.Errorf("entry = %+v, want the stored execution", entry)
	}
	if repo.SaveCalls != 0 {
		t.Errorf("SaveCalls = %d, want 0: a replay stores nothing", repo.SaveCalls)
	}
}

func TestComplete_SameSessionOfAnotherProfileIsNotAReplay(t *testing.T) {
	repo := mock.NewCompletedWorkoutRepository()
	repo.Sessions[mock.SessionKey("profile-2", "session-1")] = completedworkout.CompletedWorkout{ID: "other"}
	svc := newTestService(t, repo)

	entry, created, err := svc.Complete(context.Background(), testProfileID, CompleteInput{
		WorkoutID: "workout-1",
		SessionID: ptr("session-1"),
	})
	if err != nil {
		t.Fatalf("Complete() error = %v, want nil", err)
	}

	if !created || entry.ID == "other" {
		t.Errorf("created = %v, ID = %q, want a new execution", created, entry.ID)
	}
}

func TestComplete_SecondCallWithSameSessionReplays(t *testing.T) {
	repo := mock.NewCompletedWorkoutRepository()
	svc := newTestService(t, repo)
	input := CompleteInput{WorkoutID: "workout-1", SessionID: ptr("session-1"), Exercises: validExercises()}

	first, created, err := svc.Complete(context.Background(), testProfileID, input)
	if err != nil || !created {
		t.Fatalf("first Complete() = created %v, error %v, want true and nil", created, err)
	}

	second, created, err := svc.Complete(context.Background(), testProfileID, input)
	if err != nil {
		t.Fatalf("second Complete() error = %v, want nil", err)
	}

	if created {
		t.Error("second created = true, want false")
	}
	if second.ID != first.ID {
		t.Errorf("second ID = %q, want %q", second.ID, first.ID)
	}
	if repo.SaveCalls != 1 {
		t.Errorf("SaveCalls = %d, want 1", repo.SaveCalls)
	}
}

func TestComplete_DuplicateSessionRaceReplays(t *testing.T) {
	repo := mock.NewCompletedWorkoutRepository()
	repo.ConcurrentSession = &completedworkout.CompletedWorkout{
		ID:            "winner",
		WorkoutID:     "workout-1",
		UserProfileID: testProfileID,
	}
	svc := newTestService(t, repo)

	entry, created, err := svc.Complete(context.Background(), testProfileID, CompleteInput{
		WorkoutID: "workout-1",
		SessionID: ptr("session-1"),
	})
	if err != nil {
		t.Fatalf("Complete() error = %v, want nil", err)
	}

	if created {
		t.Error("created = true, want false when another request won the race")
	}
	if entry.ID != "winner" {
		t.Errorf("ID = %q, want the winning execution", entry.ID)
	}
	if repo.GetBySessionIDCalls != 2 {
		t.Errorf("GetBySessionIDCalls = %d, want 2 (check, then re-read)", repo.GetBySessionIDCalls)
	}
}

func TestComplete_DuplicateSessionThatVanishedIsInternal(t *testing.T) {
	repo := mock.NewCompletedWorkoutRepository()
	repo.SaveErr = completedworkout.ErrDuplicateSession
	svc := newTestService(t, repo)

	_, created, err := svc.Complete(context.Background(), testProfileID, CompleteInput{
		WorkoutID: "workout-1",
		SessionID: ptr("session-1"),
	})

	requireStatus(t, err, http.StatusInternalServerError)
	if created {
		t.Error("created = true, want false")
	}
}

func TestComplete_RepositoryFailure(t *testing.T) {
	repo := mock.NewCompletedWorkoutRepository()
	repo.SaveErr = errors.New("database is gone")
	svc := newTestService(t, repo)

	_, _, err := svc.Complete(context.Background(), testProfileID, CompleteInput{
		WorkoutID:       "workout-1",
		DurationSeconds: 1845,
	})

	requireStatus(t, err, http.StatusInternalServerError)
}

func TestComplete_SessionLookupFailure(t *testing.T) {
	repo := mock.NewCompletedWorkoutRepository()
	repo.GetBySessionIDErr = errors.New("database is gone")
	svc := newTestService(t, repo)

	_, _, err := svc.Complete(context.Background(), testProfileID, CompleteInput{
		WorkoutID: "workout-1",
		SessionID: ptr("session-1"),
	})

	requireStatus(t, err, http.StatusInternalServerError)
	if repo.SaveCalls != 0 {
		t.Errorf("SaveCalls = %d, want 0", repo.SaveCalls)
	}
}
