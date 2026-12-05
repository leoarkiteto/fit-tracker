// Package infrastructure implements the load-progression slice outbound ports
// on SQLite.
package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"fittracker-api/internal/loadprogression"
)

// SuggestionRepository is the SQLite implementation of
// loadprogression.Repository.
type SuggestionRepository struct {
	db *sql.DB
}

var _ loadprogression.Repository = (*SuggestionRepository)(nil)

// NewSuggestionRepository builds the load-suggestion repository.
func NewSuggestionRepository(db *sql.DB) *SuggestionRepository {
	return &SuggestionRepository{db: db}
}

const suggestionColumns = `id, user_profile_id, workout_id, exercise_id, completed_workout_id, direction, reason,
	previous_weight, suggested_weight, planned_sets, planned_reps, state, created_at, decided_at`

// WorkoutExists reports whether the Treino exists for the profile.
func (r *SuggestionRepository) WorkoutExists(ctx context.Context, profileID, workoutID string) (bool, error) {
	var found int
	err := r.db.QueryRowContext(
		ctx,
		`SELECT 1 FROM Workouts WHERE id = ? AND user_profile_id = ?`,
		workoutID, profileID,
	).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	return true, nil
}

// ListPending returns the pending suggestions of the Treino, oldest first.
func (r *SuggestionRepository) ListPending(
	ctx context.Context,
	profileID, workoutID string,
) ([]loadprogression.Suggestion, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT `+suggestionColumns+` FROM LoadSuggestions
		 WHERE user_profile_id = ? AND workout_id = ? AND state = ?
		 ORDER BY created_at, id`,
		profileID, workoutID, string(loadprogression.StatePending),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pending []loadprogression.Suggestion
	for rows.Next() {
		s, err := scanSuggestion(rows)
		if err != nil {
			return nil, err
		}
		pending = append(pending, s)
	}

	return pending, rows.Err()
}

// ListAccepted returns every accepted suggestion of the Treino.
func (r *SuggestionRepository) ListAccepted(
	ctx context.Context,
	profileID, workoutID string,
) ([]loadprogression.Suggestion, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT `+suggestionColumns+` FROM LoadSuggestions
		 WHERE user_profile_id = ? AND workout_id = ? AND state = ?
		 ORDER BY created_at, id`,
		profileID, workoutID, string(loadprogression.StateAccepted),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var accepted []loadprogression.Suggestion
	for rows.Next() {
		s, err := scanSuggestion(rows)
		if err != nil {
			return nil, err
		}
		accepted = append(accepted, s)
	}

	return accepted, rows.Err()
}

// ExerciseWeights returns the planned weight of each exercise of the Treino.
func (r *SuggestionRepository) ExerciseWeights(
	ctx context.Context,
	profileID, workoutID string,
) (map[string]float64, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT e.id, e.weight FROM Exercises e
		 JOIN Workouts w ON w.id = e.workout_id
		 WHERE w.id = ? AND w.user_profile_id = ? AND e.weight IS NOT NULL`,
		workoutID, profileID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	weights := map[string]float64{}
	for rows.Next() {
		var id string
		var weight float64
		if err := rows.Scan(&id, &weight); err != nil {
			return nil, err
		}
		weights[id] = weight
	}

	return weights, rows.Err()
}

// LastExecutions returns the latest completed_at per exercise among the
// executions of the Treino where the exercise was not skipped. The instants are
// compared in Go: rows hold local time with offset or UTC, so text order is
// not chronological.
func (r *SuggestionRepository) LastExecutions(
	ctx context.Context,
	profileID, workoutID string,
) (map[string]time.Time, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT x.exercise_id, c.completed_at
		 FROM CompletedWorkoutExercises x
		 JOIN CompletedWorkouts c ON c.id = x.completed_workout_id
		 WHERE c.workout_id = ? AND c.user_profile_id = ? AND x.skipped = 0
		   AND x.exercise_id IS NOT NULL AND c.completed_at IS NOT NULL`,
		workoutID, profileID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	last := map[string]time.Time{}
	for rows.Next() {
		var exerciseID string
		var completedAt time.Time
		if err := rows.Scan(&exerciseID, &completedAt); err != nil {
			return nil, err
		}
		if current, seen := last[exerciseID]; !seen || completedAt.After(current) {
			last[exerciseID] = completedAt
		}
	}

	return last, rows.Err()
}

// Get returns one suggestion of the Treino in any state, or nil, nil.
func (r *SuggestionRepository) Get(
	ctx context.Context,
	profileID, workoutID, id string,
) (*loadprogression.Suggestion, error) {
	row := r.db.QueryRowContext(
		ctx,
		`SELECT `+suggestionColumns+` FROM LoadSuggestions
		 WHERE id = ? AND user_profile_id = ? AND workout_id = ?`,
		id, profileID, workoutID,
	)

	s, err := scanSuggestion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &s, nil
}

// Accept marks the suggestion accepted and sets the exercise's planned weight to
// the suggested weight in one transaction. The pending check runs first so a
// repeated accept is ErrNotPending, not ErrStaleWeight; any failure rolls back
// both writes.
func (r *SuggestionRepository) Accept(ctx context.Context, s *loadprogression.Suggestion, at time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := markDecided(ctx, tx, s, loadprogression.StateAccepted, at); err != nil {
		return err
	}

	// The weight is only changed while it still equals the one the suggestion
	// was made from (a Treino edit in the meantime wins), and only for an
	// exercise of this Treino of this profile.
	result, err := tx.ExecContext(
		ctx,
		`UPDATE Exercises SET weight = ?
		 WHERE id = ? AND workout_id = ? AND weight = ?
		   AND workout_id IN (SELECT id FROM Workouts WHERE id = ? AND user_profile_id = ?)`,
		s.SuggestedWeight, s.ExerciseID, s.WorkoutID, s.PreviousWeight, s.WorkoutID, s.ProfileID,
	)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return loadprogression.ErrStaleWeight
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE Workouts SET updated_at = ? WHERE id = ? AND user_profile_id = ?`,
		at, s.WorkoutID, s.ProfileID,
	); err != nil {
		return err
	}

	return tx.Commit()
}

// Reject marks the suggestion rejected and changes nothing else.
func (r *SuggestionRepository) Reject(ctx context.Context, s *loadprogression.Suggestion, at time.Time) error {
	return markDecided(ctx, r.db, s, loadprogression.StateRejected, at)
}

// execer is the part of *sql.DB and *sql.Tx that markDecided needs.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// markDecided moves a pending suggestion to state; ErrNotPending when no pending
// row of that profile and Treino matches.
func markDecided(
	ctx context.Context,
	db execer,
	s *loadprogression.Suggestion,
	state loadprogression.State,
	at time.Time,
) error {
	result, err := db.ExecContext(
		ctx,
		`UPDATE LoadSuggestions SET state = ?, decided_at = ?
		 WHERE id = ? AND user_profile_id = ? AND workout_id = ? AND state = ?`,
		string(state), at, s.ID, s.ProfileID, s.WorkoutID, string(loadprogression.StatePending),
	)
	if err != nil {
		return err
	}

	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return loadprogression.ErrNotPending
	}

	return nil
}

// rowScanner is the part of *sql.Row and *sql.Rows that scanSuggestion needs.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanSuggestion(row rowScanner) (loadprogression.Suggestion, error) {
	var s loadprogression.Suggestion
	var direction, reason, state string
	var decidedAt sql.NullTime

	err := row.Scan(
		&s.ID, &s.ProfileID, &s.WorkoutID, &s.ExerciseID, &s.CompletedWorkoutID, &direction, &reason,
		&s.PreviousWeight, &s.SuggestedWeight, &s.PlannedSets, &s.PlannedReps, &state, &s.CreatedAt, &decidedAt,
	)
	if err != nil {
		return loadprogression.Suggestion{}, err
	}

	s.Direction = loadprogression.Direction(direction)
	s.Reason = loadprogression.Reason(reason)
	s.State = loadprogression.State(state)
	if decidedAt.Valid {
		t := decidedAt.Time
		s.DecidedAt = &t
	}

	return s, nil
}
