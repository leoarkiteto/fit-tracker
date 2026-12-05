package loadprogression

import (
	"context"
	"time"

	"fittracker-api/pkg/apperror"
)

// Errors returned by the load-suggestion use cases. They carry their HTTP
// status, so handlers render them with apperror.Write.
var (
	// ErrWorkoutNotFound is returned when the Treino does not exist for the
	// profile in the URL.
	ErrWorkoutNotFound = apperror.NotFound("Workout not found")

	// ErrSuggestionNotFound is returned when the suggestion does not exist for
	// the profile and Treino in the URL.
	ErrSuggestionNotFound = apperror.NotFound("Load suggestion not found")

	// ErrNotPending is returned when accepting or rejecting a suggestion that
	// is no longer pending.
	ErrNotPending = apperror.Conflict("Load suggestion is no longer pending")

	// ErrStaleWeight is returned when accepting a suggestion whose exercise no
	// longer has the planned weight the suggestion was made from.
	ErrStaleWeight = apperror.Conflict("Planned weight changed since the suggestion")
)

// Repository is the persistence port of the load-suggestion use cases. Every
// method is scoped by the profile: data of another profile is never visible.
//
// Table ownership: the LoadSuggestions table is owned by this slice (it reads
// it and decides pending suggestions here). The completedworkout slice
// inserts suggestions and discards pending ones, and the workout slice
// discards pending ones when an exercise is edited or removed; both write the
// table inside their own transactions so the change is atomic with their own
// writes. In turn, this slice writes Exercises.weight (and Workouts.updated_at)
// when a suggestion is accepted, in the same transaction that marks it
// accepted.
type Repository interface {
	// WorkoutExists reports whether the Treino exists for the profile.
	WorkoutExists(ctx context.Context, profileID, workoutID string) (bool, error)

	// ListPending returns the pending suggestions of the Treino, oldest first.
	ListPending(ctx context.Context, profileID, workoutID string) ([]Suggestion, error)

	// ListAccepted returns every accepted suggestion of the Treino (DecidedAt
	// set), oldest created first (then by id). The in-effect rule, including
	// which accepted suggestion is the latest by DecidedAt, is applied by the
	// service.
	ListAccepted(ctx context.Context, profileID, workoutID string) ([]Suggestion, error)

	// ExerciseWeights returns the current planned weight of each exercise that
	// still belongs to the Treino, keyed by exercise id. Exercises without a
	// planned weight are absent.
	ExerciseWeights(ctx context.Context, profileID, workoutID string) (map[string]float64, error)

	// LastExecutions returns, per exercise id, the instant of the most recent
	// execution of the Treino (of the profile) in which the exercise was not
	// skipped. Exercises never executed are absent.
	LastExecutions(ctx context.Context, profileID, workoutID string) (map[string]time.Time, error)

	// Get returns one suggestion of the Treino in any state, or nil, nil when
	// it does not exist for that profile and Treino.
	Get(ctx context.Context, profileID, workoutID, id string) (*Suggestion, error)

	// Accept atomically marks the suggestion accepted at the given instant and
	// sets the exercise's planned weight to the suggested weight. It returns
	// ErrNotPending when the suggestion is not pending (checked first) and
	// ErrStaleWeight when the planned weight no longer equals the previous
	// weight; nothing is written in either case.
	Accept(ctx context.Context, s *Suggestion, at time.Time) error

	// Reject marks the suggestion rejected at the given instant and changes
	// nothing else. It returns ErrNotPending when it is not pending.
	Reject(ctx context.Context, s *Suggestion, at time.Time) error
}
