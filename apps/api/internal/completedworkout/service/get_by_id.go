package service

import (
	"context"
	"log"

	"fittracker-api/internal/completedworkout"
	"fittracker-api/pkg/apperror"
)

// GetByID returns one execution of the profile with its exercises and sets. An
// unknown id, or one that belongs to another profile, is a 404.
func (s *Service) GetByID(ctx context.Context, profileID, id string) (*completedworkout.Execution, error) {
	execution, err := s.repo.GetByID(ctx, profileID, id)
	if err != nil {
		log.Printf("completed workouts: reading %s for profile %s: %v", id, profileID, err)
		return nil, apperror.Internal()
	}
	if execution == nil {
		return nil, apperror.NotFound("Completed workout not found")
	}

	// The response always carries arrays, never null.
	if execution.Exercises == nil {
		execution.Exercises = []completedworkout.ExecutedExercise{}
	}
	for i := range execution.Exercises {
		if execution.Exercises[i].Sets == nil {
			execution.Exercises[i].Sets = []completedworkout.SetLog{}
		}
	}

	return execution, nil
}
