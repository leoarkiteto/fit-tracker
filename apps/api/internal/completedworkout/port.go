package completedworkout

import (
	"context"
	"time"

	"fittracker-api/internal/loadprogression"
)

// Repository is the outbound port for training-history persistence.
// Implementations live in the slice's infrastructure package.
type Repository interface {
	// GetByProfile returns the history of a profile, newest first.
	GetByProfile(ctx context.Context, profileID string) ([]CompletedWorkout, error)

	// Save records a completed workout together with its exercises, sets and
	// load suggestions in one transaction: either everything is stored or
	// nothing is. Ids, positions and timestamps are expected to be filled in
	// already. For each suggestion, only when the Exercises row it refers to
	// still has the suggestion's workout and previous weight, the pending
	// suggestion of that exercise is discarded and the new one stored;
	// otherwise the suggestion is skipped silently. It returns
	// ErrDuplicateSession when c.SessionID was already recorded for the profile.
	Save(
		ctx context.Context,
		c *CompletedWorkout,
		exercises []ExecutedExercise,
		suggestions []loadprogression.Suggestion,
	) error

	// CurrentPlannedWeights returns the current planned weight of every
	// exercise of a Treino of the profile, keyed by exercise id. An unknown
	// Treino, or one of another profile, yields an empty map.
	CurrentPlannedWeights(ctx context.Context, profileID, workoutID string) (map[string]*float64, error)

	// PreviousOutcome returns the most recent execution of the exercise, in an
	// execution of that Treino and profile completed before the given instant,
	// that was not skipped and has an effort, with its sets. It returns nil,
	// nil when there is none.
	PreviousOutcome(
		ctx context.Context,
		profileID, workoutID, exerciseID string,
		before time.Time,
	) (*loadprogression.Outcome, error)

	// GetBySessionID returns the execution a profile recorded for a session id,
	// or nil, nil when there is none.
	GetBySessionID(ctx context.Context, profileID, sessionID string) (*CompletedWorkout, error)

	// GetByID returns one execution with its exercises (ordered by position)
	// and sets (ordered by set number), or nil, nil when the id is unknown or
	// belongs to another profile.
	GetByID(ctx context.Context, profileID, id string) (*Execution, error)

	// CountByProfile counts every completed workout of a profile.
	CountByProfile(ctx context.Context, profileID string) (int, error)

	// CountByProfileSince counts the workouts completed at or after an instant.
	CountByProfileSince(ctx context.Context, profileID string, since time.Time) (int, error)

	// SumDurationByProfile totals the recorded duration in seconds, returning 0
	// for a profile with no history.
	SumDurationByProfile(ctx context.Context, profileID string) (int, error)
}
