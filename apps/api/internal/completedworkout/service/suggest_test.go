package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"fittracker-api/internal/completedworkout"
	"fittracker-api/internal/completedworkout/mock"
	"fittracker-api/internal/loadprogression"
)

// plannedSet builds a non-extra set planned and executed at 12 reps and the
// given weight.
func plannedSet(number int, weight float64) completedworkout.SetLog {
	return completedworkout.SetLog{
		SetNumber:     number,
		PlannedReps:   ptr(12),
		PlannedWeight: ptr(weight),
		Reps:          12,
		Weight:        ptr(weight),
	}
}

// supino is Supino Reto planned 3x12 at the given weight and executed as
// planned, with the given effort.
func supino(weight float64, effort loadprogression.Effort) completedworkout.ExecutedExercise {
	return completedworkout.ExecutedExercise{
		ExerciseID:  ptr("e1"),
		Name:        "Supino reto",
		MuscleGroup: "chest",
		Effort:      &effort,
		PlannedSets: ptr(3),
		Sets:        []completedworkout.SetLog{plannedSet(1, weight), plannedSet(2, weight), plannedSet(3, weight)},
	}
}

// repoWithWeight seeds the Treino workout-1 with exercise e1 at the weight.
func repoWithWeight(weight float64) *mock.CompletedWorkoutRepository {
	repo := mock.NewCompletedWorkoutRepository()
	repo.Weights[mock.WorkoutKey(testProfileID, "workout-1")] = map[string]*float64{"e1": ptr(weight)}

	return repo
}

func completeInput(sessionID string, exercises ...completedworkout.ExecutedExercise) CompleteInput {
	return CompleteInput{
		WorkoutID: "workout-1",
		SessionID: ptr(sessionID),
		Exercises: exercises,
	}
}

func TestComplete_EffortValidation(t *testing.T) {
	skipped := supino(10, loadprogression.EffortEasy)
	skipped.Skipped = true
	skipped.Sets = nil

	noPlannedWeight := supino(10, loadprogression.EffortEasy)
	for i := range noPlannedWeight.Sets {
		noPlannedWeight.Sets[i].PlannedWeight = nil
	}

	onlyExtraHasPlan := supino(10, loadprogression.EffortEasy)
	for i := range onlyExtraHasPlan.Sets {
		onlyExtraHasPlan.Sets[i].PlannedWeight = nil
	}
	onlyExtraHasPlan.Sets[2].PlannedWeight = ptr(10.0)
	onlyExtraHasPlan.Sets[2].IsExtra = true

	zeroPlannedWeight := supino(10, loadprogression.EffortEasy)
	for i := range zeroPlannedWeight.Sets {
		zeroPlannedWeight.Sets[i].PlannedWeight = ptr(0.0)
	}

	tests := []struct {
		name     string
		exercise completedworkout.ExecutedExercise
	}{
		{name: "unknown effort", exercise: supino(10, "great")},
		{name: "empty effort", exercise: supino(10, "")},
		{name: "effort on a skipped exercise", exercise: skipped},
		{name: "effort without planned weight", exercise: noPlannedWeight},
		{name: "planned weight only on an extra set", exercise: onlyExtraHasPlan},
		{name: "planned weight of zero counts as no load", exercise: zeroPlannedWeight},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := repoWithWeight(10)
			svc := newTestService(t, repo)

			_, created, err := svc.Complete(context.Background(), testProfileID, completeInput("session-1", tt.exercise))

			requireStatus(t, err, http.StatusBadRequest)
			if created || repo.SaveCalls != 0 {
				t.Errorf("created = %v, SaveCalls = %d, want false and 0", created, repo.SaveCalls)
			}
		})
	}
}

func TestComplete_InvalidEffortMessage(t *testing.T) {
	svc := newTestService(t, repoWithWeight(10))

	_, _, err := svc.Complete(context.Background(), testProfileID, completeInput("s", supino(10, "great")))

	if appErr := requireAppError(t, err); appErr.Message != "effort must be one of: easy, moderate, hard" {
		t.Errorf("message = %q, want the effort message", appErr.Message)
	}
}

func TestComplete_StoresEffortAndPlannedSets(t *testing.T) {
	repo := repoWithWeight(10)
	svc := newTestService(t, repo)
	input := completeInput("session-1", supino(10, loadprogression.EffortModerate))

	if _, _, err := svc.Complete(context.Background(), testProfileID, input); err != nil {
		t.Fatalf("Complete() error = %v, want nil", err)
	}

	saved := repo.SavedExercises[0]
	if saved.Effort == nil || *saved.Effort != loadprogression.EffortModerate {
		t.Errorf("Effort = %v, want moderate", saved.Effort)
	}
	if saved.PlannedSets == nil || *saved.PlannedSets != 3 {
		t.Errorf("PlannedSets = %v, want 3", saved.PlannedSets)
	}
}

// Plan review attempt 2 F1: a Treino exercise with 0 or negative sets must never
// block finishing a workout; plannedSets is treated as absent.
func TestComplete_PlannedSetsBelowOneIsAbsent(t *testing.T) {
	for _, planned := range []int{0, -3} {
		repo := repoWithWeight(10)
		svc := newTestService(t, repo)
		exercise := supino(10, loadprogression.EffortEasy)
		exercise.PlannedSets = ptr(planned)

		_, created, err := svc.Complete(context.Background(), testProfileID, completeInput("session-1", exercise))
		if err != nil || !created {
			t.Fatalf("plannedSets %d: Complete() = created %v, error %v, want true and nil", planned, created, err)
		}

		if repo.SavedExercises[0].PlannedSets != nil {
			t.Errorf("plannedSets %d: stored %v, want nil", planned, *repo.SavedExercises[0].PlannedSets)
		}
		if len(repo.SavedSuggestions) != 0 {
			t.Errorf("plannedSets %d: suggestions = %+v, want none: never met all", planned, repo.SavedSuggestions)
		}
	}
}

func TestComplete_NoEffortStillAcceptedWithoutPlannedWeight(t *testing.T) {
	repo := repoWithWeight(10)
	svc := newTestService(t, repo)
	exercise := completedworkout.ExecutedExercise{
		Name: "Barra fixa",
		Sets: []completedworkout.SetLog{{SetNumber: 1, Reps: 8}},
	}

	if _, _, err := svc.Complete(context.Background(), testProfileID, completeInput("s", exercise)); err != nil {
		t.Fatalf("Complete() error = %v, want nil", err)
	}
}

// AC-4: Supino Reto 3x12 at 10 kg executed as planned with easy effort.
func TestComplete_EasyMetSuggestsUp(t *testing.T) {
	repo := repoWithWeight(10)
	svc := newTestService(t, repo)

	entry, _, err := svc.Complete(context.Background(), testProfileID, completeInput("s1", supino(10, loadprogression.EffortEasy)))
	if err != nil {
		t.Fatalf("Complete() error = %v, want nil", err)
	}

	if len(repo.SavedSuggestions) != 1 {
		t.Fatalf("suggestions = %+v, want exactly one", repo.SavedSuggestions)
	}
	got := repo.SavedSuggestions[0]
	if got.ID == "" {
		t.Error("ID = empty, want a generated id")
	}
	if got.ProfileID != testProfileID || got.WorkoutID != "workout-1" || got.ExerciseID != "e1" {
		t.Errorf("owner = %q/%q/%q, want %s/workout-1/e1", got.ProfileID, got.WorkoutID, got.ExerciseID, testProfileID)
	}
	if got.CompletedWorkoutID != entry.ID {
		t.Errorf("CompletedWorkoutID = %q, want %q", got.CompletedWorkoutID, entry.ID)
	}
	if got.Direction != loadprogression.DirectionUp || got.Reason != loadprogression.ReasonEasyMet {
		t.Errorf("direction/reason = %s/%s, want up/easy_met", got.Direction, got.Reason)
	}
	if got.PreviousWeight != 10 || got.SuggestedWeight != 12.5 {
		t.Errorf("weights = %v -> %v, want 10 -> 12.5", got.PreviousWeight, got.SuggestedWeight)
	}
	if got.PlannedSets != 3 || got.PlannedReps != 12 {
		t.Errorf("plan = %dx%d, want 3x12", got.PlannedSets, got.PlannedReps)
	}
	if got.State != loadprogression.StatePending || got.DecidedAt != nil {
		t.Errorf("state = %s, decidedAt = %v, want pending and nil", got.State, got.DecidedAt)
	}
	if !got.CreatedAt.Equal(entry.CompletedAt) {
		t.Errorf("CreatedAt = %v, want the completion instant %v", got.CreatedAt, entry.CompletedAt)
	}
	if !repo.PreviousBefore.Equal(entry.CompletedAt) {
		t.Errorf("PreviousOutcome before = %v, want %v", repo.PreviousBefore, entry.CompletedAt)
	}
}

func TestComplete_HardNotMetSuggestsDown(t *testing.T) {
	repo := repoWithWeight(20)
	svc := newTestService(t, repo)
	exercise := supino(20, loadprogression.EffortHard)
	exercise.Sets[2].Reps = 7 // missed the last set

	if _, _, err := svc.Complete(context.Background(), testProfileID, completeInput("s1", exercise)); err != nil {
		t.Fatalf("Complete() error = %v, want nil", err)
	}

	if len(repo.SavedSuggestions) != 1 {
		t.Fatalf("suggestions = %+v, want exactly one", repo.SavedSuggestions)
	}
	got := repo.SavedSuggestions[0]
	if got.Direction != loadprogression.DirectionDown || got.Reason != loadprogression.ReasonHardNotMet ||
		got.PreviousWeight != 20 || got.SuggestedWeight != 17.5 {
		t.Errorf("suggestion = %+v, want down hard_not_met 20 -> 17.5", got)
	}
}

func TestComplete_ModerateNeedsThePreviousModerateExecution(t *testing.T) {
	moderate := loadprogression.EffortModerate
	hard := loadprogression.EffortHard
	previousAt := func(weight float64, effort *loadprogression.Effort) *loadprogression.Outcome {
		return &loadprogression.Outcome{
			Effort:      effort,
			MuscleGroup: "chest",
			PlannedSets: ptr(3),
			Sets: []loadprogression.SetResult{
				{PlannedReps: ptr(12), PlannedWeight: ptr(weight), Reps: 12, Weight: ptr(weight)},
				{PlannedReps: ptr(12), PlannedWeight: ptr(weight), Reps: 12, Weight: ptr(weight)},
				{PlannedReps: ptr(12), PlannedWeight: ptr(weight), Reps: 12, Weight: ptr(weight)},
			},
		}
	}

	tests := []struct {
		name     string
		previous *loadprogression.Outcome
		want     int
	}{
		{name: "no previous execution", previous: nil, want: 0},
		{name: "previous moderate at the same weight", previous: previousAt(10, &moderate), want: 1},
		{name: "previous moderate at another weight", previous: previousAt(7.5, &moderate), want: 0},
		{name: "previous hard", previous: previousAt(10, &hard), want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := repoWithWeight(10)
			if tt.previous != nil {
				repo.Previous[mock.OutcomeKey(testProfileID, "workout-1", "e1")] = tt.previous
			}
			svc := newTestService(t, repo)

			_, _, err := svc.Complete(context.Background(), testProfileID, completeInput("s1", supino(10, moderate)))
			if err != nil {
				t.Fatalf("Complete() error = %v, want nil", err)
			}

			if len(repo.SavedSuggestions) != tt.want {
				t.Fatalf("suggestions = %+v, want %d", repo.SavedSuggestions, tt.want)
			}
			if tt.want == 1 && repo.SavedSuggestions[0].Reason != loadprogression.ReasonModerateMetTwice {
				t.Errorf("reason = %s, want moderate_met_twice", repo.SavedSuggestions[0].Reason)
			}
		})
	}
}

func TestComplete_KeepCreatesNoSuggestion(t *testing.T) {
	notMet := supino(10, loadprogression.EffortEasy)
	notMet.Sets[1].Reps = 9

	tests := map[string]completedworkout.ExecutedExercise{
		"easy but not every set met":  notMet,
		"hard and every set met":      supino(10, loadprogression.EffortHard),
		"moderate without a previous": supino(10, loadprogression.EffortModerate),
	}

	for name, exercise := range tests {
		t.Run(name, func(t *testing.T) {
			repo := repoWithWeight(10)
			svc := newTestService(t, repo)

			if _, _, err := svc.Complete(context.Background(), testProfileID, completeInput("s1", exercise)); err != nil {
				t.Fatalf("Complete() error = %v, want nil", err)
			}

			if len(repo.SavedSuggestions) != 0 {
				t.Errorf("suggestions = %+v, want none", repo.SavedSuggestions)
			}
		})
	}
}

func TestComplete_NoSuggestionWhenTheExerciseIsNotEligible(t *testing.T) {
	cardio := supino(10, loadprogression.EffortEasy)
	cardio.MuscleGroup = "cardio"

	noID := supino(10, loadprogression.EffortEasy)
	noID.ExerciseID = nil

	removed := supino(10, loadprogression.EffortEasy)
	removed.ExerciseID = ptr("gone")

	noEffort := supino(10, loadprogression.EffortEasy)
	noEffort.Effort = nil

	skipped := supino(10, loadprogression.EffortEasy)
	skipped.Skipped = true
	skipped.Effort = nil
	skipped.Sets = nil

	tests := map[string]completedworkout.ExecutedExercise{
		"cardio":                       cardio,
		"no exercise id":               noID,
		"exercise removed from Treino": removed,
		"no effort":                    noEffort,
		"skipped":                      skipped,
	}

	for name, exercise := range tests {
		t.Run(name, func(t *testing.T) {
			repo := repoWithWeight(10)
			svc := newTestService(t, repo)

			if _, _, err := svc.Complete(context.Background(), testProfileID, completeInput("s1", exercise)); err != nil {
				t.Fatalf("Complete() error = %v, want nil", err)
			}

			if len(repo.SavedSuggestions) != 0 {
				t.Errorf("suggestions = %+v, want none", repo.SavedSuggestions)
			}
		})
	}
}

// AC-11 / FR-8: the Treino's planned weight changed after the session started.
func TestComplete_NoSuggestionWhenThePlannedWeightChanged(t *testing.T) {
	repo := repoWithWeight(12.5) // the session started with 10
	svc := newTestService(t, repo)

	_, created, err := svc.Complete(context.Background(), testProfileID, completeInput("s1", supino(10, loadprogression.EffortEasy)))
	if err != nil || !created {
		t.Fatalf("Complete() = created %v, error %v, want true and nil", created, err)
	}

	if len(repo.SavedSuggestions) != 0 {
		t.Errorf("suggestions = %+v, want none", repo.SavedSuggestions)
	}
}

func TestComplete_NoSuggestionWhenTheWorkoutIsUnknownOrHasNoWeight(t *testing.T) {
	unknown := mock.NewCompletedWorkoutRepository()

	noWeight := mock.NewCompletedWorkoutRepository()
	noWeight.Weights[mock.WorkoutKey(testProfileID, "workout-1")] = map[string]*float64{"e1": nil}

	for name, repo := range map[string]*mock.CompletedWorkoutRepository{"unknown workout": unknown, "no weight": noWeight} {
		t.Run(name, func(t *testing.T) {
			svc := newTestService(t, repo)

			_, created, err := svc.Complete(context.Background(), testProfileID, completeInput("s1", supino(10, loadprogression.EffortEasy)))
			if err != nil || !created {
				t.Fatalf("Complete() = created %v, error %v, want true and nil", created, err)
			}
			if len(repo.SavedSuggestions) != 0 {
				t.Errorf("suggestions = %+v, want none", repo.SavedSuggestions)
			}
		})
	}
}

func TestComplete_ExtraSetsDoNotChangeTheDecision(t *testing.T) {
	repo := repoWithWeight(10)
	svc := newTestService(t, repo)
	exercise := supino(10, loadprogression.EffortEasy)
	exercise.Sets = append(exercise.Sets, completedworkout.SetLog{SetNumber: 4, Reps: 3, Weight: ptr(5.0), IsExtra: true})

	if _, _, err := svc.Complete(context.Background(), testProfileID, completeInput("s1", exercise)); err != nil {
		t.Fatalf("Complete() error = %v, want nil", err)
	}

	if len(repo.SavedSuggestions) != 1 {
		t.Errorf("suggestions = %+v, want one: extra sets never change the result", repo.SavedSuggestions)
	}
}

func TestComplete_SuggestsPerExercise(t *testing.T) {
	repo := mock.NewCompletedWorkoutRepository()
	repo.Weights[mock.WorkoutKey(testProfileID, "workout-1")] = map[string]*float64{"e1": ptr(10.0), "e2": ptr(40.0)}
	svc := newTestService(t, repo)

	legs := supino(40, loadprogression.EffortEasy)
	legs.ExerciseID = ptr("e2")
	legs.Name = "Agachamento"
	legs.MuscleGroup = "legs"

	_, _, err := svc.Complete(
		context.Background(),
		testProfileID,
		completeInput("s1", supino(10, loadprogression.EffortEasy), legs),
	)
	if err != nil {
		t.Fatalf("Complete() error = %v, want nil", err)
	}

	if len(repo.SavedSuggestions) != 2 {
		t.Fatalf("suggestions = %+v, want two", repo.SavedSuggestions)
	}
	if s := repo.SavedSuggestions[0]; s.ExerciseID != "e1" || s.SuggestedWeight != 12.5 {
		t.Errorf("first = %+v, want e1 at 12.5", s)
	}
	if s := repo.SavedSuggestions[1]; s.ExerciseID != "e2" || s.SuggestedWeight != 45 {
		t.Errorf("second = %+v, want e2 at 45 (legs step 5)", s)
	}
}

// NFR-5 / AC-20: a replayed session generates nothing.
func TestComplete_ReplayCreatesNoSuggestion(t *testing.T) {
	repo := repoWithWeight(10)
	svc := newTestService(t, repo)
	input := completeInput("session-1", supino(10, loadprogression.EffortEasy))

	if _, created, err := svc.Complete(context.Background(), testProfileID, input); err != nil || !created {
		t.Fatalf("first Complete() = created %v, error %v, want true and nil", created, err)
	}
	reads := repo.CurrentWeightsCalls

	_, created, err := svc.Complete(context.Background(), testProfileID, input)
	if err != nil {
		t.Fatalf("second Complete() error = %v, want nil", err)
	}

	if created {
		t.Error("created = true, want false on replay")
	}
	if repo.SaveCalls != 1 {
		t.Errorf("SaveCalls = %d, want 1", repo.SaveCalls)
	}
	if repo.CurrentWeightsCalls != reads || repo.PreviousOutcomeCalls != 1 {
		t.Errorf("generation reads after replay = %d/%d, want no new ones", repo.CurrentWeightsCalls, repo.PreviousOutcomeCalls)
	}
}

func TestComplete_SaveFailureStoresNothing(t *testing.T) {
	repo := repoWithWeight(10)
	repo.SaveErr = errors.New("suggestion store is down")
	svc := newTestService(t, repo)

	_, created, err := svc.Complete(context.Background(), testProfileID, completeInput("s1", supino(10, loadprogression.EffortEasy)))

	requireStatus(t, err, http.StatusInternalServerError)
	if created || repo.Saved != nil || len(repo.SavedSuggestions) != 0 || len(repo.Executions) != 0 {
		t.Errorf("created = %v, saved = %v, suggestions = %v, want nothing stored", created, repo.Saved, repo.SavedSuggestions)
	}
}

func TestComplete_GenerationReadFailures(t *testing.T) {
	tests := map[string]func(repo *mock.CompletedWorkoutRepository){
		"current weights": func(repo *mock.CompletedWorkoutRepository) { repo.CurrentWeightsErr = errors.New("boom") },
		"previous":        func(repo *mock.CompletedWorkoutRepository) { repo.PreviousOutcomeErr = errors.New("boom") },
	}

	for name, fail := range tests {
		t.Run(name, func(t *testing.T) {
			repo := repoWithWeight(10)
			fail(repo)
			svc := newTestService(t, repo)

			_, created, err := svc.Complete(context.Background(), testProfileID, completeInput("s1", supino(10, loadprogression.EffortEasy)))

			requireStatus(t, err, http.StatusInternalServerError)
			if created || repo.SaveCalls != 0 {
				t.Errorf("created = %v, SaveCalls = %d, want false and 0", created, repo.SaveCalls)
			}
		})
	}
}
