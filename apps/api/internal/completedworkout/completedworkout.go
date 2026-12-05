// Package completedworkout owns the training-history domain.
package completedworkout

import (
	"errors"
	"time"

	"fittracker-api/internal/loadprogression"
)

// Feedback is the subjective perception of a finished workout.
type Feedback string

// The accepted feedback values.
const (
	FeedbackLight Feedback = "light"
	FeedbackOK    Feedback = "ok"
	FeedbackHeavy Feedback = "heavy"
)

// Valid reports whether f is one of the accepted feedback values.
func (f Feedback) Valid() bool {
	switch f {
	case FeedbackLight, FeedbackOK, FeedbackHeavy:
		return true
	default:
		return false
	}
}

// ErrDuplicateSession is returned by Repository.Save when the session id was
// already recorded for the profile.
var ErrDuplicateSession = errors.New("completed workout: session already recorded")

// CompletedWorkout is one finished training session. SessionID is the client
// idempotency key and is never exposed over HTTP.
type CompletedWorkout struct {
	CompletedAt     time.Time `json:"completedAt"`
	ID              string    `json:"id"`
	WorkoutID       string    `json:"workoutId"`
	UserProfileID   string    `json:"userProfileId"`
	DurationSeconds int       `json:"durationSeconds"`
	Feedback        *Feedback `json:"feedback"`
	SessionID       *string   `json:"-"`
}

// ExecutedExercise is the snapshot of one exercise of an execution. A skipped
// exercise has no sets and no effort. Effort is the optional perceived effort
// of the exercise; PlannedSets is the number of sets planned when the session
// started (absent, or below 1, means unknown and is stored as NULL).
type ExecutedExercise struct {
	ID          string                  `json:"id"`
	ExerciseID  *string                 `json:"exerciseId"`
	Position    int                     `json:"position"`
	Name        string                  `json:"name"`
	MuscleGroup string                  `json:"muscleGroup"`
	Skipped     bool                    `json:"skipped"`
	Effort      *loadprogression.Effort `json:"effort"`
	PlannedSets *int                    `json:"plannedSets"`
	Sets        []SetLog                `json:"sets"`
}

// SetLog is one executed set, with what was planned when the session started.
type SetLog struct {
	ID            string   `json:"id"`
	SetNumber     int      `json:"setNumber"`
	PlannedReps   *int     `json:"plannedReps"`
	PlannedWeight *float64 `json:"plannedWeight"`
	Reps          int      `json:"reps"`
	Weight        *float64 `json:"weight"`
	ToFailure     bool     `json:"toFailure"`
	IsExtra       bool     `json:"isExtra"`
}

// Execution is a completed workout together with its exercises and sets.
type Execution struct {
	CompletedWorkout
	Exercises []ExecutedExercise `json:"exercises"`
}

// Stats summarises the history of a profile.
type Stats struct {
	TotalWorkoutsCompleted int `json:"totalWorkoutsCompleted"`
	WorkoutsThisWeek       int `json:"workoutsThisWeek"`
	TotalMinutesSpent      int `json:"totalMinutesSpent"`
}
