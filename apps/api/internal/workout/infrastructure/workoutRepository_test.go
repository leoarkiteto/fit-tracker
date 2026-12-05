package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"fittracker-api/internal/workout"
	"fittracker-api/pkg/database"
)

const (
	profileID = "p1"
	workoutID = "w1"
)

func exec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func count(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}

	return n
}

func suggestionState(t *testing.T, db *sql.DB, id string) string {
	t.Helper()
	var state string
	if err := db.QueryRow(`SELECT state FROM LoadSuggestions WHERE id = ?`, id).Scan(&state); err != nil {
		t.Fatalf("suggestion %s: %v", id, err)
	}

	return state
}

// newRepo opens a migrated database with a profile and a Treino w1 holding
// exercises e1 (40 kg, 4x8) and e2 (no weight, 3x12), each with a pending
// suggestion (s1, s2), plus the execution those suggestions reference.
func newRepo(t *testing.T) (*WorkoutRepository, *sql.DB) {
	t.Helper()

	db := database.InitDB(filepath.Join(t.TempDir(), "workout.db"))
	t.Cleanup(func() { db.Close() })

	repo := NewWorkoutRepository(db)

	exec(t, db, `INSERT INTO UserProfiles (id, name) VALUES (?, 'One')`, profileID)
	if err := repo.Save(context.Background(), profileID, &workout.Workout{
		ID:   workoutID,
		Name: "Push day",
		Goal: "hypertrophy",
		Days: []string{"monday"},
		Exercises: []workout.Exercise{
			{ID: "e1", Name: "Bench press", MuscleGroup: "chest", Sets: 4, Reps: 8, Weight: ptr(40), RestSeconds: 90},
			{ID: "e2", Name: "Push-up", MuscleGroup: "chest", Sets: 3, Reps: 12, RestSeconds: 60},
		},
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	exec(t, db, `INSERT INTO CompletedWorkouts (id, workout_id, user_profile_id) VALUES ('c1', ?, ?)`, workoutID, profileID)
	for _, s := range [][2]string{{"s1", "e1"}, {"s2", "e2"}} {
		insertSuggestion(t, db, s[0], s[1], "pending")
	}

	return repo, db
}

func insertSuggestion(t *testing.T, db *sql.DB, id, exerciseID, state string) {
	t.Helper()
	exec(t, db, `INSERT INTO LoadSuggestions
		(id, user_profile_id, workout_id, exercise_id, completed_workout_id, direction, reason,
		 previous_weight, suggested_weight, planned_sets, planned_reps, state, created_at)
		VALUES (?, ?, ?, ?, 'c1', 'up', 'easy_met', 10, 12.5, 3, 12, ?, CURRENT_TIMESTAMP)`,
		id, profileID, workoutID, exerciseID, state)
}

func ptr(v float64) *float64 { return &v }

// stored returns the workout as GetByID reads it.
func stored(t *testing.T, repo *WorkoutRepository) *workout.Workout {
	t.Helper()
	w, found, err := repo.GetByID(context.Background(), workoutID, profileID)
	if err != nil || !found {
		t.Fatalf("GetByID: found=%v err=%v", found, err)
	}

	return w
}

func ids(w *workout.Workout) []string {
	out := make([]string, 0, len(w.Exercises))
	for _, ex := range w.Exercises {
		out = append(out, ex.ID)
	}

	return out
}

func sameIDs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}

	return true
}

// submission copies the stored workout so a test can edit it before Update.
func submission(w *workout.Workout) *workout.Workout {
	c := *w
	c.Exercises = append([]workout.Exercise(nil), w.Exercises...)

	return &c
}

func TestUpdate_RenameKeepsIDsAndPendingSuggestions(t *testing.T) {
	repo, db := newRepo(t)
	w := submission(stored(t, repo))
	w.Name = "Push day v2"
	w.Exercises[0].Name = "Flat bench"
	w.Exercises[0].RestSeconds = 120
	note := "slow"
	w.Exercises[0].Notes = &note

	if err := repo.Update(context.Background(), workoutID, profileID, w, nil); err != nil {
		t.Fatalf("Update: %v", err)
	}

	got := stored(t, repo)
	if got.Name != "Push day v2" {
		t.Errorf("name = %q, want Push day v2", got.Name)
	}
	if !sameIDs(ids(got), []string{"e1", "e2"}) {
		t.Fatalf("ids = %v, want [e1 e2]", ids(got))
	}
	e1 := got.Exercises[0]
	if e1.Name != "Flat bench" || e1.RestSeconds != 120 || e1.Notes == nil || *e1.Notes != "slow" {
		t.Errorf("e1 = %+v, want renamed with rest 120 and notes", e1)
	}
	if e1.Weight == nil || *e1.Weight != 40 || e1.Sets != 4 || e1.Reps != 8 {
		t.Errorf("e1 load = %+v, want unchanged", e1)
	}
	if got := suggestionState(t, db, "s1"); got != "pending" {
		t.Errorf("s1 = %q, want pending", got)
	}
}

func TestUpdate_AddAppendsAfterExistingExercises(t *testing.T) {
	repo, db := newRepo(t)
	w := submission(stored(t, repo))
	w.Exercises = append(w.Exercises, workout.Exercise{ID: "e3", Name: "Dips", MuscleGroup: "chest", Sets: 3, Reps: 10})

	if err := repo.Update(context.Background(), workoutID, profileID, w, nil); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if got := ids(stored(t, repo)); !sameIDs(got, []string{"e1", "e2", "e3"}) {
		t.Errorf("ids = %v, want [e1 e2 e3]", got)
	}
	if n := count(t, db, `SELECT count(*) FROM LoadSuggestions WHERE state = 'pending'`); n != 2 {
		t.Errorf("pending = %d, want 2", n)
	}
}

func TestUpdate_ExistingKeepStoredOrderEvenWhenSubmittedReordered(t *testing.T) {
	repo, _ := newRepo(t)
	w := submission(stored(t, repo))
	w.Exercises[0], w.Exercises[1] = w.Exercises[1], w.Exercises[0]
	w.Exercises = append(w.Exercises, workout.Exercise{ID: "e3", Name: "Dips", Sets: 3, Reps: 10})

	if err := repo.Update(context.Background(), workoutID, profileID, w, nil); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if got := ids(stored(t, repo)); !sameIDs(got, []string{"e1", "e2", "e3"}) {
		t.Errorf("ids = %v, want stored order [e1 e2 e3]", got)
	}
}

func TestUpdate_RemoveDeletesExerciseAndDiscardsItsSuggestion(t *testing.T) {
	repo, db := newRepo(t)
	w := submission(stored(t, repo))
	w.Exercises = w.Exercises[:1]

	if err := repo.Update(context.Background(), workoutID, profileID, w, []string{"e2"}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if got := ids(stored(t, repo)); !sameIDs(got, []string{"e1"}) {
		t.Errorf("ids = %v, want [e1]", got)
	}
	if got := suggestionState(t, db, "s2"); got != "discarded" {
		t.Errorf("s2 = %q, want discarded", got)
	}
	if n := count(t, db, `SELECT count(*) FROM LoadSuggestions WHERE id = 's2' AND decided_at IS NOT NULL`); n != 1 {
		t.Error("s2 decided_at must be set")
	}
	var decidedAt string
	if err := db.QueryRow(`SELECT decided_at FROM LoadSuggestions WHERE id = 's2'`).Scan(&decidedAt); err != nil {
		t.Fatalf("reading decided_at: %v", err)
	}
	if !strings.HasSuffix(decidedAt, "Z") {
		t.Errorf("decided_at = %q, want it stored in UTC", decidedAt)
	}
	if got := suggestionState(t, db, "s1"); got != "pending" {
		t.Errorf("s1 = %q, want pending", got)
	}
}

func TestUpdate_ChangedLoadDiscardsOnlyListedPendingSuggestions(t *testing.T) {
	repo, db := newRepo(t)
	// An already accepted suggestion of e1 must not be touched.
	insertSuggestion(t, db, "s0", "e1", "accepted")
	w := submission(stored(t, repo))
	w.Exercises[0].Reps = 10
	w.Exercises[0].Weight = ptr(42.5)

	if err := repo.Update(context.Background(), workoutID, profileID, w, []string{"e1"}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	got := stored(t, repo)
	if got.Exercises[0].Reps != 10 || got.Exercises[0].Weight == nil || *got.Exercises[0].Weight != 42.5 {
		t.Errorf("e1 = %+v, want reps 10 and weight 42.5", got.Exercises[0])
	}
	if s := suggestionState(t, db, "s1"); s != "discarded" {
		t.Errorf("s1 = %q, want discarded", s)
	}
	if s := suggestionState(t, db, "s0"); s != "accepted" {
		t.Errorf("s0 = %q, want accepted", s)
	}
	if s := suggestionState(t, db, "s2"); s != "pending" {
		t.Errorf("s2 = %q, want pending", s)
	}
}

func TestUpdate_NonexistentWorkout(t *testing.T) {
	repo, db := newRepo(t)
	w := &workout.Workout{ID: "nope", Name: "X", Exercises: []workout.Exercise{{ID: "e9", Name: "Y"}}}

	err := repo.Update(context.Background(), "nope", profileID, w, []string{"e1"})

	if !errors.Is(err, workout.ErrWorkoutNotFound) {
		t.Fatalf("error = %v, want ErrWorkoutNotFound", err)
	}
	if n := count(t, db, `SELECT count(*) FROM Exercises WHERE id = 'e9'`); n != 0 {
		t.Error("no exercise may be created for a missing workout")
	}
	if s := suggestionState(t, db, "s1"); s != "pending" {
		t.Errorf("s1 = %q, want pending", s)
	}
}

func TestUpdate_OtherProfileIsNotFound(t *testing.T) {
	repo, _ := newRepo(t)
	w := submission(stored(t, repo))

	err := repo.Update(context.Background(), workoutID, "other-profile", w, nil)

	if !errors.Is(err, workout.ErrWorkoutNotFound) {
		t.Fatalf("error = %v, want ErrWorkoutNotFound", err)
	}
}

func TestUpdate_RollsBackEverythingOnFailure(t *testing.T) {
	repo, db := newRepo(t)
	w := submission(stored(t, repo))
	w.Name = "Changed"
	w.Exercises = w.Exercises[:1]
	// A trigger makes inserting the new exercise fail, after the Workouts update
	// and the exercise delete already ran inside the transaction.
	exec(t, db, `CREATE TRIGGER fail_insert BEFORE INSERT ON Exercises BEGIN SELECT RAISE(ABORT, 'boom'); END`)
	w.Exercises = append(w.Exercises, workout.Exercise{ID: "e3", Name: "Dips"})

	if err := repo.Update(context.Background(), workoutID, profileID, w, []string{"e2"}); err == nil {
		t.Fatal("Update error = nil, want the insert failure")
	}

	got := stored(t, repo)
	if got.Name != "Push day" || !sameIDs(ids(got), []string{"e1", "e2"}) {
		t.Errorf("workout = %q %v, want unchanged", got.Name, ids(got))
	}
	if s := suggestionState(t, db, "s2"); s != "pending" {
		t.Errorf("s2 = %q, want pending", s)
	}
}

func TestDelete_LeavesNoPendingSuggestion(t *testing.T) {
	repo, db := newRepo(t)

	if err := repo.Delete(context.Background(), workoutID, profileID); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	if n := count(t, db, `SELECT count(*) FROM LoadSuggestions WHERE workout_id = ?`, workoutID); n != 0 {
		t.Errorf("suggestions after delete = %d, want 0", n)
	}
	if n := count(t, db, `SELECT count(*) FROM Exercises WHERE workout_id = ?`, workoutID); n != 0 {
		t.Errorf("exercises after delete = %d, want 0", n)
	}
}
