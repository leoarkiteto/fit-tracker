package completedworkout

import (
	"context"
	"time"
)

// Repository is the outbound port for training-history persistence.
// Implementations live in the slice's infrastructure package.
type Repository interface {
	// GetByProfile returns the history of a profile, newest first.
	GetByProfile(ctx context.Context, profileID string) ([]CompletedWorkout, error)

	// Save records a completed workout together with its exercises and sets in
	// one transaction: either everything is stored or nothing is. Ids,
	// positions and timestamps are expected to be filled in already. It returns
	// ErrDuplicateSession when c.SessionID was already recorded for the profile.
	Save(ctx context.Context, c *CompletedWorkout, exercises []ExecutedExercise) error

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
