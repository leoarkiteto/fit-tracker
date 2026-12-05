// Package loadprogression owns the load-progression domain: the vocabulary, the
// Passo de carga table, the pure decision rule and the Sugestão de carga.
package loadprogression

import "time"

// Effort is the user's perceived effort of an executed exercise.
type Effort string

// The accepted effort values.
const (
	EffortEasy     Effort = "easy"
	EffortModerate Effort = "moderate"
	EffortHard     Effort = "hard"
)

// Valid reports whether e is one of the accepted effort values.
func (e Effort) Valid() bool {
	switch e {
	case EffortEasy, EffortModerate, EffortHard:
		return true
	default:
		return false
	}
}

// Direction is the direction of a load suggestion. Keep never creates one.
type Direction string

// The suggestion directions.
const (
	DirectionUp   Direction = "up"
	DirectionDown Direction = "down"
)

// State is the lifecycle state of a load suggestion.
type State string

// The suggestion states.
const (
	StatePending   State = "pending"
	StateAccepted  State = "accepted"
	StateRejected  State = "rejected"
	StateDiscarded State = "discarded"
)

// Reason is the code explaining why a suggestion was made (effort + met-all).
type Reason string

// The suggestion reason codes.
const (
	ReasonEasyMet          Reason = "easy_met"
	ReasonModerateMetTwice Reason = "moderate_met_twice"
	ReasonHardNotMet       Reason = "hard_not_met"
)

// smallStep and largeStep are the Passo de carga, in kilograms.
const (
	smallStep = 2.5
	largeStep = 5.0
)

// StepFor returns the Passo de carga of a muscle group. ok is false for cardio
// and for any unknown group, which never get suggestions.
func StepFor(muscleGroup string) (step float64, ok bool) {
	switch muscleGroup {
	case "chest", "back", "shoulders", "biceps", "triceps", "abs":
		return smallStep, true
	case "legs", "glutes":
		return largeStep, true
	default:
		return 0, false
	}
}

// SetResult is one executed set, with what was planned when the session started.
type SetResult struct {
	PlannedReps   *int
	PlannedWeight *float64
	Reps          int
	Weight        *float64
	IsExtra       bool
}

// Outcome is one executed (not skipped) exercise as the rule sees it.
type Outcome struct {
	Effort      *Effort
	MuscleGroup string
	PlannedSets *int
	Sets        []SetResult
}

// PlannedWeight is the planned weight shared by the non-extra sets; ok is false
// when there is none, it is nil, or the sets disagree.
func (o Outcome) PlannedWeight() (float64, bool) {
	var weight float64
	found := false
	for _, s := range o.Sets {
		if s.IsExtra {
			continue
		}
		if s.PlannedWeight == nil {
			return 0, false
		}
		if found && *s.PlannedWeight != weight {
			return 0, false
		}
		weight = *s.PlannedWeight
		found = true
	}
	return weight, found
}

// PlannedReps is the planned reps of the first non-extra set; ok is false when
// absent.
func (o Outcome) PlannedReps() (int, bool) {
	for _, s := range o.Sets {
		if s.IsExtra {
			continue
		}
		if s.PlannedReps == nil {
			return 0, false
		}
		return *s.PlannedReps, true
	}
	return 0, false
}

// MetAll reports whether every planned set was executed and met: PlannedSets is
// set, there are at least *PlannedSets non-extra sets, and every non-extra set
// has Reps >= PlannedReps and Weight >= PlannedWeight (all non-nil). Extra sets
// never change the result.
func (o Outcome) MetAll() bool {
	if o.PlannedSets == nil || *o.PlannedSets < 1 {
		return false
	}
	count := 0
	for _, s := range o.Sets {
		if s.IsExtra {
			continue
		}
		if s.PlannedReps == nil || s.PlannedWeight == nil || s.Weight == nil {
			return false
		}
		if s.Reps < *s.PlannedReps || *s.Weight < *s.PlannedWeight {
			return false
		}
		count++
	}
	return count >= *o.PlannedSets
}

// Decision is the outcome of the rule when it is not "keep".
type Decision struct {
	Direction       Direction
	Reason          Reason
	PreviousWeight  float64
	SuggestedWeight float64
	PlannedSets     int
	PlannedReps     int
}

// Suggestion is a Sugestão de carga: a proposed weight change for one exercise
// of a Treino, produced from an Execução.
type Suggestion struct {
	ID                 string     `json:"id"`
	ProfileID          string     `json:"-"`
	WorkoutID          string     `json:"workoutId"`
	ExerciseID         string     `json:"exerciseId"`
	CompletedWorkoutID string     `json:"completedWorkoutId"`
	Direction          Direction  `json:"direction"`
	Reason             Reason     `json:"reason"`
	PreviousWeight     float64    `json:"previousWeight"`
	SuggestedWeight    float64    `json:"suggestedWeight"`
	PlannedSets        int        `json:"plannedSets"`
	PlannedReps        int        `json:"plannedReps"`
	State              State      `json:"state"`
	CreatedAt          time.Time  `json:"createdAt"`
	DecidedAt          *time.Time `json:"decidedAt"`
}
