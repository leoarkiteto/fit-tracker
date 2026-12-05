package service

import (
	"context"
	"log"

	"fittracker-api/internal/profile"
	"fittracker-api/pkg/apperror"
)

// ListOwn returns the caller's own profile as a one-element list. It returns
// an empty (non-nil) list when profileID is empty or the profile does not exist.
func (s *Service) ListOwn(ctx context.Context, profileID string) ([]profile.Profile, error) {
	if profileID == "" {
		return []profile.Profile{}, nil
	}

	found, ok, err := s.repo.GetByID(ctx, profileID)
	if err != nil {
		log.Printf("profiles: listing own %s: %v", profileID, err)
		return nil, apperror.Internal()
	}
	if !ok {
		return []profile.Profile{}, nil
	}

	return []profile.Profile{*found}, nil
}
