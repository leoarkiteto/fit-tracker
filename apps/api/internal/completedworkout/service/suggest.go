package service

import (
	"context"

	"github.com/google/uuid"

	"fittracker-api/internal/completedworkout"
	"fittracker-api/internal/loadprogression"
)

// suggestionsFor decides the load suggestions an execution produces. Only
// executed (not skipped) exercises with an effort and an exercise id that is
// still part of the Treino are considered, and only when the planned weight the
// session started with is still the Treino's current one (FR-8). Keep decisions
// produce nothing.
func (s *Service) suggestionsFor(
	ctx context.Context,
	entry *completedworkout.CompletedWorkout,
	exercises []completedworkout.ExecutedExercise,
) ([]loadprogression.Suggestion, error) {
	var candidates []completedworkout.ExecutedExercise
	for _, exercise := range exercises {
		if !exercise.Skipped && exercise.ExerciseID != nil && exercise.Effort != nil {
			candidates = append(candidates, exercise)
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}

	current, err := s.repo.CurrentPlannedWeights(ctx, entry.UserProfileID, entry.WorkoutID)
	if err != nil {
		return nil, err
	}

	var suggestions []loadprogression.Suggestion
	for _, exercise := range candidates {
		currentWeight, present := current[*exercise.ExerciseID]
		if !present || currentWeight == nil {
			continue
		}

		outcome := outcomeOf(exercise)
		plannedWeight, ok := outcome.PlannedWeight()
		if !ok || plannedWeight != *currentWeight {
			continue
		}

		previous, err := s.repo.PreviousOutcome(
			ctx, entry.UserProfileID, entry.WorkoutID, *exercise.ExerciseID, entry.CompletedAt,
		)
		if err != nil {
			return nil, err
		}

		decision, ok := loadprogression.Decide(outcome, previous)
		if !ok {
			continue
		}

		suggestions = append(suggestions, loadprogression.Suggestion{
			ID:                 uuid.New().String(),
			ProfileID:          entry.UserProfileID,
			WorkoutID:          entry.WorkoutID,
			ExerciseID:         *exercise.ExerciseID,
			CompletedWorkoutID: entry.ID,
			Direction:          decision.Direction,
			Reason:             decision.Reason,
			PreviousWeight:     decision.PreviousWeight,
			SuggestedWeight:    decision.SuggestedWeight,
			PlannedSets:        decision.PlannedSets,
			PlannedReps:        decision.PlannedReps,
			State:              loadprogression.StatePending,
			CreatedAt:          entry.CompletedAt.UTC(),
		})
	}

	return suggestions, nil
}

// outcomeOf views an executed exercise the way the progression rule sees it.
func outcomeOf(exercise completedworkout.ExecutedExercise) loadprogression.Outcome {
	sets := make([]loadprogression.SetResult, len(exercise.Sets))
	for i, set := range exercise.Sets {
		sets[i] = loadprogression.SetResult{
			PlannedReps:   set.PlannedReps,
			PlannedWeight: set.PlannedWeight,
			Reps:          set.Reps,
			Weight:        set.Weight,
			IsExtra:       set.IsExtra,
		}
	}

	return loadprogression.Outcome{
		Effort:      exercise.Effort,
		MuscleGroup: exercise.MuscleGroup,
		PlannedSets: exercise.PlannedSets,
		Sets:        sets,
	}
}
