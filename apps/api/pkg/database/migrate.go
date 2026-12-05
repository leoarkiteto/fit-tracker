package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"log"
)

// migrationStep is one ordered change to the schema. Steps are applied once,
// in ascending version order, and are never edited after release (ADR 0004).
type migrationStep struct {
	// version is the PRAGMA user_version the database has after the step.
	version int
	// tables lists the tables the step creates or rebuilds. Only these are
	// checked with PRAGMA foreign_key_check before the step commits, so old
	// orphans elsewhere do not stop the API from starting.
	tables []string
	// apply runs the step inside the migration transaction.
	apply func(ctx context.Context, tx *sql.Tx) error
}

// migrations is the ordered list of steps applied after the base schema.
var migrations = []migrationStep{
	{
		version: 1,
		tables:  []string{"CompletedWorkouts", "CompletedWorkoutExercises", "CompletedWorkoutSets"},
		apply:   stepCompletedWorkoutsSnapshot,
	},
	{
		version: 2,
		tables:  []string{"CompletedWorkoutExercises", "LoadSuggestions"},
		apply:   stepLoadProgression,
	},
}

// migrate applies every step above the database's PRAGMA user_version. Each
// step runs on one dedicated connection: foreign keys are switched off outside
// the transaction, the step runs, the foreign keys of the tables it touched
// are checked, user_version is written inside the transaction and the commit
// happens before foreign keys are switched on again.
func migrate(db *sql.DB, steps []migrationStep) (err error) {
	ctx := context.Background()

	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("migrate: acquire connection: %w", err)
	}
	defer conn.Close()

	var current int
	if err = conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return fmt.Errorf("migrate: read user_version: %w", err)
	}

	for i := 1; i < len(steps); i++ {
		if steps[i].version <= steps[i-1].version {
			return fmt.Errorf("migrate: step versions must be strictly ascending (got %d after %d)", steps[i].version, steps[i-1].version)
		}
	}

	for _, step := range steps {
		if step.version <= current {
			continue
		}
		if err = applyStep(ctx, conn, step); err != nil {
			return fmt.Errorf("migrate: step %d: %w", step.version, err)
		}
	}
	return nil
}

// applyStep runs one step on conn and always leaves foreign keys switched on.
func applyStep(ctx context.Context, conn *sql.Conn, step migrationStep) (err error) {
	if _, err = conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		return fmt.Errorf("disable foreign keys: %w", err)
	}
	defer func() {
		if _, onErr := conn.ExecContext(context.Background(), "PRAGMA foreign_keys = ON"); onErr != nil {
			// Never hand a connection without enforcement back to the pool.
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
			err = errors.Join(err, fmt.Errorf("re-enable foreign keys: %w", onErr))
		}
	}()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // no-op after a successful commit

	if err = step.apply(ctx, tx); err != nil {
		return err
	}

	for _, table := range step.tables {
		if err = checkForeignKeys(ctx, tx, table); err != nil {
			return err
		}
	}

	// PRAGMA does not accept bound parameters; version is a trusted integer.
	if _, err = tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", step.version)); err != nil {
		return fmt.Errorf("write user_version: %w", err)
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// checkForeignKeys fails if any row of table violates a foreign key.
func checkForeignKeys(ctx context.Context, tx *sql.Tx, table string) error {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf("PRAGMA foreign_key_check(%q)", table))
	if err != nil {
		return fmt.Errorf("foreign_key_check(%s): %w", table, err)
	}
	defer rows.Close()

	if rows.Next() {
		var child string
		var rowid sql.NullInt64
		var parent string
		var fkid int
		if err = rows.Scan(&child, &rowid, &parent, &fkid); err != nil {
			return fmt.Errorf("foreign_key_check(%s): %w", table, err)
		}
		return fmt.Errorf("foreign key violation in %s (rowid %d) referencing %s", child, rowid.Int64, parent)
	}
	return rows.Err()
}

// stepLoadProgression adds the effort and planned set count to executed
// exercises (NULL for executions recorded before this step) and creates
// LoadSuggestions, the progressive-overload suggestions of a Treino exercise.
// At most one suggestion per exercise is pending (partial unique index).
// completed_workout_id cascades only when a profile is deleted: executions are
// never deleted otherwise (ADR 0003). The Workouts cascade removes a Treino's
// suggestions with it.
func stepLoadProgression(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `
		ALTER TABLE CompletedWorkoutExercises
			ADD COLUMN effort TEXT CHECK (effort IN ('easy', 'moderate', 'hard'));
		ALTER TABLE CompletedWorkoutExercises ADD COLUMN planned_sets INTEGER`); err != nil {
		return fmt.Errorf("alter CompletedWorkoutExercises: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE LoadSuggestions (
			id TEXT PRIMARY KEY,
			user_profile_id TEXT NOT NULL REFERENCES UserProfiles(id),
			workout_id TEXT NOT NULL REFERENCES Workouts(id) ON DELETE CASCADE,
			exercise_id TEXT NOT NULL,
			completed_workout_id TEXT NOT NULL REFERENCES CompletedWorkouts(id) ON DELETE CASCADE,
			direction TEXT NOT NULL CHECK (direction IN ('up', 'down')),
			reason TEXT NOT NULL CHECK (reason IN ('easy_met', 'moderate_met_twice', 'hard_not_met')),
			previous_weight REAL NOT NULL,
			suggested_weight REAL NOT NULL,
			planned_sets INTEGER NOT NULL,
			planned_reps INTEGER NOT NULL,
			state TEXT NOT NULL CHECK (state IN ('pending', 'accepted', 'rejected', 'discarded')),
			created_at DATETIME NOT NULL,
			decided_at DATETIME
		);
		CREATE UNIQUE INDEX UX_LoadSuggestions_PendingExercise
			ON LoadSuggestions (exercise_id) WHERE state = 'pending';
		CREATE INDEX IX_LoadSuggestions_Profile_Workout_State
			ON LoadSuggestions (user_profile_id, workout_id, state)`); err != nil {
		return fmt.Errorf("create LoadSuggestions: %w", err)
	}
	return nil
}

// stepCompletedWorkoutsSnapshot rebuilds CompletedWorkouts without the
// foreign key to Workouts (so deleting a Treino keeps its executions), adds
// the execution columns and creates the snapshot tables (ADR 0003).
func stepCompletedWorkoutsSnapshot(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE CompletedWorkouts_new (
			id TEXT PRIMARY KEY,
			workout_id TEXT NOT NULL,
			user_profile_id TEXT NOT NULL,
			completed_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			duration_seconds INTEGER,
			feedback TEXT CHECK (feedback IN ('light', 'ok', 'heavy')),
			session_id TEXT,
			FOREIGN KEY (user_profile_id) REFERENCES UserProfiles(id)
		)`); err != nil {
		return fmt.Errorf("create CompletedWorkouts_new: %w", err)
	}

	// Executions of a profile that no longer exists are unreachable by the
	// API and would violate the new table's foreign key: drop them and say so.
	var dropped int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM CompletedWorkouts
		WHERE user_profile_id NOT IN (SELECT id FROM UserProfiles)`).Scan(&dropped); err != nil {
		return fmt.Errorf("count orphan executions: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO CompletedWorkouts_new (id, workout_id, user_profile_id, completed_at, duration_seconds)
		SELECT id, workout_id, user_profile_id, completed_at, duration_seconds
		FROM CompletedWorkouts
		WHERE user_profile_id IN (SELECT id FROM UserProfiles)`); err != nil {
		return fmt.Errorf("copy CompletedWorkouts: %w", err)
	}
	if dropped > 0 {
		log.Printf("migration 1: dropped %d execution(s) whose profile no longer exists", dropped)
	}

	if _, err := tx.ExecContext(ctx, `DROP TABLE CompletedWorkouts`); err != nil {
		return fmt.Errorf("drop CompletedWorkouts: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `ALTER TABLE CompletedWorkouts_new RENAME TO CompletedWorkouts`); err != nil {
		return fmt.Errorf("rename CompletedWorkouts_new: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		CREATE UNIQUE INDEX IX_CompletedWorkouts_UserProfileId_SessionId
			ON CompletedWorkouts (user_profile_id, session_id) WHERE session_id IS NOT NULL;
		CREATE INDEX IX_CompletedWorkouts_UserProfileId_CompletedAt
			ON CompletedWorkouts (user_profile_id, completed_at)`); err != nil {
		return fmt.Errorf("create CompletedWorkouts indexes: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE CompletedWorkoutExercises (
			id TEXT PRIMARY KEY,
			completed_workout_id TEXT NOT NULL,
			exercise_id TEXT,
			position INTEGER NOT NULL,
			name TEXT NOT NULL,
			muscle_group TEXT,
			skipped BOOLEAN NOT NULL DEFAULT 0,
			FOREIGN KEY (completed_workout_id) REFERENCES CompletedWorkouts(id) ON DELETE CASCADE
		);
		CREATE INDEX IX_CompletedWorkoutExercises_CompletedWorkoutId
			ON CompletedWorkoutExercises (completed_workout_id);

		CREATE TABLE CompletedWorkoutSets (
			id TEXT PRIMARY KEY,
			completed_workout_exercise_id TEXT NOT NULL,
			set_number INTEGER NOT NULL,
			planned_reps INTEGER,
			planned_weight REAL,
			reps INTEGER NOT NULL,
			weight REAL,
			to_failure BOOLEAN NOT NULL DEFAULT 0,
			is_extra BOOLEAN NOT NULL DEFAULT 0,
			FOREIGN KEY (completed_workout_exercise_id) REFERENCES CompletedWorkoutExercises(id) ON DELETE CASCADE
		);
		CREATE INDEX IX_CompletedWorkoutSets_CompletedWorkoutExerciseId
			ON CompletedWorkoutSets (completed_workout_exercise_id)`); err != nil {
		return fmt.Errorf("create snapshot tables: %w", err)
	}
	return nil
}
