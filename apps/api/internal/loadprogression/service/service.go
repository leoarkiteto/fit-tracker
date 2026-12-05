// Package service holds the load-suggestion use cases. It depends only on the
// domain and its ports, so it can be unit tested without HTTP or a database.
package service

import (
	"context"
	"errors"
	"log"
	"time"

	"fittracker-api/internal/loadprogression"
	"fittracker-api/pkg/apperror"
)

// Service holds the load-suggestion use cases.
type Service struct {
	repo loadprogression.Repository
	now  func() time.Time
}

// New builds the load-suggestion service.
func New(repo loadprogression.Repository) *Service {
	return &Service{repo: repo, now: func() time.Time { return time.Now().UTC() }}
}

// fail logs an unexpected repository failure and returns the generic 500; an
// *apperror.Error coming from the repository is returned as is.
func fail(operation string, err error) error {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr
	}

	log.Printf("load suggestions: %s: %v", operation, err)

	return apperror.Internal()
}

// pendingSuggestion loads the suggestion a decision use case acts on: the Treino
// must exist for the profile (404), the suggestion must exist for that Treino
// (404) and be pending (409).
func (s *Service) pendingSuggestion(
	ctx context.Context,
	profileID, workoutID, id string,
) (*loadprogression.Suggestion, error) {
	exists, err := s.repo.WorkoutExists(ctx, profileID, workoutID)
	if err != nil {
		return nil, fail("checking workout "+workoutID, err)
	}
	if !exists {
		return nil, loadprogression.ErrWorkoutNotFound
	}

	suggestion, err := s.repo.Get(ctx, profileID, workoutID, id)
	if err != nil {
		return nil, fail("reading suggestion "+id, err)
	}
	if suggestion == nil {
		return nil, loadprogression.ErrSuggestionNotFound
	}
	if suggestion.State != loadprogression.StatePending {
		return nil, loadprogression.ErrNotPending
	}

	return suggestion, nil
}
