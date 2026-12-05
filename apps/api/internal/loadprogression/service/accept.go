package service

import (
	"context"

	"fittracker-api/internal/loadprogression"
)

// Accept sets the exercise's planned weight to the suggested weight and marks
// the suggestion accepted, atomically. It returns the updated suggestion.
func (s *Service) Accept(ctx context.Context, profileID, workoutID, id string) (*loadprogression.Suggestion, error) {
	suggestion, err := s.pendingSuggestion(ctx, profileID, workoutID, id)
	if err != nil {
		return nil, err
	}

	at := s.now()
	if err := s.repo.Accept(ctx, suggestion, at); err != nil {
		return nil, fail("accepting suggestion "+id, err)
	}

	suggestion.State = loadprogression.StateAccepted
	suggestion.DecidedAt = &at

	return suggestion, nil
}
