package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"fittracker-api/internal/completedworkout"
	"fittracker-api/internal/loadprogression"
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

	if err := repo.Save(ctx, entry, twoExercises("c1"), nil); err != nil {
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

	if err := repo.Save(ctx, newEntry("c1", profileA), nil, nil); err != nil {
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

			err := repo.Save(ctx, entry, tt.exercises(), nil)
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
			if err := repo.Save(ctx, entry, twoExercises("c1"), nil); err != nil {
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
	if err := repo.Save(ctx, first, twoExercises("c1"), nil); err != nil {
		t.Fatalf("first Save() error = %v, want nil", err)
	}

	second := newEntry("c2", profileA)
	second.SessionID = ptr("session-1")
	err := repo.Save(ctx, second, twoExercises("c2"), nil)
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
	if err := repo.Save(ctx, other, nil, nil); err != nil {
		t.Errorf("Save() for another profile error = %v, want nil", err)
	}

	// Entries without a session id never clash with each other.
	for _, id := range []string{"c4", "c5"} {
		if err := repo.Save(ctx, newEntry(id, profileA), nil, nil); err != nil {
			t.Errorf("Save(%s) without session error = %v, want nil", id, err)
		}
	}
}

func TestSave_DuplicateIDIsNotADuplicateSession(t *testing.T) {
	repo, _ := newTestRepository(t)
	ctx := context.Background()

	if err := repo.Save(ctx, newEntry("c1", profileA), nil, nil); err != nil {
		t.Fatalf("first Save() error = %v, want nil", err)
	}

	err := repo.Save(ctx, newEntry("c1", profileA), nil, nil)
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
	if err := repo.Save(ctx, entry, nil, nil); err != nil {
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

	if err := repo.Save(ctx, newEntry("c1", profileA), twoExercises("c1"), nil); err != nil {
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
		if err := repo.Save(ctx, e, nil, nil); err != nil {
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

	if err := repo.Save(ctx, newEntry("c1", profileA), twoExercises("c1"), nil); err != nil {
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

	if err := repo.Save(ctx, newEntry("c1", profileA), twoExercises("c1"), nil); err != nil {
		t.Fatalf("Save() error = %v, want nil", err)
	}

	if _, err := db.Exec(`DELETE FROM CompletedWorkouts WHERE id = 'c1'`); err != nil {
		t.Fatalf("deleting the execution: %v", err)
	}

	if n := count(t, db, "CompletedWorkoutExercises") + count(t, db, "CompletedWorkoutSets"); n != 0 {
		t.Errorf("children left = %d, want 0", n)
	}
}

// seedWorkout inserts a Treino of the profile with the given exercises, keyed by
// id; a nil weight stays NULL.
func seedWorkout(t *testing.T, db *sql.DB, workoutID, profileID string, weights map[string]*float64) {
	t.Helper()

	if _, err := db.Exec(`INSERT INTO Workouts (id, name, user_profile_id) VALUES (?, 'Peito', ?)`, workoutID, profileID); err != nil {
		t.Fatalf("seeding workout %s: %v", workoutID, err)
	}
	for id, weight := range weights {
		_, err := db.Exec(
			`INSERT INTO Exercises (id, name, muscle_group, weight, workout_id) VALUES (?, ?, 'chest', ?, ?)`,
			id, id, weight, workoutID,
		)
		if err != nil {
			t.Fatalf("seeding exercise %s: %v", id, err)
		}
	}
}

// suggestionOf builds a pending "up" suggestion for exercise e1 of workout-1.
func suggestionOf(id, completedID string, previous, suggested float64) loadprogression.Suggestion {
	return loadprogression.Suggestion{
		ID:                 id,
		ProfileID:          profileA,
		WorkoutID:          "workout-1",
		ExerciseID:         "e1",
		CompletedWorkoutID: completedID,
		Direction:          loadprogression.DirectionUp,
		Reason:             loadprogression.ReasonEasyMet,
		PreviousWeight:     previous,
		SuggestedWeight:    suggested,
		PlannedSets:        3,
		PlannedReps:        12,
		State:              loadprogression.StatePending,
		CreatedAt:          time.Now().UTC().Truncate(time.Second),
	}
}

func suggestionStates(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()

	rows, err := db.Query(`SELECT id, state FROM LoadSuggestions`)
	if err != nil {
		t.Fatalf("listing suggestions: %v", err)
	}
	defer rows.Close()

	states := map[string]string{}
	for rows.Next() {
		var id, state string
		if err := rows.Scan(&id, &state); err != nil {
			t.Fatalf("scanning suggestion: %v", err)
		}
		states[id] = state
	}

	return states
}

func TestSave_StoresEffortAndPlannedSets(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()

	exercises := twoExercises("c1")
	exercises[0].Effort = ptr(loadprogression.EffortEasy)
	exercises[0].PlannedSets = ptr(3)
	exercises[1].PlannedSets = ptr(0) // below 1: stored as NULL

	if err := repo.Save(ctx, newEntry("c1", profileA), exercises, nil); err != nil {
		t.Fatalf("Save() error = %v, want nil", err)
	}

	got, err := repo.GetByID(ctx, profileA, "c1")
	if err != nil || got == nil {
		t.Fatalf("GetByID() = %v, %v, want the execution", got, err)
	}

	first := got.Exercises[0]
	if first.Effort == nil || *first.Effort != loadprogression.EffortEasy ||
		first.PlannedSets == nil || *first.PlannedSets != 3 {
		t.Errorf("first effort/plannedSets = %v/%v, want easy/3", first.Effort, first.PlannedSets)
	}
	second := got.Exercises[1]
	if second.Effort != nil || second.PlannedSets != nil {
		t.Errorf("second effort/plannedSets = %v/%v, want nil/nil", second.Effort, second.PlannedSets)
	}

	var stored sql.NullInt64
	if err := db.QueryRow(`SELECT planned_sets FROM CompletedWorkoutExercises WHERE id = 'c1-x2'`).Scan(&stored); err != nil {
		t.Fatalf("reading planned_sets: %v", err)
	}
	if stored.Valid {
		t.Errorf("planned_sets = %d, want NULL", stored.Int64)
	}
}

func TestSave_StoresSuggestionAndDiscardsThePreviousPending(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()
	seedWorkout(t, db, "workout-1", profileA, map[string]*float64{"e1": ptr(10.0), "e2": ptr(20.0)})

	first := suggestionOf("s1", "c1", 10, 12.5)
	if err := repo.Save(ctx, newEntry("c1", profileA), nil, []loadprogression.Suggestion{first}); err != nil {
		t.Fatalf("first Save() error = %v, want nil", err)
	}
	if got := suggestionStates(t, db); len(got) != 1 || got["s1"] != "pending" {
		t.Fatalf("states = %v, want s1 pending", got)
	}

	var reason, direction string
	var previous, suggested float64
	var sets, reps int
	err := db.QueryRow(
		`SELECT reason, direction, previous_weight, suggested_weight, planned_sets, planned_reps FROM LoadSuggestions WHERE id = 's1'`,
	).Scan(&reason, &direction, &previous, &suggested, &sets, &reps)
	if err != nil {
		t.Fatalf("reading s1: %v", err)
	}
	if reason != "easy_met" || direction != "up" || previous != 10 || suggested != 12.5 || sets != 3 || reps != 12 {
		t.Errorf("s1 = %s %s %v %v %d %d, want easy_met up 10 12.5 3 12", reason, direction, previous, suggested, sets, reps)
	}

	// A suggestion of another exercise does not touch the first one, and a newer
	// one for the same exercise discards it.
	other := suggestionOf("s-other", "c2", 20, 22.5)
	other.ExerciseID = "e2"
	newer := suggestionOf("s2", "c2", 10, 12.5)
	if err := repo.Save(ctx, newEntry("c2", profileA), nil, []loadprogression.Suggestion{other, newer}); err != nil {
		t.Fatalf("second Save() error = %v, want nil", err)
	}

	got := suggestionStates(t, db)
	want := map[string]string{"s1": "discarded", "s2": "pending", "s-other": "pending"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("states = %v, want %v", got, want)
	}

	var decidedAt sql.NullTime
	if err := db.QueryRow(`SELECT decided_at FROM LoadSuggestions WHERE id = 's1'`).Scan(&decidedAt); err != nil || !decidedAt.Valid {
		t.Errorf("s1 decided_at = %v (err %v), want set", decidedAt, err)
	}
	var rawDecided, rawCreated string
	if err := db.QueryRow(`SELECT decided_at, created_at FROM LoadSuggestions WHERE id = 's1'`).Scan(&rawDecided, &rawCreated); err != nil {
		t.Fatalf("reading raw timestamps: %v", err)
	}
	if !strings.HasSuffix(rawDecided, "Z") || !strings.HasSuffix(rawCreated, "Z") {
		t.Errorf("decided_at/created_at = %q/%q, want both stored in UTC", rawDecided, rawCreated)
	}

	// An execution without suggestions leaves the pending one untouched.
	if err := repo.Save(ctx, newEntry("c3", profileA), nil, nil); err != nil {
		t.Fatalf("third Save() error = %v, want nil", err)
	}
	if got := suggestionStates(t, db); !reflect.DeepEqual(got, want) {
		t.Errorf("states after a keep = %v, want %v", got, want)
	}
}

func TestSave_SkipsSuggestionWhenTheExerciseChangedMeanwhile(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(t *testing.T, db *sql.DB)
	}{
		{
			name: "weight changed",
			prepare: func(t *testing.T, db *sql.DB) {
				if _, err := db.Exec(`UPDATE Exercises SET weight = 15 WHERE id = 'e1'`); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "weight cleared",
			prepare: func(t *testing.T, db *sql.DB) {
				if _, err := db.Exec(`UPDATE Exercises SET weight = NULL WHERE id = 'e1'`); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "exercise removed",
			prepare: func(t *testing.T, db *sql.DB) {
				if _, err := db.Exec(`DELETE FROM Exercises WHERE id = 'e1'`); err != nil {
					t.Fatal(err)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, db := newTestRepository(t)
			ctx := context.Background()
			seedWorkout(t, db, "workout-1", profileA, map[string]*float64{"e1": ptr(10.0), "e2": ptr(20.0)})

			old := suggestionOf("s1", "c1", 10, 12.5)
			if err := repo.Save(ctx, newEntry("c1", profileA), nil, []loadprogression.Suggestion{old}); err != nil {
				t.Fatalf("seeding Save() error = %v, want nil", err)
			}

			tt.prepare(t, db)

			stale := suggestionOf("s2", "c2", 10, 12.5)
			if err := repo.Save(ctx, newEntry("c2", profileA), nil, []loadprogression.Suggestion{stale}); err != nil {
				t.Fatalf("Save() error = %v, want nil: a stale suggestion is skipped silently", err)
			}

			if n := count(t, db, "CompletedWorkouts"); n != 2 {
				t.Errorf("CompletedWorkouts has %d rows, want 2: the execution is still stored", n)
			}
			want := map[string]string{"s1": "pending"}
			if got := suggestionStates(t, db); !reflect.DeepEqual(got, want) {
				t.Errorf("states = %v, want %v: nothing stored, nothing discarded", got, want)
			}
		})
	}
}

func TestSave_SkipsSuggestionOfAnotherWorkout(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()
	seedWorkout(t, db, "workout-1", profileA, map[string]*float64{"e1": ptr(10.0)})
	seedWorkout(t, db, "workout-2", profileA, map[string]*float64{})

	s := suggestionOf("s1", "c1", 10, 12.5)
	s.WorkoutID = "workout-2" // e1 does not belong to workout-2
	if err := repo.Save(ctx, newEntry("c1", profileA), nil, []loadprogression.Suggestion{s}); err != nil {
		t.Fatalf("Save() error = %v, want nil", err)
	}

	if n := count(t, db, "LoadSuggestions"); n != 0 {
		t.Errorf("LoadSuggestions has %d rows, want 0", n)
	}
}

func TestSave_SuggestionFailureRollsEverythingBack(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()
	seedWorkout(t, db, "workout-1", profileA, map[string]*float64{"e1": ptr(10.0), "e2": ptr(20.0)})

	old := suggestionOf("s1", "c1", 10, 12.5)
	if err := repo.Save(ctx, newEntry("c1", profileA), nil, []loadprogression.Suggestion{old}); err != nil {
		t.Fatalf("seeding Save() error = %v, want nil", err)
	}

	// The second suggestion reuses the id of the existing one: the insert fails
	// after the first one already discarded s1 and stored s2.
	first := suggestionOf("s2", "c2", 10, 12.5)
	second := suggestionOf("s1", "c2", 20, 22.5)
	second.ExerciseID = "e2"

	entry := newEntry("c2", profileA)
	entry.SessionID = ptr("session-2")
	err := repo.Save(ctx, entry, twoExercises("c2"), []loadprogression.Suggestion{first, second})
	if err == nil {
		t.Fatal("Save() error = nil, want the suggestion failure")
	}

	if n := count(t, db, "CompletedWorkouts"); n != 1 {
		t.Errorf("CompletedWorkouts has %d rows, want 1 (only the seeding one)", n)
	}
	for _, table := range []string{"CompletedWorkoutExercises", "CompletedWorkoutSets"} {
		if n := count(t, db, table); n != 0 {
			t.Errorf("%s has %d rows, want 0", table, n)
		}
	}
	want := map[string]string{"s1": "pending"}
	if got := suggestionStates(t, db); !reflect.DeepEqual(got, want) {
		t.Errorf("states = %v, want %v: the earlier discard and insert must be rolled back", got, want)
	}
}

func TestCurrentPlannedWeights(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()
	seedWorkout(t, db, "workout-1", profileA, map[string]*float64{"e1": ptr(10.0), "e2": nil})
	seedWorkout(t, db, "workout-2", profileB, map[string]*float64{"e3": ptr(5.0)})

	got, err := repo.CurrentPlannedWeights(ctx, profileA, "workout-1")
	if err != nil {
		t.Fatalf("CurrentPlannedWeights() error = %v, want nil", err)
	}
	if len(got) != 2 || got["e1"] == nil || *got["e1"] != 10 {
		t.Errorf("weights = %v, want e1 = 10 and e2 present", got)
	}
	if w, present := got["e2"]; !present || w != nil {
		t.Errorf("e2 = %v (present %v), want present with a nil weight", w, present)
	}

	for name, args := range map[string][2]string{
		"unknown workout":         {profileA, "missing"},
		"other profile's workout": {profileA, "workout-2"},
	} {
		got, err := repo.CurrentPlannedWeights(ctx, args[0], args[1])
		if err != nil || got == nil || len(got) != 0 {
			t.Errorf("%s: = %v, %v, want an empty non-nil map", name, got, err)
		}
	}
}

// completeWith stores an execution of workout-1 for exercise e1 at the given
// instant, with a single planned set.
func completeWith(
	t *testing.T,
	repo *CompletedWorkoutRepository,
	id, profileID, workoutID string,
	at time.Time,
	effort *loadprogression.Effort,
	skipped bool,
) {
	t.Helper()

	entry := newEntry(id, profileID)
	entry.WorkoutID = workoutID
	entry.CompletedAt = at

	exercise := completedworkout.ExecutedExercise{
		ID:          id + "-x",
		ExerciseID:  ptr("e1"),
		Name:        "Supino reto",
		MuscleGroup: "chest",
		Skipped:     skipped,
		Effort:      effort,
		PlannedSets: ptr(2),
	}
	if !skipped {
		exercise.Sets = []completedworkout.SetLog{
			{ID: id + "-s1", SetNumber: 1, PlannedReps: ptr(12), PlannedWeight: ptr(10.0), Reps: 12, Weight: ptr(10.0)},
			{ID: id + "-s2", SetNumber: 2, PlannedReps: ptr(12), PlannedWeight: ptr(10.0), Reps: 11, Weight: ptr(10.0)},
			{ID: id + "-s3", SetNumber: 3, Reps: 5, Weight: ptr(12.0), IsExtra: true},
		}
	}

	if err := repo.Save(context.Background(), entry, []completedworkout.ExecutedExercise{exercise}, nil); err != nil {
		t.Fatalf("Save(%s) error = %v, want nil", id, err)
	}
}

func TestPreviousOutcome_ComparesInstantsAcrossTimeZones(t *testing.T) {
	repo, _ := newTestRepository(t)
	ctx := context.Background()

	moderate := ptr(loadprogression.EffortModerate)
	hard := ptr(loadprogression.EffortHard)
	plus3 := time.FixedZone("+03", 3*3600)

	// The older instant (20:00 UTC) is stored with the wall clock 23:00, which
	// sorts after the newer UTC row (21:00) as text.
	completeWith(t, repo, "older-local", profileA, "workout-1",
		time.Date(2026, 1, 1, 20, 0, 0, 0, time.UTC).In(plus3), hard, false)
	completeWith(t, repo, "newer-utc", profileA, "workout-1",
		time.Date(2026, 1, 1, 21, 0, 0, 0, time.UTC), moderate, false)

	before := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	got, err := repo.PreviousOutcome(ctx, profileA, "workout-1", "e1", before)
	if err != nil || got == nil || got.Effort == nil || *got.Effort != loadprogression.EffortModerate {
		t.Fatalf("PreviousOutcome() = %+v, %v, want the newer UTC (moderate) execution", got, err)
	}

	// 20:30 UTC is after the local-time row and before the UTC one.
	got, err = repo.PreviousOutcome(ctx, profileA, "workout-1", "e1", time.Date(2026, 1, 1, 20, 30, 0, 0, time.UTC))
	if err != nil || got == nil || got.Effort == nil || *got.Effort != loadprogression.EffortHard {
		t.Fatalf("PreviousOutcome(20:30Z) = %+v, %v, want the local-time (hard) execution", got, err)
	}
}

func TestPreviousOutcome_SameExerciseTwiceInOneExecutionPicksHigherPosition(t *testing.T) {
	for name, higherFirst := range map[string]bool{"higher position inserted first": true, "higher position inserted last": false} {
		t.Run(name, func(t *testing.T) {
			repo, _ := newTestRepository(t)
			ctx := context.Background()

			entry := newEntry("twice", profileA)
			entry.WorkoutID = "workout-1"
			entry.CompletedAt = time.Date(2026, 1, 1, 20, 0, 0, 0, time.UTC)

			exercise := func(id string, position int, effort loadprogression.Effort) completedworkout.ExecutedExercise {
				return completedworkout.ExecutedExercise{
					ID:          id,
					ExerciseID:  ptr("e1"),
					Position:    position,
					Name:        "Supino reto",
					MuscleGroup: "chest",
					Effort:      ptr(effort),
					PlannedSets: ptr(1),
					Sets: []completedworkout.SetLog{
						{ID: id + "-s1", SetNumber: 1, PlannedReps: ptr(12), PlannedWeight: ptr(10.0), Reps: 6 + position, Weight: ptr(10.0)},
					},
				}
			}
			low := exercise("twice-p0", 0, loadprogression.EffortHard)
			high := exercise("twice-p1", 1, loadprogression.EffortModerate)

			exercises := []completedworkout.ExecutedExercise{low, high}
			if higherFirst {
				exercises = []completedworkout.ExecutedExercise{high, low}
			}
			if err := repo.Save(ctx, entry, exercises, nil); err != nil {
				t.Fatalf("Save() error = %v, want nil", err)
			}

			got, err := repo.PreviousOutcome(ctx, profileA, "workout-1", "e1", time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
			if err != nil || got == nil || got.Effort == nil {
				t.Fatalf("PreviousOutcome() = %+v, %v, want the position-1 row", got, err)
			}
			if *got.Effort != loadprogression.EffortModerate {
				t.Errorf("Effort = %v, want moderate (position 1)", *got.Effort)
			}
			if len(got.Sets) != 1 || got.Sets[0].Reps != 7 {
				t.Errorf("Sets = %+v, want the single position-1 set with 7 reps", got.Sets)
			}
		})
	}
}

func TestSave_ReadsCompletedAtBackInUTC(t *testing.T) {
	repo, _ := newTestRepository(t)
	ctx := context.Background()

	at := time.Now().UTC().Truncate(time.Second)
	completeWith(t, repo, "utc-1", profileA, "workout-1", at, nil, false)

	got, err := repo.GetByID(ctx, profileA, "utc-1")
	if err != nil || got == nil {
		t.Fatalf("GetByID() = %v, %v, want the execution", got, err)
	}
	if got.CompletedAt.Location() != time.UTC {
		t.Errorf("CompletedAt location = %v, want UTC", got.CompletedAt.Location())
	}
	if !got.CompletedAt.Equal(at) {
		t.Errorf("CompletedAt = %v, want %v", got.CompletedAt, at)
	}
}

func TestPreviousOutcome(t *testing.T) {
	repo, _ := newTestRepository(t)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Second)
	moderate := ptr(loadprogression.EffortModerate)
	hard := ptr(loadprogression.EffortHard)

	completeWith(t, repo, "oldest", profileA, "workout-1", now.Add(-72*time.Hour), hard, false)
	completeWith(t, repo, "wanted", profileA, "workout-1", now.Add(-48*time.Hour), moderate, false)
	// None of these may be picked: no effort, skipped, other workout, other profile, not earlier.
	completeWith(t, repo, "no-effort", profileA, "workout-1", now.Add(-24*time.Hour), nil, false)
	completeWith(t, repo, "skipped", profileA, "workout-1", now.Add(-23*time.Hour), nil, true)
	completeWith(t, repo, "other-workout", profileA, "workout-2", now.Add(-22*time.Hour), hard, false)
	completeWith(t, repo, "other-profile", profileB, "workout-1", now.Add(-21*time.Hour), hard, false)
	completeWith(t, repo, "later", profileA, "workout-1", now.Add(time.Hour), hard, false)

	got, err := repo.PreviousOutcome(ctx, profileA, "workout-1", "e1", now)
	if err != nil {
		t.Fatalf("PreviousOutcome() error = %v, want nil", err)
	}
	if got == nil {
		t.Fatal("PreviousOutcome() = nil, want the moderate execution")
	}

	if got.Effort == nil || *got.Effort != loadprogression.EffortModerate || got.MuscleGroup != "chest" {
		t.Errorf("effort/muscle group = %v/%q, want moderate/chest", got.Effort, got.MuscleGroup)
	}
	if got.PlannedSets == nil || *got.PlannedSets != 2 {
		t.Errorf("PlannedSets = %v, want 2", got.PlannedSets)
	}
	if len(got.Sets) != 3 {
		t.Fatalf("len(Sets) = %d, want 3 (extra set included)", len(got.Sets))
	}
	if weight, ok := got.PlannedWeight(); !ok || weight != 10 {
		t.Errorf("PlannedWeight() = %v, %v, want 10, true", weight, ok)
	}
	if got.MetAll() {
		t.Error("MetAll() = true, want false: set 2 had 11 of 12 reps")
	}
	if !got.Sets[2].IsExtra {
		t.Errorf("Sets[2] = %+v, want the extra set", got.Sets[2])
	}

	// Strictly earlier: the instant of the execution itself is excluded.
	got, err = repo.PreviousOutcome(ctx, profileA, "workout-1", "e1", now.Add(-48*time.Hour))
	if err != nil || got == nil || got.Effort == nil || *got.Effort != loadprogression.EffortHard {
		t.Errorf("before the wanted one = %+v, %v, want the oldest (hard) execution", got, err)
	}

	for name, args := range map[string][4]string{
		"unknown exercise": {profileA, "workout-1", "e9", ""},
		"unknown workout":  {profileA, "workout-9", "e1", ""},
		"unknown profile":  {"nobody", "workout-1", "e1", ""},
	} {
		got, err := repo.PreviousOutcome(ctx, args[0], args[1], args[2], now)
		if err != nil || got != nil {
			t.Errorf("%s: = %v, %v, want nil, nil", name, got, err)
		}
	}
	if got, err := repo.PreviousOutcome(ctx, profileA, "workout-1", "e1", now.Add(-100*time.Hour)); err != nil || got != nil {
		t.Errorf("before everything = %v, %v, want nil, nil", got, err)
	}
}
