package service

import (
	"context"

	"fittracker-api/internal/loadprogression"
)

// Reject marks the suggestion rejected and changes nothing else. It returns the
// updated suggestion.
func (s *Service) Reject(ctx context.Context, profileID, workoutID, id string) (*loadprogression.Suggestion, error) {
	suggestion, err := s.pendingSuggestion(ctx, profileID, workoutID, id)
	if err != nil {
		return nil, err
	}

	at := s.now()
	if err := s.repo.Reject(ctx, suggestion, at); err != nil {
		return nil, fail("rejecting suggestion "+id, err)
	}

	suggestion.State = loadprogression.StateRejected
	suggestion.DecidedAt = &at

	return suggestion, nil
}
