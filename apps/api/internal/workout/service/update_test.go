package service

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"sort"
	"testing"

	"fittracker-api/internal/workout"
	"fittracker-api/internal/workout/mock"
	"fittracker-api/pkg/apperror"
)

// twoExerciseWorkout returns a workout with exercises e1 (40 kg, 4x8) and e2
// (no weight, 3x12).
func twoExerciseWorkout() workout.Workout {
	w := sampleWorkout()
	w.Exercises = append(w.Exercises, workout.Exercise{
		ID:          "e2",
		Name:        "Push-up",
		MuscleGroup: "chest",
		Sets:        3,
		Reps:        12,
		RestSeconds: 60,
	})
	w.Exercises[0].ID = "e1"

	return w
}

func sortedDiscard(repo *mock.WorkoutRepository) []string {
	out := append([]string(nil), repo.UpdateDiscarded...)
	sort.Strings(out)

	return out
}

func TestUpdate_KeepsOwnedIDsAndGeneratesNewOnes(t *testing.T) {
	repo := mock.NewWorkoutRepository()
	repo.Seed(twoExerciseWorkout())
	svc := newTestService(t, repo)

	submitted := twoExerciseWorkout()
	submitted.ID = ""
	submitted.Name = "Push day v2"
	submitted.Exercises[0].Name = "Flat bench press"
	submitted.Exercises = append(submitted.Exercises,
		workout.Exercise{Name: "Dips", Sets: 3, Reps: 10},
		workout.Exercise{ID: "from-another-workout", Name: "Fly", Sets: 3, Reps: 10},
	)

	if err := svc.Update(context.Background(), "workout-1", testProfileID, &submitted); err != nil {
		t.Fatalf("Update() error = %v, want nil", err)
	}

	if repo.UpdateCalls != 1 {
		t.Errorf("UpdateCalls = %d, want 1", repo.UpdateCalls)
	}
	if repo.UpdatedID != "workout-1" || repo.UpdatedProfileID != testProfileID {
		t.Errorf("repository got (id=%q, profile=%q), want (workout-1, %q)", repo.UpdatedID, repo.UpdatedProfileID, testProfileID)
	}
	if submitted.ID != "workout-1" {
		t.Errorf("ID = %q, want the id from the path", submitted.ID)
	}
	if len(submitted.Exercises) != 4 {
		t.Fatalf("len(Exercises) = %d, want 4", len(submitted.Exercises))
	}
	if submitted.Exercises[0].ID != "e1" || submitted.Exercises[1].ID != "e2" {
		t.Errorf("ids = %q, %q, want e1 and e2 kept", submitted.Exercises[0].ID, submitted.Exercises[1].ID)
	}
	for _, ex := range submitted.Exercises[2:] {
		if ex.ID == "" || ex.ID == "from-another-workout" || ex.ID == "e1" || ex.ID == "e2" {
			t.Errorf("exercise %q id = %q, want a newly generated id", ex.Name, ex.ID)
		}
	}
	if submitted.Exercises[2].ID == submitted.Exercises[3].ID {
		t.Error("new exercises must get distinct ids")
	}
	// A rename and new exercises discard nothing.
	if len(repo.UpdateDiscarded) != 0 {
		t.Errorf("discard list = %v, want empty", repo.UpdateDiscarded)
	}
}

func TestUpdate_DuplicatedOwnedIDGetsFreshID(t *testing.T) {
	repo := mock.NewWorkoutRepository()
	repo.Seed(twoExerciseWorkout())
	svc := newTestService(t, repo)

	submitted := twoExerciseWorkout()
	submitted.Exercises[1].ID = "e1"

	if err := svc.Update(context.Background(), "workout-1", testProfileID, &submitted); err != nil {
		t.Fatalf("Update() error = %v, want nil", err)
	}

	if submitted.Exercises[0].ID != "e1" {
		t.Errorf("first id = %q, want e1", submitted.Exercises[0].ID)
	}
	if submitted.Exercises[1].ID == "e1" || submitted.Exercises[1].ID == "" {
		t.Errorf("second id = %q, want a new id", submitted.Exercises[1].ID)
	}
	// e2 is no longer submitted, so it is removed and its suggestion discarded.
	if got := sortedDiscard(repo); !reflect.DeepEqual(got, []string{"e2"}) {
		t.Errorf("discard list = %v, want [e2]", got)
	}
}

func TestUpdate_DiscardList(t *testing.T) {
	ptr := func(v float64) *float64 { return &v }

	tests := []struct {
		name   string
		mutate func(w *workout.Workout)
		want   []string
	}{
		{"nothing changed", func(w *workout.Workout) {}, nil},
		{"name, notes and rest only", func(w *workout.Workout) {
			note := "other"
			w.Name = "Renamed"
			w.Exercises[0].Name = "Renamed exercise"
			w.Exercises[0].Notes = &note
			w.Exercises[0].RestSeconds = 120
		}, nil},
		{"reps changed", func(w *workout.Workout) { w.Exercises[0].Reps = 10 }, []string{"e1"}},
		{"sets changed", func(w *workout.Workout) { w.Exercises[1].Sets = 4 }, []string{"e2"}},
		{"weight changed", func(w *workout.Workout) { w.Exercises[0].Weight = ptr(42.5) }, []string{"e1"}},
		{"weight same value different pointer", func(w *workout.Workout) { w.Exercises[0].Weight = ptr(40) }, nil},
		{"weight removed", func(w *workout.Workout) { w.Exercises[0].Weight = nil }, []string{"e1"}},
		{"weight added", func(w *workout.Workout) { w.Exercises[1].Weight = ptr(5) }, []string{"e2"}},
		{"exercise removed", func(w *workout.Workout) { w.Exercises = w.Exercises[:1] }, []string{"e2"}},
		{"all removed", func(w *workout.Workout) { w.Exercises = nil }, []string{"e1", "e2"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mock.NewWorkoutRepository()
			repo.Seed(twoExerciseWorkout())
			svc := newTestService(t, repo)

			submitted := twoExerciseWorkout()
			tt.mutate(&submitted)

			if err := svc.Update(context.Background(), "workout-1", testProfileID, &submitted); err != nil {
				t.Fatalf("Update() error = %v, want nil", err)
			}

			if got := sortedDiscard(repo); !reflect.DeepEqual(got, tt.want) && (len(got) != 0 || len(tt.want) != 0) {
				t.Errorf("discard list = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUpdate_UnknownWorkoutIsNotFound(t *testing.T) {
	repo := mock.NewWorkoutRepository()
	svc := newTestService(t, repo)

	submitted := sampleWorkout()

	err := svc.Update(context.Background(), "missing", testProfileID, &submitted)

	if !errors.Is(err, workout.ErrWorkoutNotFound) {
		t.Fatalf("error = %v, want ErrWorkoutNotFound", err)
	}
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Status != http.StatusNotFound {
		t.Fatalf("error = %v, want a 404 apperror", err)
	}
	if repo.UpdateCalls != 0 {
		t.Errorf("UpdateCalls = %d, want 0", repo.UpdateCalls)
	}
}

func TestUpdate_RepositoryNotFoundIsNotFound(t *testing.T) {
	repo := mock.NewWorkoutRepository()
	repo.Seed(sampleWorkout())
	repo.UpdateErr = workout.ErrWorkoutNotFound
	svc := newTestService(t, repo)

	submitted := sampleWorkout()

	if err := svc.Update(context.Background(), "workout-1", testProfileID, &submitted); !errors.Is(err, workout.ErrWorkoutNotFound) {
		t.Fatalf("error = %v, want ErrWorkoutNotFound", err)
	}
}

func TestUpdate_LoadFailure(t *testing.T) {
	repo := mock.NewWorkoutRepository()
	repo.GetByIDErr = errors.New("database is gone")
	svc := newTestService(t, repo)

	submitted := sampleWorkout()

	err := svc.Update(context.Background(), "workout-1", testProfileID, &submitted)

	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Status != http.StatusInternalServerError {
		t.Fatalf("error = %v, want a 500 apperror", err)
	}
}

func TestUpdate_RepositoryFailure(t *testing.T) {
	repo := mock.NewWorkoutRepository()
	repo.Seed(sampleWorkout())
	repo.UpdateErr = errors.New("database is gone")
	svc := newTestService(t, repo)

	submitted := sampleWorkout()

	err := svc.Update(context.Background(), "workout-1", testProfileID, &submitted)

	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Status != http.StatusInternalServerError {
		t.Fatalf("error = %v, want a 500 apperror", err)
	}
}
