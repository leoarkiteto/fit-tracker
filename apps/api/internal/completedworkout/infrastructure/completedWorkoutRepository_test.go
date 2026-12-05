package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"fittracker-api/internal/completedworkout"
	"fittracker-api/pkg/database"
)

const (
	profileA = "profile-a"
	profileB = "profile-b"
)

func ptr[T any](v T) *T { return &v }

// newTestRepository opens a migrated temporary file database (never :memory:,
// which would give every pooled connection its own empty database) with two
// profiles seeded.
func newTestRepository(t *testing.T) (*CompletedWorkoutRepository, *sql.DB) {
	t.Helper()

	db := database.InitDB(filepath.Join(t.TempDir(), "test.db"))
	t.Cleanup(func() { _ = db.Close() })

	for _, id := range []string{profileA, profileB} {
		if _, err := db.Exec(`INSERT INTO UserProfiles (id, name) VALUES (?, ?)`, id, id); err != nil {
			t.Fatalf("seeding profile %s: %v", id, err)
		}
	}

	return NewCompletedWorkoutRepository(db), db
}

func count(t *testing.T, db *sql.DB, table string) int {
	t.Helper()

	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatalf("counting %s: %v", table, err)
	}

	return n
}

func newEntry(id, profileID string) *completedworkout.CompletedWorkout {
	return &completedworkout.CompletedWorkout{
		ID:              id,
		WorkoutID:       "workout-1",
		UserProfileID:   profileID,
		CompletedAt:     time.Now().UTC().Truncate(time.Second),
		DurationSeconds: 2710,
	}
}

// twoExercises builds two exercises with five sets in total, listed out of
// order on purpose so the read ordering is exercised.
func twoExercises(prefix string) []completedworkout.ExecutedExercise {
	return []completedworkout.ExecutedExercise{
		{
			ID:          prefix + "-x1",
			ExerciseID:  ptr("e1"),
			Position:    0,
			Name:        "Supino reto",
			MuscleGroup: "chest",
			Sets: []completedworkout.SetLog{
				{ID: prefix + "-s3", SetNumber: 3, Reps: 8, Weight: ptr(60.0)},
				{ID: prefix + "-s1", SetNumber: 1, PlannedReps: ptr(10), PlannedWeight: ptr(60.0), Reps: 10, Weight: ptr(60.0)},
				{ID: prefix + "-s2", SetNumber: 2, PlannedReps: ptr(10), PlannedWeight: ptr(60.0), Reps: 9, Weight: ptr(60.0), ToFailure: true},
				{ID: prefix + "-s4", SetNumber: 4, Reps: 6, Weight: ptr(55.5), ToFailure: true, IsExtra: true},
			},
		},
		{
			ID:          prefix + "-x2",
			ExerciseID:  ptr("e2"),
			Position:    1,
			Name:        "Barra fixa",
			MuscleGroup: "back",
			Sets:        []completedworkout.SetLog{{ID: prefix + "-s5", SetNumber: 1, Reps: 5}},
		},
		{
			ID:          prefix + "-x3",
			ExerciseID:  nil,
			Position:    2,
			Name:        "Crucifixo",
			MuscleGroup: "chest",
			Skipped:     true,
		},
	}
}

func TestSave_StoresExecutionWithExercisesAndSets(t *testing.T) {
	repo, _ := newTestRepository(t)
	ctx := context.Background()

	entry := newEntry("c1", profileA)
	entry.Feedback = ptr(completedworkout.FeedbackHeavy)
	entry.SessionID = ptr("session-1")

	if err := repo.Save(ctx, entry, twoExercises("c1")); err != nil {
		t.Fatalf("Save() error = %v, want nil", err)
	}

	got, err := repo.GetByID(ctx, profileA, "c1")
	if err != nil {
		t.Fatalf("GetByID() error = %v, want nil", err)
	}
	if got == nil {
		t.Fatal("GetByID() = nil, want the execution")
	}

	if got.WorkoutID != "workout-1" || got.UserProfileID != profileA || got.DurationSeconds != 2710 {
		t.Errorf("summary = %+v, want workout-1, %s, 2710", got.CompletedWorkout, profileA)
	}
	if got.Feedback == nil || *got.Feedback != completedworkout.FeedbackHeavy {
		t.Errorf("Feedback = %v, want heavy", got.Feedback)
	}
	if !got.CompletedAt.Equal(entry.CompletedAt) {
		t.Errorf("CompletedAt = %v, want %v", got.CompletedAt, entry.CompletedAt)
	}

	if len(got.Exercises) != 3 {
		t.Fatalf("len(Exercises) = %d, want 3", len(got.Exercises))
	}
	for i, wantName := range []string{"Supino reto", "Barra fixa", "Crucifixo"} {
		if got.Exercises[i].Name != wantName || got.Exercises[i].Position != i {
			t.Errorf("exercise %d = %q at %d, want %q at %d", i, got.Exercises[i].Name, got.Exercises[i].Position, wantName, i)
		}
	}

	first := got.Exercises[0]
	if first.ExerciseID == nil || *first.ExerciseID != "e1" || first.MuscleGroup != "chest" || first.Skipped {
		t.Errorf("first exercise = %+v, want e1, chest, not skipped", first)
	}
	if len(first.Sets) != 4 {
		t.Fatalf("len(first.Sets) = %d, want 4", len(first.Sets))
	}
	for i, set := range first.Sets {
		if set.SetNumber != i+1 {
			t.Errorf("set %d SetNumber = %d, want %d (ordered by set number)", i, set.SetNumber, i+1)
		}
	}

	if s := first.Sets[0]; s.PlannedReps == nil || *s.PlannedReps != 10 ||
		s.PlannedWeight == nil || *s.PlannedWeight != 60 || s.Reps != 10 ||
		s.Weight == nil || *s.Weight != 60 || s.ToFailure || s.IsExtra {
		t.Errorf("set 1 = %+v, want planned 10x60, actual 10x60, no flags", s)
	}
	if s := first.Sets[1]; !s.ToFailure || s.IsExtra {
		t.Errorf("set 2 = %+v, want to failure only", s)
	}
	if s := first.Sets[3]; s.PlannedReps != nil || s.PlannedWeight != nil ||
		s.Weight == nil || *s.Weight != 55.5 || !s.ToFailure || !s.IsExtra {
		t.Errorf("set 4 = %+v, want an extra set with no plan, 55.5 load, to failure", s)
	}

	// A set with no load keeps a nil weight.
	if s := got.Exercises[1].Sets[0]; s.Weight != nil || s.Reps != 5 {
		t.Errorf("bodyweight set = %+v, want nil weight and 5 reps", s)
	}

	skipped := got.Exercises[2]
	if !skipped.Skipped || skipped.ExerciseID != nil {
		t.Errorf("skipped exercise = %+v, want skipped with no exercise id", skipped)
	}
	if skipped.Sets == nil || len(skipped.Sets) != 0 {
		t.Errorf("skipped Sets = %#v, want a non-nil empty slice", skipped.Sets)
	}
}

func TestSave_LegacyShapeHasNoFeedbackNorExercises(t *testing.T) {
	repo, _ := newTestRepository(t)
	ctx := context.Background()

	if err := repo.Save(ctx, newEntry("c1", profileA), nil); err != nil {
		t.Fatalf("Save() error = %v, want nil", err)
	}

	got, err := repo.GetByID(ctx, profileA, "c1")
	if err != nil || got == nil {
		t.Fatalf("GetByID() = %v, %v, want the execution", got, err)
	}

	if got.Feedback != nil {
		t.Errorf("Feedback = %v, want nil", *got.Feedback)
	}
	if got.Exercises == nil || len(got.Exercises) != 0 {
		t.Errorf("Exercises = %#v, want a non-nil empty slice", got.Exercises)
	}
}

func TestSave_IsAtomic(t *testing.T) {
	tests := []struct {
		name      string
		exercises func() []completedworkout.ExecutedExercise
	}{
		{
			name: "duplicate set id inside the batch",
			exercises: func() []completedworkout.ExecutedExercise {
				ex := twoExercises("c1")
				ex[1].Sets[0].ID = ex[0].Sets[0].ID
				return ex
			},
		},
		{
			name: "duplicate exercise id inside the batch",
			exercises: func() []completedworkout.ExecutedExercise {
				ex := twoExercises("c1")
				ex[2].ID = ex[0].ID
				return ex
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, db := newTestRepository(t)
			ctx := context.Background()

			entry := newEntry("c1", profileA)
			entry.SessionID = ptr("session-1")

			err := repo.Save(ctx, entry, tt.exercises())
			if err == nil {
				t.Fatal("Save() error = nil, want the mid-save failure")
			}
			if errors.Is(err, completedworkout.ErrDuplicateSession) {
				t.Errorf("Save() error = %v, a primary key clash is not a duplicate session", err)
			}

			for _, table := range []string{"CompletedWorkouts", "CompletedWorkoutExercises", "CompletedWorkoutSets"} {
				if n := count(t, db, table); n != 0 {
					t.Errorf("%s has %d rows, want 0: nothing of the execution may be stored", table, n)
				}
			}

			// The session was not consumed by the failed attempt.
			if err := repo.Save(ctx, entry, twoExercises("c1")); err != nil {
				t.Errorf("retry Save() error = %v, want nil", err)
			}
		})
	}
}

func TestSave_DuplicateSession(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()

	first := newEntry("c1", profileA)
	first.SessionID = ptr("session-1")
	if err := repo.Save(ctx, first, twoExercises("c1")); err != nil {
		t.Fatalf("first Save() error = %v, want nil", err)
	}

	second := newEntry("c2", profileA)
	second.SessionID = ptr("session-1")
	err := repo.Save(ctx, second, twoExercises("c2"))
	if !errors.Is(err, completedworkout.ErrDuplicateSession) {
		t.Fatalf("second Save() error = %v, want ErrDuplicateSession", err)
	}

	if n := count(t, db, "CompletedWorkouts"); n != 1 {
		t.Errorf("CompletedWorkouts has %d rows, want 1", n)
	}
	if n := count(t, db, "CompletedWorkoutExercises"); n != 3 {
		t.Errorf("CompletedWorkoutExercises has %d rows, want 3 (only the first execution)", n)
	}

	// The same session id of another profile is a different execution.
	other := newEntry("c3", profileB)
	other.SessionID = ptr("session-1")
	if err := repo.Save(ctx, other, nil); err != nil {
		t.Errorf("Save() for another profile error = %v, want nil", err)
	}

	// Entries without a session id never clash with each other.
	for _, id := range []string{"c4", "c5"} {
		if err := repo.Save(ctx, newEntry(id, profileA), nil); err != nil {
			t.Errorf("Save(%s) without session error = %v, want nil", id, err)
		}
	}
}

func TestSave_DuplicateIDIsNotADuplicateSession(t *testing.T) {
	repo, _ := newTestRepository(t)
	ctx := context.Background()

	if err := repo.Save(ctx, newEntry("c1", profileA), nil); err != nil {
		t.Fatalf("first Save() error = %v, want nil", err)
	}

	err := repo.Save(ctx, newEntry("c1", profileA), nil)
	if err == nil || errors.Is(err, completedworkout.ErrDuplicateSession) {
		t.Errorf("Save() error = %v, want a plain constraint error", err)
	}
}

func TestGetBySessionID(t *testing.T) {
	repo, _ := newTestRepository(t)
	ctx := context.Background()

	entry := newEntry("c1", profileA)
	entry.SessionID = ptr("session-1")
	entry.Feedback = ptr(completedworkout.FeedbackLight)
	if err := repo.Save(ctx, entry, nil); err != nil {
		t.Fatalf("Save() error = %v, want nil", err)
	}

	got, err := repo.GetBySessionID(ctx, profileA, "session-1")
	if err != nil {
		t.Fatalf("GetBySessionID() error = %v, want nil", err)
	}
	if got == nil || got.ID != "c1" || got.UserProfileID != profileA ||
		got.Feedback == nil || *got.Feedback != completedworkout.FeedbackLight {
		t.Errorf("GetBySessionID() = %+v, want c1 of %s with light feedback", got, profileA)
	}

	missing, err := repo.GetBySessionID(ctx, profileA, "unknown")
	if err != nil || missing != nil {
		t.Errorf("unknown session = %v, %v, want nil, nil", missing, err)
	}

	otherProfile, err := repo.GetBySessionID(ctx, profileB, "session-1")
	if err != nil || otherProfile != nil {
		t.Errorf("another profile's session = %v, %v, want nil, nil", otherProfile, err)
	}
}

func TestGetByID_UnknownOrOtherProfile(t *testing.T) {
	repo, _ := newTestRepository(t)
	ctx := context.Background()

	if err := repo.Save(ctx, newEntry("c1", profileA), twoExercises("c1")); err != nil {
		t.Fatalf("Save() error = %v, want nil", err)
	}

	for name, args := range map[string][2]string{
		"unknown id":    {profileA, "missing"},
		"other profile": {profileB, "c1"},
	} {
		got, err := repo.GetByID(ctx, args[0], args[1])
		if err != nil || got != nil {
			t.Errorf("%s: GetByID() = %v, %v, want nil, nil", name, got, err)
		}
	}
}

func TestGetByProfile_ReturnsFeedbackAndProfileNewestFirst(t *testing.T) {
	repo, _ := newTestRepository(t)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Second)
	old := newEntry("old", profileA) // legacy: no feedback
	old.CompletedAt = now.Add(-48 * time.Hour)
	recent := newEntry("recent", profileA)
	recent.CompletedAt = now
	recent.Feedback = ptr(completedworkout.FeedbackOK)
	middle := newEntry("middle", profileA)
	middle.CompletedAt = now.Add(-24 * time.Hour)
	middle.Feedback = ptr(completedworkout.FeedbackHeavy)
	foreign := newEntry("foreign", profileB)

	for _, e := range []*completedworkout.CompletedWorkout{old, recent, middle, foreign} {
		if err := repo.Save(ctx, e, nil); err != nil {
			t.Fatalf("Save(%s) error = %v, want nil", e.ID, err)
		}
	}

	history, err := repo.GetByProfile(ctx, profileA)
	if err != nil {
		t.Fatalf("GetByProfile() error = %v, want nil", err)
	}

	if len(history) != 3 {
		t.Fatalf("len(history) = %d, want 3", len(history))
	}
	wantIDs := []string{"recent", "middle", "old"}
	wantFeedback := []*completedworkout.Feedback{recent.Feedback, middle.Feedback, nil}
	for i, h := range history {
		if h.ID != wantIDs[i] {
			t.Errorf("history[%d].ID = %q, want %q", i, h.ID, wantIDs[i])
		}
		if h.UserProfileID != profileA {
			t.Errorf("history[%d].UserProfileID = %q, want %q", i, h.UserProfileID, profileA)
		}
		switch {
		case wantFeedback[i] == nil && h.Feedback != nil:
			t.Errorf("history[%d].Feedback = %v, want nil", i, *h.Feedback)
		case wantFeedback[i] != nil && (h.Feedback == nil || *h.Feedback != *wantFeedback[i]):
			t.Errorf("history[%d].Feedback = %v, want %v", i, h.Feedback, *wantFeedback[i])
		}
	}
}

// AC-16: the execution is a snapshot, so renaming and then deleting the Treino
// leaves it, with its original exercise name, untouched.
func TestExecutionSurvivesRenamingAndDeletingTheWorkout(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()

	mustExec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	mustExec(`INSERT INTO Workouts (id, name, user_profile_id) VALUES ('workout-1', 'Peito', ?)`, profileA)
	mustExec(`INSERT INTO Exercises (id, name, muscle_group, workout_id) VALUES ('e1', 'Supino reto', 'chest', 'workout-1')`)

	if err := repo.Save(ctx, newEntry("c1", profileA), twoExercises("c1")); err != nil {
		t.Fatalf("Save() error = %v, want nil", err)
	}

	mustExec(`UPDATE Exercises SET name = 'Supino inclinado' WHERE id = 'e1'`)
	mustExec(`DELETE FROM Workouts WHERE id = 'workout-1'`)

	if n := count(t, db, "Exercises"); n != 0 {
		t.Fatalf("Exercises has %d rows, want 0: the cascade from Workouts must be live (foreign keys on)", n)
	}

	got, err := repo.GetByID(ctx, profileA, "c1")
	if err != nil || got == nil {
		t.Fatalf("GetByID() = %v, %v, want the execution to survive", got, err)
	}
	if got.WorkoutID != "workout-1" {
		t.Errorf("WorkoutID = %q, want workout-1", got.WorkoutID)
	}
	if len(got.Exercises) != 3 || got.Exercises[0].Name != "Supino reto" {
		t.Errorf("exercises = %+v, want the original snapshot name %q", got.Exercises, "Supino reto")
	}
	if n := len(got.Exercises[0].Sets); n != 4 {
		t.Errorf("len(Sets) = %d, want 4", n)
	}
}

func TestDeletingTheExecutionCascadesToItsChildren(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()

	if err := repo.Save(ctx, newEntry("c1", profileA), twoExercises("c1")); err != nil {
		t.Fatalf("Save() error = %v, want nil", err)
	}

	if _, err := db.Exec(`DELETE FROM CompletedWorkouts WHERE id = 'c1'`); err != nil {
		t.Fatalf("deleting the execution: %v", err)
	}

	if n := count(t, db, "CompletedWorkoutExercises") + count(t, db, "CompletedWorkoutSets"); n != 0 {
		t.Errorf("children left = %d, want 0", n)
	}
}
