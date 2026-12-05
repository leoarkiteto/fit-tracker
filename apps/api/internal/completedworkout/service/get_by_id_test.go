package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"fittracker-api/internal/completedworkout"
	"fittracker-api/internal/completedworkout/mock"
)

func seededExecution() completedworkout.Execution {
	return completedworkout.Execution{
		CompletedWorkout: completedworkout.CompletedWorkout{
			ID:            "completed-1",
			WorkoutID:     "workout-1",
			UserProfileID: testProfileID,
		},
		Exercises: []completedworkout.ExecutedExercise{
			{ID: "x1", Name: "Supino reto", Sets: []completedworkout.SetLog{{ID: "s1", SetNumber: 1, Reps: 10}}},
			{ID: "x2", Name: "Crucifixo", Skipped: true},
		},
	}
}

func TestGetByID_Found(t *testing.T) {
	repo := mock.NewCompletedWorkoutRepository()
	repo.Executions["completed-1"] = seededExecution()
	svc := newTestService(t, repo)

	execution, err := svc.GetByID(context.Background(), testProfileID, "completed-1")
	if err != nil {
		t.Fatalf("GetByID() error = %v, want nil", err)
	}

	if execution.ID != "completed-1" || len(execution.Exercises) != 2 {
		t.Fatalf("execution = %+v, want completed-1 with 2 exercises", execution)
	}
	if len(execution.Exercises[0].Sets) != 1 {
		t.Errorf("len(Sets) = %d, want 1", len(execution.Exercises[0].Sets))
	}
	if execution.Exercises[1].Sets == nil {
		t.Error("Sets of a skipped exercise = nil, want an empty slice")
	}
}

func TestGetByID_LegacyExecutionHasEmptyExercises(t *testing.T) {
	repo := mock.NewCompletedWorkoutRepository()
	repo.Executions["completed-1"] = completedworkout.Execution{
		CompletedWorkout: completedworkout.CompletedWorkout{ID: "completed-1", UserProfileID: testProfileID},
	}
	svc := newTestService(t, repo)

	execution, err := svc.GetByID(context.Background(), testProfileID, "completed-1")
	if err != nil {
		t.Fatalf("GetByID() error = %v, want nil", err)
	}

	if execution.Exercises == nil || len(execution.Exercises) != 0 {
		t.Errorf("Exercises = %#v, want a non-nil empty slice", execution.Exercises)
	}
}

func TestGetByID_NotFound(t *testing.T) {
	svc := newTestService(t, mock.NewCompletedWorkoutRepository())

	_, err := svc.GetByID(context.Background(), testProfileID, "missing")

	requireStatus(t, err, http.StatusNotFound)
}

func TestGetByID_OtherProfileIsNotFound(t *testing.T) {
	repo := mock.NewCompletedWorkoutRepository()
	repo.Executions["completed-1"] = seededExecution()
	svc := newTestService(t, repo)

	_, err := svc.GetByID(context.Background(), "profile-2", "completed-1")

	requireStatus(t, err, http.StatusNotFound)
}

func TestGetByID_RepositoryFailure(t *testing.T) {
	repo := mock.NewCompletedWorkoutRepository()
	repo.GetByIDErr = errors.New("database is gone")
	svc := newTestService(t, repo)

	_, err := svc.GetByID(context.Background(), testProfileID, "completed-1")

	requireStatus(t, err, http.StatusInternalServerError)
}
