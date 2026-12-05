package service

import (
	"context"
	"errors"
	"log"

	"github.com/google/uuid"

	"fittracker-api/internal/workout"
	"fittracker-api/pkg/apperror"
)

// Update replaces a workout and reconciles its exercises. A submitted exercise
// whose id belongs to the workout keeps it; any other (empty or unknown id)
// gets a new one. The pending load suggestion of every exercise that was
// removed, or whose weight, sets or reps changed, is discarded; name, notes
// and rest changes leave it pending. The response echoes the submitted body.
func (s *Service) Update(ctx context.Context, id, profileID string, w *workout.Workout) error {
	existing, err := s.GetByID(ctx, id, profileID)
	if err != nil {
		return err
	}

	stored := make(map[string]workout.Exercise, len(existing.Exercises))
	for _, ex := range existing.Exercises {
		stored[ex.ID] = ex
	}

	w.ID = id
	kept := make(map[string]bool, len(w.Exercises))
	var discard []string
	for i := range w.Exercises {
		ex := &w.Exercises[i]

		before, owned := stored[ex.ID]
		if !owned || kept[ex.ID] {
			ex.ID = uuid.New().String()
			continue
		}

		kept[ex.ID] = true
		if exerciseLoadChanged(before, *ex) {
			discard = append(discard, ex.ID)
		}
	}
	for _, ex := range existing.Exercises {
		if !kept[ex.ID] {
			discard = append(discard, ex.ID)
		}
	}

	if err := s.repo.Update(ctx, id, profileID, w, discard); err != nil {
		if errors.Is(err, workout.ErrWorkoutNotFound) {
			return workout.ErrWorkoutNotFound
		}
		log.Printf("workouts: updating %s: %v", id, err)
		return apperror.Internal()
	}

	return nil
}

// exerciseLoadChanged reports whether the prescribed load (weight, sets or
// reps) differs. Weights compare by value; nil against non-nil is a change.
func exerciseLoadChanged(before, after workout.Exercise) bool {
	if before.Sets != after.Sets || before.Reps != after.Reps {
		return true
	}
	if (before.Weight == nil) != (after.Weight == nil) {
		return true
	}

	return before.Weight != nil && *before.Weight != *after.Weight
}
