package service

import (
	"context"

	"fittracker-api/internal/loadprogression"
)

// GetPending returns the pending suggestions of a Treino of the profile, an
// empty slice when there are none. A Treino that does not belong to the profile
// is a 404.
func (s *Service) GetPending(ctx context.Context, profileID, workoutID string) ([]loadprogression.Suggestion, error) {
	exists, err := s.repo.WorkoutExists(ctx, profileID, workoutID)
	if err != nil {
		return nil, fail("checking workout "+workoutID, err)
	}
	if !exists {
		return nil, loadprogression.ErrWorkoutNotFound
	}

	pending, err := s.repo.ListPending(ctx, profileID, workoutID)
	if err != nil {
		return nil, fail("listing pending for workout "+workoutID, err)
	}
	if pending == nil {
		pending = []loadprogression.Suggestion{}
	}

	return pending, nil
}
