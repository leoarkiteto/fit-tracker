// Package infrastructure implements the completed-workout slice outbound ports
// on SQLite.
package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"fittracker-api/internal/completedworkout"
)

// CompletedWorkoutRepository is the SQLite implementation of
// completedworkout.Repository.
type CompletedWorkoutRepository struct {
	db *sql.DB
}

var _ completedworkout.Repository = (*CompletedWorkoutRepository)(nil)

// NewCompletedWorkoutRepository builds the training-history repository.
func NewCompletedWorkoutRepository(db *sql.DB) *CompletedWorkoutRepository {
	return &CompletedWorkoutRepository{db: db}
}

// GetByProfile returns the history of a profile, newest first.
func (r *CompletedWorkoutRepository) GetByProfile(
	ctx context.Context,
	profileID string,
) ([]completedworkout.CompletedWorkout, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT id, workout_id, user_profile_id, completed_at, duration_seconds, feedback
		 FROM CompletedWorkouts WHERE user_profile_id = ? ORDER BY completed_at DESC`,
		profileID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []completedworkout.CompletedWorkout
	for rows.Next() {
		var c completedworkout.CompletedWorkout
		var duration sql.NullInt64
		var feedback sql.NullString
		err := rows.Scan(&c.ID, &c.WorkoutID, &c.UserProfileID, &c.CompletedAt, &duration, &feedback)
		if err != nil {
			return nil, err
		}
		c.DurationSeconds = int(duration.Int64)
		c.Feedback = toFeedback(feedback)
		history = append(history, c)
	}

	return history, rows.Err()
}

// Save records a completed workout with its exercises and sets in one
// transaction. A session id already recorded for the profile is reported as
// completedworkout.ErrDuplicateSession.
func (r *CompletedWorkoutRepository) Save(
	ctx context.Context,
	c *completedworkout.CompletedWorkout,
	exercises []completedworkout.ExecutedExercise,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// A no-op once the transaction is committed.
	defer func() { _ = tx.Rollback() }()

	var feedback any
	if c.Feedback != nil {
		feedback = string(*c.Feedback)
	}
	var sessionID any
	if c.SessionID != nil {
		sessionID = *c.SessionID
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO CompletedWorkouts (id, workout_id, user_profile_id, completed_at, duration_seconds, feedback, session_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		c.ID,
		c.WorkoutID,
		c.UserProfileID,
		c.CompletedAt,
		c.DurationSeconds,
		feedback,
		sessionID,
	)
	if err != nil {
		return mapSaveError(err)
	}

	for _, exercise := range exercises {
		_, err = tx.ExecContext(
			ctx,
			`INSERT INTO CompletedWorkoutExercises (id, completed_workout_id, exercise_id, position, name, muscle_group, skipped)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			exercise.ID,
			c.ID,
			exercise.ExerciseID,
			exercise.Position,
			exercise.Name,
			exercise.MuscleGroup,
			exercise.Skipped,
		)
		if err != nil {
			return err
		}

		for _, set := range exercise.Sets {
			_, err = tx.ExecContext(
				ctx,
				`INSERT INTO CompletedWorkoutSets (id, completed_workout_exercise_id, set_number, planned_reps, planned_weight, reps, weight, to_failure, is_extra)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				set.ID,
				exercise.ID,
				set.SetNumber,
				set.PlannedReps,
				set.PlannedWeight,
				set.Reps,
				set.Weight,
				set.ToFailure,
				set.IsExtra,
			)
			if err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// GetBySessionID returns the execution a profile recorded for a session id, or
// nil, nil when there is none.
func (r *CompletedWorkoutRepository) GetBySessionID(
	ctx context.Context,
	profileID, sessionID string,
) (*completedworkout.CompletedWorkout, error) {
	row := r.db.QueryRowContext(
		ctx,
		`SELECT id, workout_id, user_profile_id, completed_at, duration_seconds, feedback
		 FROM CompletedWorkouts WHERE user_profile_id = ? AND session_id = ?`,
		profileID,
		sessionID,
	)

	c, err := scanSummary(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	c.SessionID = &sessionID

	return &c, nil
}

// GetByID returns one execution with its exercises ordered by position and its
// sets ordered by set number, or nil, nil when the id is unknown or belongs to
// another profile.
func (r *CompletedWorkoutRepository) GetByID(
	ctx context.Context,
	profileID, id string,
) (*completedworkout.Execution, error) {
	row := r.db.QueryRowContext(
		ctx,
		`SELECT id, workout_id, user_profile_id, completed_at, duration_seconds, feedback
		 FROM CompletedWorkouts WHERE user_profile_id = ? AND id = ?`,
		profileID,
		id,
	)

	c, err := scanSummary(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	exercises, err := r.exercisesOf(ctx, c.ID)
	if err != nil {
		return nil, err
	}

	return &completedworkout.Execution{CompletedWorkout: c, Exercises: exercises}, nil
}

// exercisesOf loads the exercises of an execution with their sets. It always
// returns non-nil slices.
func (r *CompletedWorkoutRepository) exercisesOf(
	ctx context.Context,
	completedWorkoutID string,
) ([]completedworkout.ExecutedExercise, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT id, exercise_id, position, name, muscle_group, skipped
		 FROM CompletedWorkoutExercises WHERE completed_workout_id = ? ORDER BY position, id`,
		completedWorkoutID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	exercises := []completedworkout.ExecutedExercise{}
	for rows.Next() {
		var e completedworkout.ExecutedExercise
		var exerciseID, muscleGroup sql.NullString
		if err := rows.Scan(&e.ID, &exerciseID, &e.Position, &e.Name, &muscleGroup, &e.Skipped); err != nil {
			return nil, err
		}
		if exerciseID.Valid {
			e.ExerciseID = &exerciseID.String
		}
		e.MuscleGroup = muscleGroup.String
		e.Sets = []completedworkout.SetLog{}
		exercises = append(exercises, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Release the connection before the second query.
	if err := rows.Close(); err != nil {
		return nil, err
	}

	for i := range exercises {
		sets, err := r.setsOf(ctx, exercises[i].ID)
		if err != nil {
			return nil, err
		}
		exercises[i].Sets = sets
	}

	return exercises, nil
}

// setsOf loads the sets of one executed exercise, ordered by set number.
func (r *CompletedWorkoutRepository) setsOf(
	ctx context.Context,
	exerciseID string,
) ([]completedworkout.SetLog, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT id, set_number, planned_reps, planned_weight, reps, weight, to_failure, is_extra
		 FROM CompletedWorkoutSets WHERE completed_workout_exercise_id = ? ORDER BY set_number, id`,
		exerciseID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	sets := []completedworkout.SetLog{}
	for rows.Next() {
		var s completedworkout.SetLog
		var plannedReps sql.NullInt64
		var plannedWeight, weight sql.NullFloat64
		err := rows.Scan(
			&s.ID, &s.SetNumber, &plannedReps, &plannedWeight, &s.Reps, &weight, &s.ToFailure, &s.IsExtra,
		)
		if err != nil {
			return nil, err
		}
		if plannedReps.Valid {
			v := int(plannedReps.Int64)
			s.PlannedReps = &v
		}
		if plannedWeight.Valid {
			s.PlannedWeight = &plannedWeight.Float64
		}
		if weight.Valid {
			s.Weight = &weight.Float64
		}
		sets = append(sets, s)
	}

	return sets, rows.Err()
}

// rowScanner is the part of *sql.Row that scanSummary needs.
type rowScanner interface {
	Scan(dest ...any) error
}

// scanSummary reads the summary columns of CompletedWorkouts.
func scanSummary(row rowScanner) (completedworkout.CompletedWorkout, error) {
	var c completedworkout.CompletedWorkout
	var duration sql.NullInt64
	var feedback sql.NullString

	err := row.Scan(&c.ID, &c.WorkoutID, &c.UserProfileID, &c.CompletedAt, &duration, &feedback)
	if err != nil {
		return completedworkout.CompletedWorkout{}, err
	}
	c.DurationSeconds = int(duration.Int64)
	c.Feedback = toFeedback(feedback)

	return c, nil
}

// toFeedback converts a nullable column into the domain value.
func toFeedback(value sql.NullString) *completedworkout.Feedback {
	if !value.Valid {
		return nil
	}

	f := completedworkout.Feedback(value.String)

	return &f
}

// mapSaveError turns the unique violation of the (profile, session) index into
// the domain error. Any other failure, including a duplicate primary key, is
// returned untouched.
func mapSaveError(err error) error {
	var sqliteErr *sqlite.Error
	if errors.As(err, &sqliteErr) &&
		sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE &&
		strings.Contains(sqliteErr.Error(), "session_id") {
		return completedworkout.ErrDuplicateSession
	}

	return err
}

// CountByProfile counts every completed workout of a profile.
func (r *CompletedWorkoutRepository) CountByProfile(ctx context.Context, profileID string) (int, error) {
	var total int
	err := r.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM CompletedWorkouts WHERE user_profile_id = ?`,
		profileID,
	).Scan(&total)
	if err != nil {
		return 0, err
	}

	return total, nil
}

// CountByProfileSince counts the workouts completed at or after an instant.
func (r *CompletedWorkoutRepository) CountByProfileSince(
	ctx context.Context,
	profileID string,
	since time.Time,
) (int, error) {
	var total int
	err := r.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM CompletedWorkouts WHERE user_profile_id = ? AND completed_at >= ?`,
		profileID,
		since,
	).Scan(&total)
	if err != nil {
		return 0, err
	}

	return total, nil
}

// SumDurationByProfile totals the recorded duration in seconds.
func (r *CompletedWorkoutRepository) SumDurationByProfile(ctx context.Context, profileID string) (int, error) {
	var seconds int
	err := r.db.QueryRowContext(
		ctx,
		`SELECT COALESCE(SUM(duration_seconds), 0) FROM CompletedWorkouts WHERE user_profile_id = ?`,
		profileID,
	).Scan(&seconds)
	if err != nil {
		return 0, err
	}

	return seconds, nil
}
