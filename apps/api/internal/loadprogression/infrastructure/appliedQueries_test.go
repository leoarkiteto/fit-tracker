package infrastructure

import (
	"context"
	"testing"
	"time"
)

func TestListAcceptedReturnsOnlyAcceptedOfTheTreino(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()
	created := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

	seedSuggestion(t, db, "s-pending", "e1", "pending", 10, 12.5, created)
	seedSuggestion(t, db, "s-rejected", "e1", "rejected", 10, 12.5, created)
	seedSuggestion(t, db, "s-accepted", "e1", "accepted", 10, 12.5, created)
	if _, err := db.Exec(`UPDATE LoadSuggestions SET decided_at = ? WHERE id = 's-accepted'`, decidedAt); err != nil {
		t.Fatalf("decide: %v", err)
	}

	got, err := repo.ListAccepted(ctx, profileA, workoutA)
	if err != nil {
		t.Fatalf("ListAccepted: %v", err)
	}
	if len(got) != 1 || got[0].ID != "s-accepted" || got[0].DecidedAt == nil || !got[0].DecidedAt.Equal(decidedAt) {
		t.Errorf("ListAccepted = %+v, want only s-accepted decided at %v", got, decidedAt)
	}

	other, err := repo.ListAccepted(ctx, profileB, workoutA)
	if err != nil {
		t.Fatalf("ListAccepted other profile: %v", err)
	}
	if len(other) != 0 {
		t.Errorf("other profile sees %v", other)
	}
}

func TestExerciseWeights(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()

	got, err := repo.ExerciseWeights(ctx, profileA, workoutA)
	if err != nil {
		t.Fatalf("ExerciseWeights: %v", err)
	}
	if len(got) != 2 || got["e1"] != 10 || got["e2"] != 20 {
		t.Errorf("ExerciseWeights = %v, want e1=10 e2=20", got)
	}

	if _, err := db.Exec(`UPDATE Exercises SET weight = NULL WHERE id = 'e2'`); err != nil {
		t.Fatalf("null weight: %v", err)
	}
	got, err = repo.ExerciseWeights(ctx, profileA, workoutA)
	if err != nil {
		t.Fatalf("ExerciseWeights: %v", err)
	}
	if _, has := got["e2"]; has || len(got) != 1 {
		t.Errorf("ExerciseWeights with null weight = %v, want only e1", got)
	}

	other, err := repo.ExerciseWeights(ctx, profileB, workoutA)
	if err != nil {
		t.Fatalf("ExerciseWeights other profile: %v", err)
	}
	if len(other) != 0 {
		t.Errorf("other profile sees %v", other)
	}
}

func TestLastExecutionsComparesInstantsNotText(t *testing.T) {
	repo, db := newTestRepository(t)
	ctx := context.Background()

	// Textually "2026-12-05 23:00:00+14:00" > "2026-12-05 12:00:00Z", but it is
	// the earlier instant (09:00Z). The UTC row is the latest.
	zone := time.FixedZone("+14", 14*3600)
	early := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC).In(zone)
	late := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

	statements := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO CompletedWorkouts (id, workout_id, user_profile_id, completed_at) VALUES ('c-early', 'workout-a', 'profile-a', ?)`, []any{early}},
		{`INSERT INTO CompletedWorkouts (id, workout_id, user_profile_id, completed_at) VALUES ('c-late', 'workout-a', 'profile-a', ?)`, []any{late}},
		{`INSERT INTO CompletedWorkoutExercises (id, completed_workout_id, exercise_id, position, name, skipped) VALUES ('x1', 'c-early', 'e1', 1, 'Supino', 0)`, nil},
		{`INSERT INTO CompletedWorkoutExercises (id, completed_workout_id, exercise_id, position, name, skipped) VALUES ('x2', 'c-late', 'e1', 1, 'Supino', 0)`, nil},
		// e2 only skipped in the latest execution: its instant is the earlier one.
		{`INSERT INTO CompletedWorkoutExercises (id, completed_workout_id, exercise_id, position, name, skipped) VALUES ('x3', 'c-early', 'e2', 2, 'Agachamento', 0)`, nil},
		{`INSERT INTO CompletedWorkoutExercises (id, completed_workout_id, exercise_id, position, name, skipped) VALUES ('x4', 'c-late', 'e2', 2, 'Agachamento', 1)`, nil},
	}
	for _, s := range statements {
		if _, err := db.Exec(s.query, s.args...); err != nil {
			t.Fatalf("seed %q: %v", s.query, err)
		}
	}

	got, err := repo.LastExecutions(ctx, profileA, workoutA)
	if err != nil {
		t.Fatalf("LastExecutions: %v", err)
	}
	if !got["e1"].Equal(late) {
		t.Errorf("e1 last = %v, want %v", got["e1"], late)
	}
	if !got["e2"].Equal(early) {
		t.Errorf("e2 last = %v, want %v (skipped execution ignored)", got["e2"], early)
	}

	other, err := repo.LastExecutions(ctx, profileB, workoutA)
	if err != nil {
		t.Fatalf("LastExecutions other profile: %v", err)
	}
	if len(other) != 0 {
		t.Errorf("other profile sees %v", other)
	}
}
