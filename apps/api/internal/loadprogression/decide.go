package loadprogression

import "math"

// Decide applies the load-progression rule to one executed exercise. previous is
// the most recent earlier outcome of the same exercise that has an effort (nil
// when none); for the moderate rule it only counts when its planned weight
// equals current's. ok is false when the decision is keep.
//
// When the planned sets or reps cannot be read from the outcome they are
// reported as 0 in the Decision.
func Decide(current Outcome, previous *Outcome) (Decision, bool) {
	if current.Effort == nil {
		return Decision{}, false
	}
	step, ok := StepFor(current.MuscleGroup)
	if !ok {
		return Decision{}, false
	}
	weight, ok := current.PlannedWeight()
	if !ok {
		return Decision{}, false
	}

	metAll := current.MetAll()
	var direction Direction
	var reason Reason
	switch *current.Effort {
	case EffortEasy:
		if metAll {
			direction, reason = DirectionUp, ReasonEasyMet
		}
	case EffortModerate:
		if metAll && moderateMetAt(previous, weight) {
			direction, reason = DirectionUp, ReasonModerateMetTwice
		}
	case EffortHard:
		if !metAll {
			direction, reason = DirectionDown, ReasonHardNotMet
		}
	}
	if direction == "" {
		return Decision{}, false
	}

	suggested := weight + step
	if direction == DirectionDown {
		suggested = weight - step
	}
	suggested = round2(suggested)
	if suggested <= 0 {
		return Decision{}, false
	}

	decision := Decision{
		Direction:       direction,
		Reason:          reason,
		PreviousWeight:  weight,
		SuggestedWeight: suggested,
	}
	if current.PlannedSets != nil {
		decision.PlannedSets = *current.PlannedSets
	}
	if reps, ok := current.PlannedReps(); ok {
		decision.PlannedReps = reps
	}
	return decision, true
}

// moderateMetAt reports whether previous was a moderate execution that met all
// planned sets at the given planned weight.
func moderateMetAt(previous *Outcome, weight float64) bool {
	if previous == nil || previous.Effort == nil || *previous.Effort != EffortModerate {
		return false
	}
	prevWeight, ok := previous.PlannedWeight()
	return ok && prevWeight == weight && previous.MetAll()
}

// round2 rounds to two decimals so that sums such as 10.1 + 2.5 stay exact.
func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
