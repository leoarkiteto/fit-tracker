package service

import (
	"context"
	"sort"

	"fittracker-api/internal/loadprogression"
)

// ListApplied returns the accepted suggestions of a Treino still in effect: the
// most recent accepted suggestion of each exercise, kept only while the
// exercise's planned weight still equals the suggested weight and no execution
// with the exercise not skipped was completed after the suggestion was
// accepted. An empty slice when there are none; a Treino that does not belong
// to the profile is a 404.
func (s *Service) ListApplied(ctx context.Context, profileID, workoutID string) ([]loadprogression.Suggestion, error) {
	exists, err := s.repo.WorkoutExists(ctx, profileID, workoutID)
	if err != nil {
		return nil, fail("checking workout "+workoutID, err)
	}
	if !exists {
		return nil, loadprogression.ErrWorkoutNotFound
	}

	accepted, err := s.repo.ListAccepted(ctx, profileID, workoutID)
	if err != nil {
		return nil, fail("listing accepted for workout "+workoutID, err)
	}

	latest := map[string]loadprogression.Suggestion{}
	for _, candidate := range accepted {
		if candidate.State != loadprogression.StateAccepted || candidate.DecidedAt == nil {
			continue
		}
		current, seen := latest[candidate.ExerciseID]
		if !seen || candidate.DecidedAt.After(*current.DecidedAt) {
			latest[candidate.ExerciseID] = candidate
		}
	}

	applied := []loadprogression.Suggestion{}
	if len(latest) == 0 {
		return applied, nil
	}

	weights, err := s.repo.ExerciseWeights(ctx, profileID, workoutID)
	if err != nil {
		return nil, fail("reading exercise weights of workout "+workoutID, err)
	}
	executions, err := s.repo.LastExecutions(ctx, profileID, workoutID)
	if err != nil {
		return nil, fail("reading executions of workout "+workoutID, err)
	}

	for exerciseID, suggestion := range latest {
		weight, has := weights[exerciseID]
		if !has || weight != suggestion.SuggestedWeight {
			continue
		}
		if last, executed := executions[exerciseID]; executed && last.After(*suggestion.DecidedAt) {
			continue
		}
		applied = append(applied, suggestion)
	}

	sort.Slice(applied, func(i, j int) bool {
		if !applied[i].DecidedAt.Equal(*applied[j].DecidedAt) {
			return applied[i].DecidedAt.Before(*applied[j].DecidedAt)
		}

		return applied[i].ID < applied[j].ID
	})

	return applied, nil
}
