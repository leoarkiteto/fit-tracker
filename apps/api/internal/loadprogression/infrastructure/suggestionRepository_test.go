package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"fittracker-api/internal/loadprogression"
	"fittracker-api/pkg/database"
)

const (
	profileA = "profile-a"
	profileB = "profile-b"
	workoutA = "workout-a"
)

var decidedAt = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

// newTestRepository opens a migrated temporary file database (never :memory:)
// with two profiles, a Treino of profile A holding exercises e1 (10 kg) and e2
// (20 kg), and one execution of it.
func newTestRepository(t *testing.T) (*SuggestionRepository, *sql.DB) {
	t.Helper()

	db := database.InitDB(filepath.Join(t.TempDir(), "test.db"))
	t.Cleanup(func() { _ = db.Close() })

	statements := []string{
		`INSERT INTO UserProfiles (id, name) VALUES ('profile-a', 'a')`,
		`INSERT INTO UserProfiles (id, name) VALUES ('profile-b', 'b')`,
		`INSERT INTO Workouts (id, name, user_profile_id, updated_at) VALUES ('workout-a', 'Peito', 'profile-a', '2020-01-01T00:00:00Z')`,
		`INSERT INTO Exercises (id, name, muscle_group, sets, reps, weight, workout_id) VALUES ('e1', 'Supino', 'chest', 3, 12, 10, 'workout-a')`,
		`INSERT INTO Exercises (id, name, muscle_group, sets, reps, weight, workout_id) VALUES ('e2', 'Agachamento', 'legs', 3, 10, 20, 'workout-a')`,
		`INSERT INTO CompletedWorkouts (id, workout_id, user_profile_id, duration_seconds) VALUES ('c1', 'workout-a', 'profile-a', 100)`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed %q: %v", statement, err)
		}
	}

	return NewSuggestionRepository(db), db
}

// seedSuggestion inserts a suggestion of profile A's Treino.
func seedSuggestion(t *testing.T, db *sql.DB, id, exerciseID, state string, previous, suggested float64, created time.Time) {
	t.Helper()

	if _, err := db.Exec(
		`INSERT INTO LoadSuggestions (id, user_profile_id, workout_id, exercise_id, completed_workout_id, direction, reason,
			previous_weight, suggested_weight, planned_sets, planned_reps, state, created_at)
		 VALUES (?, 'profile-a', 'workout-a', ?, 'c1', 'up', 'easy_met', ?, ?, 3, 12, ?, ?)`,
		id, exerciseID, previous, suggested, state, created,
	); err != nil {
		t.Fatalf("seed suggestion %s: %v", id, err)
	}
}

func exerciseWeight(t *testing.T, db *sql.DB, id string) float64 {
	t.Helper()

	var weight float64
	if err := db.QueryRow(`SELECT weight FROM Exercises WHERE id = ?`, id).Scan(&weight); err != nil {
		t.Fatalf("reading weight of %s: %v", id, err)
	}

	return weight
}

func suggestionState(t *testing.T, db *sql.DB, id string) string {
	t.Helper()

	var state string
	if err := db.QueryRow(`SELECT state FROM LoadSuggestions WHERE id = ?`, id).Scan(&state); err != nil {
		t.Fatalf("reading state of %s: %v", id, err)
	}

	return state
}

func workoutUpdatedAt(t *testing.T, db *sql.DB) time.Time {
	t.Helper()

	var updated time.Time
	if err := db.QueryRow(`SELECT updated_at FROM Workouts WHERE id = ?`, workoutA).Scan(&updated); err != nil {
		t.Fatalf("reading updated_at: %v", err)
	}

	return updated
}

func TestWorkoutExistsIsScopedByProfile(t *testing.T) {
	repo, _ := newTestRepository(t)
	ctx := context.Background()

	cases := []struct {
		profile, workout string
		want             bool
	}{
		{profileA, workoutA, true},
		{profileB, workoutA, false},
		{profileA, "missing", false},
	}
	for _, c := range cases {
		got, err := repo.WorkoutExists(ctx, c.profile, c.workout)
		if err != nil {
			t.Fatalf("WorkoutExists(%s, %s): %v", c.profile, c.workout, err)
		}
		if got != c.want {
			t.Errorf("WorkoutExists(%s, %s) = %v, want %v", c.profile, c.workout, got, c.want)
		}
	}
}

func TestListPendingReturnsOnlyPendingOldestFirst(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()

	base := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	seedSuggestion(t, db, "newer", "e2", "pending", 20, 25, base.Add(time.Hour))
	seedSuggestion(t, db, "older", "e1", "pending", 10, 12.5, base)
	seedSuggestion(t, db, "old-rejected", "e1", "rejected", 10, 12.5, base.Add(-time.Hour))
	seedSuggestion(t, db, "old-accepted", "e1", "accepted", 7.5, 10, base.Add(-2*time.Hour))

	got, err := repo.ListPending(ctx, profileA, workoutA)
	if err != nil {
		t.Fatalf("ListPending: %v", err)
	}
	if len(got) != 2 || got[0].ID != "older" || got[1].ID != "newer" {
		t.Fatalf("pending = %+v, want [older newer]", got)
	}

	first := got[0]
	if first.ProfileID != profileA || first.WorkoutID != workoutA || first.ExerciseID != "e1" ||
		first.CompletedWorkoutID != "c1" || first.Direction != loadprogression.DirectionUp ||
		first.Reason != loadprogression.ReasonEasyMet || first.PreviousWeight != 10 || first.SuggestedWeight != 12.5 ||
		first.PlannedSets != 3 || first.PlannedReps != 12 || first.State != loadprogression.StatePending ||
		first.DecidedAt != nil || !first.CreatedAt.Equal(base) {
		t.Errorf("suggestion = %+v", first)
	}

	other, err := repo.ListPending(ctx, profileB, workoutA)
	if err != nil {
		t.Fatalf("ListPending of another profile: %v", err)
	}
	if len(other) != 0 {
		t.Errorf("another profile sees %d suggestions, want 0", len(other))
	}
}

func TestGetIsScopedByProfileAndWorkout(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()
	seedSuggestion(t, db, "s1", "e1", "rejected", 10, 12.5, time.Now().UTC())

	got, err := repo.Get(ctx, profileA, workoutA, "s1")
	if err != nil || got == nil || got.State != loadprogression.StateRejected {
		t.Fatalf("Get = %+v, %v, want the rejected suggestion", got, err)
	}

	for name, args := range map[string][3]string{
		"other profile": {profileB, workoutA, "s1"},
		"other workout": {profileA, "other", "s1"},
		"unknown id":    {profileA, workoutA, "nope"},
	} {
		got, err := repo.Get(ctx, args[0], args[1], args[2])
		if err != nil || got != nil {
			t.Errorf("%s: Get = %+v, %v, want nil, nil", name, got, err)
		}
	}
}

func TestAcceptAppliesWeightAndStateAtomically(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()
	seedSuggestion(t, db, "s1", "e1", "pending", 10, 12.5, time.Now().UTC())

	s, err := repo.Get(ctx, profileA, workoutA, "s1")
	if err != nil || s == nil {
		t.Fatalf("Get: %v, %v", s, err)
	}
	if err := repo.Accept(ctx, s, decidedAt); err != nil {
		t.Fatalf("Accept: %v", err)
	}

	if got := exerciseWeight(t, db, "e1"); got != 12.5 {
		t.Errorf("e1 weight = %v, want 12.5", got)
	}
	if got := exerciseWeight(t, db, "e2"); got != 20 {
		t.Errorf("e2 weight = %v, want 20 (untouched)", got)
	}
	if got := suggestionState(t, db, "s1"); got != "accepted" {
		t.Errorf("state = %s, want accepted", got)
	}
	if got := workoutUpdatedAt(t, db); !got.Equal(decidedAt) {
		t.Errorf("Workouts.updated_at = %v, want %v", got, decidedAt)
	}

	decided, err := repo.Get(ctx, profileA, workoutA, "s1")
	if err != nil || decided == nil || decided.DecidedAt == nil || !decided.DecidedAt.Equal(decidedAt) {
		t.Errorf("decided suggestion = %+v, %v, want decidedAt %v", decided, err, decidedAt)
	}
}

func TestAcceptTwiceIsNotPendingNotStale(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()
	seedSuggestion(t, db, "s1", "e1", "pending", 10, 12.5, time.Now().UTC())
	s, _ := repo.Get(ctx, profileA, workoutA, "s1")

	if err := repo.Accept(ctx, s, decidedAt); err != nil {
		t.Fatalf("first Accept: %v", err)
	}
	if err := repo.Accept(ctx, s, decidedAt); !errors.Is(err, loadprogression.ErrNotPending) {
		t.Errorf("second Accept error = %v, want ErrNotPending", err)
	}
	if err := repo.Reject(ctx, s, decidedAt); !errors.Is(err, loadprogression.ErrNotPending) {
		t.Errorf("Reject after Accept error = %v, want ErrNotPending", err)
	}
	if got := exerciseWeight(t, db, "e1"); got != 12.5 {
		t.Errorf("e1 weight = %v, want 12.5", got)
	}
}

func TestAcceptStaleWeightRollsBack(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()
	seedSuggestion(t, db, "s1", "e1", "pending", 10, 12.5, time.Now().UTC())
	s, _ := repo.Get(ctx, profileA, workoutA, "s1")

	// The user edited the planned weight after the suggestion was made.
	if _, err := db.Exec(`UPDATE Exercises SET weight = 11 WHERE id = 'e1'`); err != nil {
		t.Fatalf("edit weight: %v", err)
	}

	if err := repo.Accept(ctx, s, decidedAt); !errors.Is(err, loadprogression.ErrStaleWeight) {
		t.Fatalf("Accept error = %v, want ErrStaleWeight", err)
	}
	if got := exerciseWeight(t, db, "e1"); got != 11 {
		t.Errorf("e1 weight = %v, want 11 (untouched)", got)
	}
	if got := suggestionState(t, db, "s1"); got != "pending" {
		t.Errorf("state = %s, want pending (rolled back)", got)
	}
	if got := workoutUpdatedAt(t, db); got.Equal(decidedAt) {
		t.Error("Workouts.updated_at changed although the accept was rolled back")
	}
}

func TestAcceptWithNullWeightIsStale(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()
	seedSuggestion(t, db, "s1", "e1", "pending", 10, 12.5, time.Now().UTC())
	s, _ := repo.Get(ctx, profileA, workoutA, "s1")

	if _, err := db.Exec(`UPDATE Exercises SET weight = NULL WHERE id = 'e1'`); err != nil {
		t.Fatalf("clear weight: %v", err)
	}
	if err := repo.Accept(ctx, s, decidedAt); !errors.Is(err, loadprogression.ErrStaleWeight) {
		t.Fatalf("Accept error = %v, want ErrStaleWeight", err)
	}
}

func TestAcceptAndRejectAreScopedByProfile(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()
	seedSuggestion(t, db, "s1", "e1", "pending", 10, 12.5, time.Now().UTC())
	s, _ := repo.Get(ctx, profileA, workoutA, "s1")

	foreign := *s
	foreign.ProfileID = profileB

	if err := repo.Accept(ctx, &foreign, decidedAt); !errors.Is(err, loadprogression.ErrNotPending) {
		t.Errorf("Accept as another profile error = %v, want ErrNotPending", err)
	}
	if err := repo.Reject(ctx, &foreign, decidedAt); !errors.Is(err, loadprogression.ErrNotPending) {
		t.Errorf("Reject as another profile error = %v, want ErrNotPending", err)
	}
	if got := exerciseWeight(t, db, "e1"); got != 10 {
		t.Errorf("e1 weight = %v, want 10", got)
	}
	if got := suggestionState(t, db, "s1"); got != "pending" {
		t.Errorf("state = %s, want pending", got)
	}
}

func TestRejectChangesOnlyTheSuggestion(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()
	seedSuggestion(t, db, "s1", "e1", "pending", 10, 12.5, time.Now().UTC())
	s, _ := repo.Get(ctx, profileA, workoutA, "s1")
	before := workoutUpdatedAt(t, db)

	if err := repo.Reject(ctx, s, decidedAt); err != nil {
		t.Fatalf("Reject: %v", err)
	}
	if got := suggestionState(t, db, "s1"); got != "rejected" {
		t.Errorf("state = %s, want rejected", got)
	}
	if got := exerciseWeight(t, db, "e1"); got != 10 {
		t.Errorf("e1 weight = %v, want 10", got)
	}
	if got := workoutUpdatedAt(t, db); !got.Equal(before) {
		t.Errorf("Workouts.updated_at = %v, want unchanged %v", got, before)
	}

	if err := repo.Reject(ctx, s, decidedAt); !errors.Is(err, loadprogression.ErrNotPending) {
		t.Errorf("second Reject error = %v, want ErrNotPending", err)
	}
}
