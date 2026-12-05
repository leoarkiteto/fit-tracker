package service

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/google/uuid"

	"fittracker-api/internal/completedworkout"
	"fittracker-api/pkg/apperror"
)

// CompleteInput is the request to record a finished workout. SessionID,
// Feedback and Exercises are optional; a bare workout id and duration is still
// accepted.
type CompleteInput struct {
	WorkoutID       string
	DurationSeconds int
	SessionID       *string
	Feedback        *string
	Exercises       []completedworkout.ExecutedExercise
}

// Complete records a finished workout with its exercises and sets. When the
// session id was already recorded for the profile it returns the stored entry
// with created = false instead of storing a duplicate.
func (s *Service) Complete(
	ctx context.Context,
	profileID string,
	in CompleteInput,
) (entry *completedworkout.CompletedWorkout, created bool, err error) {
	feedback, err := validateComplete(in)
	if err != nil {
		return nil, false, err
	}

	sessionID := normalizeSessionID(in.SessionID)

	if sessionID != nil {
		existing, err := s.repo.GetBySessionID(ctx, profileID, *sessionID)
		if err != nil {
			log.Printf("completed workouts: looking up session for profile %s: %v", profileID, err)
			return nil, false, apperror.Internal()
		}
		if existing != nil {
			return existing, false, nil
		}
	}

	entry = &completedworkout.CompletedWorkout{
		ID:              uuid.New().String(),
		WorkoutID:       in.WorkoutID,
		UserProfileID:   profileID,
		CompletedAt:     time.Now().UTC(),
		DurationSeconds: in.DurationSeconds,
		Feedback:        feedback,
		SessionID:       sessionID,
	}
	exercises := withIDs(in.Exercises)

	suggestions, err := s.suggestionsFor(ctx, entry, exercises)
	if err != nil {
		log.Printf("completed workouts: deciding load suggestions for profile %s: %v", profileID, err)
		return nil, false, apperror.Internal()
	}

	err = s.repo.Save(ctx, entry, exercises, suggestions)
	if err == nil {
		return entry, true, nil
	}

	if errors.Is(err, completedworkout.ErrDuplicateSession) && sessionID != nil {
		// Another request recorded the same session between the check and the
		// insert: replay the stored one.
		existing, lookupErr := s.repo.GetBySessionID(ctx, profileID, *sessionID)
		if lookupErr == nil && existing != nil {
			return existing, false, nil
		}
		if lookupErr != nil {
			err = lookupErr
		}
	}

	log.Printf("completed workouts: recording for profile %s: %v", profileID, err)
	return nil, false, apperror.Internal()
}

// normalizeSessionID treats an empty session id as absent, so it never takes
// part in the idempotency index.
func normalizeSessionID(sessionID *string) *string {
	if sessionID == nil || *sessionID == "" {
		return nil
	}

	id := *sessionID
	return &id
}

// validateComplete checks the request and returns the parsed feedback.
func validateComplete(in CompleteInput) (*completedworkout.Feedback, error) {
	if in.WorkoutID == "" {
		return nil, apperror.BadRequest("workoutId is required")
	}
	if in.DurationSeconds < 0 {
		return nil, apperror.BadRequest("durationSeconds must not be negative")
	}

	var feedback *completedworkout.Feedback
	if in.Feedback != nil {
		f := completedworkout.Feedback(*in.Feedback)
		if !f.Valid() {
			return nil, apperror.BadRequest("feedback must be one of: light, ok, heavy")
		}
		feedback = &f
	}

	for _, exercise := range in.Exercises {
		if err := validateExercise(exercise); err != nil {
			return nil, err
		}
	}

	return feedback, nil
}

func validateExercise(exercise completedworkout.ExecutedExercise) error {
	if exercise.Name == "" {
		return apperror.BadRequest("exercise name is required")
	}
	if exercise.Skipped && len(exercise.Sets) > 0 {
		return apperror.BadRequest("a skipped exercise must not have sets")
	}
	if !exercise.Skipped && len(exercise.Sets) == 0 {
		return apperror.BadRequest("an exercise that was not skipped needs at least one set")
	}
	if err := validateEffort(exercise); err != nil {
		return err
	}

	seen := make(map[int]bool, len(exercise.Sets))
	for _, set := range exercise.Sets {
		if set.SetNumber < 1 {
			return apperror.BadRequest("setNumber must be at least 1")
		}
		if seen[set.SetNumber] {
			return apperror.BadRequest("setNumber must be unique within an exercise")
		}
		seen[set.SetNumber] = true

		if set.Reps < 0 {
			return apperror.BadRequest("reps must not be negative")
		}
		if set.Weight != nil && *set.Weight < 0 {
			return apperror.BadRequest("weight must not be negative")
		}
		if set.PlannedReps != nil && *set.PlannedReps < 0 {
			return apperror.BadRequest("plannedReps must not be negative")
		}
		if set.PlannedWeight != nil && *set.PlannedWeight < 0 {
			return apperror.BadRequest("plannedWeight must not be negative")
		}
	}

	return nil
}

// validateEffort checks the optional effort of an exercise: it must be a known
// value, the exercise must not be skipped and at least one non-extra set must
// have a planned weight above zero (an exercise without load has no
// progression; a planned weight of 0 counts as no load, as in the app).
func validateEffort(exercise completedworkout.ExecutedExercise) error {
	if exercise.Effort == nil {
		return nil
	}
	if !exercise.Effort.Valid() {
		return apperror.BadRequest("effort must be one of: easy, moderate, hard")
	}
	if exercise.Skipped {
		return apperror.BadRequest("a skipped exercise must not have an effort")
	}

	for _, set := range exercise.Sets {
		if !set.IsExtra && set.PlannedWeight != nil && *set.PlannedWeight > 0 {
			return nil
		}
	}

	return apperror.BadRequest("effort needs an exercise with a planned weight")
}

// withIDs copies the exercises, generating every id and setting each position
// to its index. A plannedSets below 1 is treated as absent. The input is left
// untouched.
func withIDs(in []completedworkout.ExecutedExercise) []completedworkout.ExecutedExercise {
	out := make([]completedworkout.ExecutedExercise, len(in))
	for i, exercise := range in {
		exercise.ID = uuid.New().String()
		exercise.Position = i
		if exercise.PlannedSets != nil {
			if *exercise.PlannedSets < 1 {
				exercise.PlannedSets = nil
			} else {
				planned := *exercise.PlannedSets
				exercise.PlannedSets = &planned
			}
		}
		if exercise.Effort != nil {
			effort := *exercise.Effort
			exercise.Effort = &effort
		}

		sets := make([]completedworkout.SetLog, len(exercise.Sets))
		for j, set := range exercise.Sets {
			set.ID = uuid.New().String()
			sets[j] = set
		}
		exercise.Sets = sets

		out[i] = exercise
	}

	return out
}
