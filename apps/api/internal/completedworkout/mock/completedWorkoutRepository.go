// Package mock holds hand-written test doubles for the completed-workout slice.
package mock

import (
	"context"
	"time"

	"fittracker-api/internal/completedworkout"
	"fittracker-api/internal/loadprogression"
)

// CompletedWorkoutRepository is an in-memory completedworkout.Repository. Set
// any Err field to force that call to fail; the maps seed the queries and the
// remaining fields record what the service did.
type CompletedWorkoutRepository struct {
	GetByProfileErr         error
	SaveErr                 error
	GetBySessionIDErr       error
	GetByIDErr              error
	CountByProfileErr       error
	CountByProfileSinceErr  error
	SumDurationByProfileErr error
	CurrentWeightsErr       error
	PreviousOutcomeErr      error

	SaveCalls           int
	GetBySessionIDCalls int
	Saved               *completedworkout.CompletedWorkout
	SavedExercises      []completedworkout.ExecutedExercise
	SavedSuggestions    []loadprogression.Suggestion
	RequestedSince      time.Time

	// CurrentWeightsCalls and PreviousOutcomeCalls count the generation reads;
	// PreviousBefore records the last `before` PreviousOutcome received.
	CurrentWeightsCalls  int
	PreviousOutcomeCalls int
	PreviousBefore       time.Time

	// Weights seeds CurrentPlannedWeights, keyed by WorkoutKey(profileID,
	// workoutID) and then by exercise id. A Treino that is absent yields an
	// empty map.
	Weights map[string]map[string]*float64

	// Previous seeds PreviousOutcome, keyed by OutcomeKey(profileID, workoutID,
	// exerciseID).
	Previous map[string]*loadprogression.Outcome

	// History seeds GetByProfile; Totals, ThisWeek and Seconds seed the three
	// statistics queries.
	History  map[string][]completedworkout.CompletedWorkout
	Totals   map[string]int
	ThisWeek map[string]int
	Seconds  map[string]int

	// Sessions seeds GetBySessionID, keyed by SessionKey(profileID, sessionID).
	// A successful Save adds its entry, and Save returns ErrDuplicateSession
	// for a session already in the map.
	Sessions map[string]completedworkout.CompletedWorkout

	// Executions seeds GetByID, keyed by execution id. A successful Save adds
	// its execution.
	Executions map[string]completedworkout.Execution

	// ConcurrentSession simulates another request winning the race for a
	// session: Save stores it in Sessions and returns ErrDuplicateSession.
	ConcurrentSession *completedworkout.CompletedWorkout
}

var _ completedworkout.Repository = (*CompletedWorkoutRepository)(nil)

// NewCompletedWorkoutRepository builds an empty in-memory repository.
func NewCompletedWorkoutRepository() *CompletedWorkoutRepository {
	return &CompletedWorkoutRepository{
		History:  map[string][]completedworkout.CompletedWorkout{},
		Totals:   map[string]int{},
		ThisWeek: map[string]int{},
		Seconds:  map[string]int{},

		Sessions:   map[string]completedworkout.CompletedWorkout{},
		Executions: map[string]completedworkout.Execution{},

		Weights:  map[string]map[string]*float64{},
		Previous: map[string]*loadprogression.Outcome{},
	}
}

// SessionKey is the key of a session in Sessions.
func SessionKey(profileID, sessionID string) string {
	return profileID + "/" + sessionID
}

// WorkoutKey is the key of a Treino in Weights.
func WorkoutKey(profileID, workoutID string) string {
	return profileID + "/" + workoutID
}

// OutcomeKey is the key of an exercise in Previous.
func OutcomeKey(profileID, workoutID, exerciseID string) string {
	return profileID + "/" + workoutID + "/" + exerciseID
}

// CurrentPlannedWeights returns a copy of the seeded weights of the Treino, or
// an empty map when none were seeded.
func (r *CompletedWorkoutRepository) CurrentPlannedWeights(
	_ context.Context,
	profileID, workoutID string,
) (map[string]*float64, error) {
	r.CurrentWeightsCalls++

	if r.CurrentWeightsErr != nil {
		return nil, r.CurrentWeightsErr
	}

	out := map[string]*float64{}
	for id, weight := range r.Weights[WorkoutKey(profileID, workoutID)] {
		out[id] = weight
	}

	return out, nil
}

// PreviousOutcome returns the seeded outcome of the exercise, or nil, nil.
func (r *CompletedWorkoutRepository) PreviousOutcome(
	_ context.Context,
	profileID, workoutID, exerciseID string,
	before time.Time,
) (*loadprogression.Outcome, error) {
	r.PreviousOutcomeCalls++
	r.PreviousBefore = before

	if r.PreviousOutcomeErr != nil {
		return nil, r.PreviousOutcomeErr
	}

	return r.Previous[OutcomeKey(profileID, workoutID, exerciseID)], nil
}

// GetByProfile returns the seeded history, or nil when none was seeded — the
// same shape the SQL implementation returns for an empty table.
func (r *CompletedWorkoutRepository) GetByProfile(
	_ context.Context,
	profileID string,
) ([]completedworkout.CompletedWorkout, error) {
	if r.GetByProfileErr != nil {
		return nil, r.GetByProfileErr
	}

	stored, ok := r.History[profileID]
	if !ok {
		return nil, nil
	}

	out := make([]completedworkout.CompletedWorkout, len(stored))
	copy(out, stored)

	return out, nil
}

// Save records the completed workout and its exercises. It returns
// ErrDuplicateSession when the session is already recorded for the profile.
func (r *CompletedWorkoutRepository) Save(
	_ context.Context,
	c *completedworkout.CompletedWorkout,
	exercises []completedworkout.ExecutedExercise,
	suggestions []loadprogression.Suggestion,
) error {
	r.SaveCalls++

	if r.SaveErr != nil {
		return r.SaveErr
	}

	if r.ConcurrentSession != nil && c.SessionID != nil {
		r.Sessions[SessionKey(c.UserProfileID, *c.SessionID)] = *r.ConcurrentSession
		return completedworkout.ErrDuplicateSession
	}

	if c.SessionID != nil {
		key := SessionKey(c.UserProfileID, *c.SessionID)
		if _, taken := r.Sessions[key]; taken {
			return completedworkout.ErrDuplicateSession
		}
		r.Sessions[key] = *c
	}

	stored := *c
	r.Saved = &stored
	r.SavedExercises = copyExercises(exercises)
	r.SavedSuggestions = append([]loadprogression.Suggestion(nil), suggestions...)
	r.Executions[c.ID] = completedworkout.Execution{
		CompletedWorkout: stored,
		Exercises:        copyExercises(exercises),
	}

	return nil
}

// GetBySessionID returns the recorded entry of a session, or nil, nil.
func (r *CompletedWorkoutRepository) GetBySessionID(
	_ context.Context,
	profileID, sessionID string,
) (*completedworkout.CompletedWorkout, error) {
	r.GetBySessionIDCalls++

	if r.GetBySessionIDErr != nil {
		return nil, r.GetBySessionIDErr
	}

	stored, ok := r.Sessions[SessionKey(profileID, sessionID)]
	if !ok {
		return nil, nil
	}

	return &stored, nil
}

// GetByID returns the seeded or saved execution when it belongs to the
// profile, or nil, nil.
func (r *CompletedWorkoutRepository) GetByID(
	_ context.Context,
	profileID, id string,
) (*completedworkout.Execution, error) {
	if r.GetByIDErr != nil {
		return nil, r.GetByIDErr
	}

	stored, ok := r.Executions[id]
	if !ok || stored.UserProfileID != profileID {
		return nil, nil
	}

	out := stored
	out.Exercises = copyExercises(stored.Exercises)

	return &out, nil
}

// copyExercises deep-copies exercises and their sets, keeping a nil slice nil.
func copyExercises(in []completedworkout.ExecutedExercise) []completedworkout.ExecutedExercise {
	if in == nil {
		return nil
	}

	out := make([]completedworkout.ExecutedExercise, len(in))
	for i, exercise := range in {
		if exercise.Sets != nil {
			exercise.Sets = append([]completedworkout.SetLog(nil), exercise.Sets...)
			if exercise.Sets == nil {
				exercise.Sets = []completedworkout.SetLog{}
			}
		}
		out[i] = exercise
	}

	return out
}

// CountByProfile returns the seeded total.
func (r *CompletedWorkoutRepository) CountByProfile(_ context.Context, profileID string) (int, error) {
	if r.CountByProfileErr != nil {
		return 0, r.CountByProfileErr
	}

	return r.Totals[profileID], nil
}

// CountByProfileSince returns the seeded weekly count.
func (r *CompletedWorkoutRepository) CountByProfileSince(
	_ context.Context,
	profileID string,
	since time.Time,
) (int, error) {
	if r.CountByProfileSinceErr != nil {
		return 0, r.CountByProfileSinceErr
	}

	r.RequestedSince = since

	return r.ThisWeek[profileID], nil
}

// SumDurationByProfile returns the seeded number of seconds.
func (r *CompletedWorkoutRepository) SumDurationByProfile(_ context.Context, profileID string) (int, error) {
	if r.SumDurationByProfileErr != nil {
		return 0, r.SumDurationByProfileErr
	}

	return r.Seconds[profileID], nil
}
