// Package mock holds hand-written test doubles for the load-progression slice.
package mock

import (
	"context"
	"sort"
	"time"

	"fittracker-api/internal/loadprogression"
)

// SuggestionRepository is an in-memory loadprogression.Repository. Set any Err
// field to force that call to fail; the maps seed the data and the counters
// record what the service did.
type SuggestionRepository struct {
	WorkoutExistsErr error
	ListPendingErr   error
	GetErr           error
	AcceptErr        error
	RejectErr        error

	ListAcceptedErr    error
	ExerciseWeightsErr error
	LastExecutionsErr  error

	// Executions seeds the executed exercises of Treinos.
	Executions []Execution

	AcceptCalls int
	RejectCalls int

	// Workouts seeds the existing Treinos, keyed by WorkoutKey(profileID, workoutID).
	Workouts map[string]bool

	// Suggestions seeds the suggestions, keyed by suggestion id.
	Suggestions map[string]loadprogression.Suggestion

	// Weights is the planned weight of each exercise, keyed by exercise id. An
	// exercise absent from the map has no planned weight. A successful Accept
	// updates it.
	Weights map[string]float64

	// ExerciseWorkouts seeds the Treino each exercise belongs to, keyed by
	// exercise id, with WorkoutKey(profileID, workoutID) as the value.
	// ExerciseWeights only returns exercises of the requested Treino.
	ExerciseWorkouts map[string]string
}

// Execution is one exercise of a completed workout, as the repository sees it.
type Execution struct {
	ProfileID   string
	WorkoutID   string
	ExerciseID  string
	Skipped     bool
	CompletedAt time.Time
}

var _ loadprogression.Repository = (*SuggestionRepository)(nil)

// NewSuggestionRepository builds an empty in-memory repository.
func NewSuggestionRepository() *SuggestionRepository {
	return &SuggestionRepository{
		Workouts:    map[string]bool{},
		Suggestions: map[string]loadprogression.Suggestion{},
		Weights:     map[string]float64{},

		ExerciseWorkouts: map[string]string{},
	}
}

// WorkoutKey is the key of a Treino in Workouts.
func WorkoutKey(profileID, workoutID string) string {
	return profileID + "/" + workoutID
}

// WorkoutExists reports whether the Treino was seeded for the profile.
func (r *SuggestionRepository) WorkoutExists(_ context.Context, profileID, workoutID string) (bool, error) {
	if r.WorkoutExistsErr != nil {
		return false, r.WorkoutExistsErr
	}

	return r.Workouts[WorkoutKey(profileID, workoutID)], nil
}

// ListPending returns the pending suggestions of the Treino, oldest first, or
// nil when there are none, like the SQL implementation.
func (r *SuggestionRepository) ListPending(
	_ context.Context,
	profileID, workoutID string,
) ([]loadprogression.Suggestion, error) {
	if r.ListPendingErr != nil {
		return nil, r.ListPendingErr
	}

	var pending []loadprogression.Suggestion
	for _, s := range r.Suggestions {
		if s.ProfileID == profileID && s.WorkoutID == workoutID && s.State == loadprogression.StatePending {
			pending = append(pending, s)
		}
	}
	sort.Slice(pending, func(i, j int) bool { return pending[i].CreatedAt.Before(pending[j].CreatedAt) })

	return pending, nil
}

// ListAccepted returns the accepted suggestions of the Treino, oldest created
// first (then by id), or nil, like the SQL implementation.
func (r *SuggestionRepository) ListAccepted(
	_ context.Context,
	profileID, workoutID string,
) ([]loadprogression.Suggestion, error) {
	if r.ListAcceptedErr != nil {
		return nil, r.ListAcceptedErr
	}

	var accepted []loadprogression.Suggestion
	for _, s := range r.Suggestions {
		if s.ProfileID == profileID && s.WorkoutID == workoutID && s.State == loadprogression.StateAccepted {
			accepted = append(accepted, s)
		}
	}
	sort.Slice(accepted, func(i, j int) bool {
		if !accepted[i].CreatedAt.Equal(accepted[j].CreatedAt) {
			return accepted[i].CreatedAt.Before(accepted[j].CreatedAt)
		}
		return accepted[i].ID < accepted[j].ID
	})

	return accepted, nil
}

// ExerciseWeights returns the Weights of the exercises that ExerciseWorkouts
// places in the Treino of the profile, like the SQL implementation.
func (r *SuggestionRepository) ExerciseWeights(
	_ context.Context,
	profileID, workoutID string,
) (map[string]float64, error) {
	if r.ExerciseWeightsErr != nil {
		return nil, r.ExerciseWeightsErr
	}

	key := WorkoutKey(profileID, workoutID)
	weights := map[string]float64{}
	for id, weight := range r.Weights {
		if r.ExerciseWorkouts[id] == key {
			weights[id] = weight
		}
	}

	return weights, nil
}

// LastExecutions returns the latest instant of the non-skipped Executions of
// the Treino per exercise.
func (r *SuggestionRepository) LastExecutions(
	_ context.Context,
	profileID, workoutID string,
) (map[string]time.Time, error) {
	if r.LastExecutionsErr != nil {
		return nil, r.LastExecutionsErr
	}

	last := map[string]time.Time{}
	for _, e := range r.Executions {
		if e.ProfileID != profileID || e.WorkoutID != workoutID || e.Skipped {
			continue
		}
		if current, seen := last[e.ExerciseID]; !seen || e.CompletedAt.After(current) {
			last[e.ExerciseID] = e.CompletedAt
		}
	}

	return last, nil
}

// Get returns the suggestion when it belongs to the profile and Treino, or nil, nil.
func (r *SuggestionRepository) Get(
	_ context.Context,
	profileID, workoutID, id string,
) (*loadprogression.Suggestion, error) {
	if r.GetErr != nil {
		return nil, r.GetErr
	}

	stored, ok := r.Suggestions[id]
	if !ok || stored.ProfileID != profileID || stored.WorkoutID != workoutID {
		return nil, nil
	}

	return &stored, nil
}

// Accept marks the stored suggestion accepted and applies its suggested weight,
// with the same checks and order as the SQL implementation.
func (r *SuggestionRepository) Accept(_ context.Context, s *loadprogression.Suggestion, at time.Time) error {
	r.AcceptCalls++

	if r.AcceptErr != nil {
		return r.AcceptErr
	}

	stored, ok := r.Suggestions[s.ID]
	if !ok || stored.ProfileID != s.ProfileID || stored.WorkoutID != s.WorkoutID {
		return loadprogression.ErrSuggestionNotFound
	}
	if stored.State != loadprogression.StatePending {
		return loadprogression.ErrNotPending
	}
	if weight, has := r.Weights[stored.ExerciseID]; !has || weight != stored.PreviousWeight {
		return loadprogression.ErrStaleWeight
	}

	r.Weights[stored.ExerciseID] = stored.SuggestedWeight
	stored.State = loadprogression.StateAccepted
	stored.DecidedAt = &at
	r.Suggestions[s.ID] = stored

	return nil
}

// Reject marks the stored suggestion rejected.
func (r *SuggestionRepository) Reject(_ context.Context, s *loadprogression.Suggestion, at time.Time) error {
	r.RejectCalls++

	if r.RejectErr != nil {
		return r.RejectErr
	}

	stored, ok := r.Suggestions[s.ID]
	if !ok || stored.ProfileID != s.ProfileID || stored.WorkoutID != s.WorkoutID {
		return loadprogression.ErrSuggestionNotFound
	}
	if stored.State != loadprogression.StatePending {
		return loadprogression.ErrNotPending
	}

	stored.State = loadprogression.StateRejected
	stored.DecidedAt = &at
	r.Suggestions[s.ID] = stored

	return nil
}
