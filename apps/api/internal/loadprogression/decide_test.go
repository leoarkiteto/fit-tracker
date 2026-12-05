package loadprogression

import "testing"

func ptr[T any](v T) *T { return &v }

// set builds a non-extra set planned at reps x planned that was executed as
// reps x weight.
func set(plannedReps int, planned float64, reps int, weight float64) SetResult {
	return SetResult{
		PlannedReps:   ptr(plannedReps),
		PlannedWeight: ptr(planned),
		Reps:          reps,
		Weight:        ptr(weight),
	}
}

func extra(plannedReps int, planned float64, reps int, weight float64) SetResult {
	s := set(plannedReps, planned, reps, weight)
	s.IsExtra = true
	return s
}

// outcome builds an executed exercise planned at nSets sets.
func outcome(group string, effort *Effort, nSets int, sets ...SetResult) Outcome {
	return Outcome{Effort: effort, MuscleGroup: group, PlannedSets: ptr(nSets), Sets: sets}
}

func eff(e Effort) *Effort { return &e }

// metSets builds n sets of 12 reps met at the planned weight.
func metSets(n int, planned float64) []SetResult {
	sets := make([]SetResult, n)
	for i := range sets {
		sets[i] = set(12, planned, 12, planned)
	}
	return sets
}

func TestStepFor(t *testing.T) {
	cases := []struct {
		group  string
		step   float64
		wantOK bool
	}{
		{"chest", 2.5, true},
		{"back", 2.5, true},
		{"shoulders", 2.5, true},
		{"biceps", 2.5, true},
		{"triceps", 2.5, true},
		{"abs", 2.5, true},
		{"legs", 5, true},
		{"glutes", 5, true},
		{"cardio", 0, false},
		{"", 0, false},
		{"unknown", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.group, func(t *testing.T) {
			step, ok := StepFor(tc.group)
			if step != tc.step || ok != tc.wantOK {
				t.Fatalf("StepFor(%q) = %v, %v; want %v, %v", tc.group, step, ok, tc.step, tc.wantOK)
			}
		})
	}
}

func TestEffortValid(t *testing.T) {
	for _, e := range []Effort{"easy", "moderate", "hard"} {
		if !e.Valid() {
			t.Errorf("%q should be valid", e)
		}
	}
	for _, e := range []Effort{"", "Easy", "medium", "light"} {
		if e.Valid() {
			t.Errorf("%q should be invalid", e)
		}
	}
}

func TestOutcomeMetAll(t *testing.T) {
	cases := []struct {
		name string
		o    Outcome
		want bool
	}{
		{"all sets met", outcome("chest", nil, 3, metSets(3, 10)...), true},
		{"heavier than planned is met", outcome("chest", nil, 1, set(12, 10, 12, 12.5)), true},
		{"more reps than planned is met", outcome("chest", nil, 1, set(12, 10, 14, 10)), true},
		{"one set short on reps", outcome("chest", nil, 3, set(12, 10, 12, 10), set(12, 10, 10, 10), set(12, 10, 12, 10)), false},
		{"set below planned weight", outcome("chest", nil, 1, set(10, 10, 12, 7.5)), false},
		{"partial execution", outcome("chest", nil, 3, metSets(2, 10)...), false},
		{"extra sets do not complete a partial execution", outcome("chest", nil, 3, append(metSets(2, 10), extra(12, 10, 12, 10))...), false},
		{"failing extra set is ignored", outcome("chest", nil, 2, append(metSets(2, 10), extra(12, 10, 3, 5))...), true},
		{"planned sets nil", Outcome{MuscleGroup: "chest", Sets: metSets(3, 10)}, false},
		{"planned sets zero", outcome("chest", nil, 0), false},
		{"no sets", outcome("chest", nil, 3), false},
		{"nil weight", outcome("chest", nil, 1, SetResult{PlannedReps: ptr(12), PlannedWeight: ptr(10.0), Reps: 12}), false},
		{"nil planned reps", outcome("chest", nil, 1, SetResult{PlannedWeight: ptr(10.0), Reps: 12, Weight: ptr(10.0)}), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.o.MetAll(); got != tc.want {
				t.Fatalf("MetAll() = %v; want %v", got, tc.want)
			}
		})
	}
}

func TestOutcomePlannedWeightAndReps(t *testing.T) {
	t.Run("shared weight and first reps", func(t *testing.T) {
		o := outcome("chest", nil, 2, set(12, 10, 12, 10), set(10, 10, 10, 10), extra(8, 99, 8, 99))
		if w, ok := o.PlannedWeight(); !ok || w != 10 {
			t.Fatalf("PlannedWeight() = %v, %v; want 10, true", w, ok)
		}
		if r, ok := o.PlannedReps(); !ok || r != 12 {
			t.Fatalf("PlannedReps() = %v, %v; want 12, true", r, ok)
		}
	})
	t.Run("sets disagree", func(t *testing.T) {
		o := outcome("chest", nil, 2, set(12, 10, 12, 10), set(12, 12.5, 12, 12.5))
		if _, ok := o.PlannedWeight(); ok {
			t.Fatal("PlannedWeight() ok = true; want false")
		}
	})
	t.Run("nil planned weight", func(t *testing.T) {
		o := outcome("chest", nil, 1, SetResult{PlannedReps: ptr(12), Reps: 12})
		if _, ok := o.PlannedWeight(); ok {
			t.Fatal("PlannedWeight() ok = true; want false")
		}
	})
	t.Run("only extra sets", func(t *testing.T) {
		o := outcome("chest", nil, 1, extra(12, 10, 12, 10))
		if _, ok := o.PlannedWeight(); ok {
			t.Fatal("PlannedWeight() ok = true; want false")
		}
		if _, ok := o.PlannedReps(); ok {
			t.Fatal("PlannedReps() ok = true; want false")
		}
	})
}

func TestDecide(t *testing.T) {
	prevModerateMet := func(planned float64) *Outcome {
		o := outcome("chest", eff(EffortModerate), 3, metSets(3, planned)...)
		return &o
	}
	prevWith := func(e *Effort, nSets int, sets ...SetResult) *Outcome {
		o := outcome("chest", e, nSets, sets...)
		return &o
	}

	cases := []struct {
		name     string
		current  Outcome
		previous *Outcome
		want     Decision
		wantOK   bool
	}{
		{
			name:    "AC-4 easy met chest goes up one step",
			current: outcome("chest", eff(EffortEasy), 3, metSets(3, 10)...),
			want:    Decision{DirectionUp, ReasonEasyMet, 10, 12.5, 3, 12},
			wantOK:  true,
		},
		{
			name:    "AC-5 easy met legs goes up five",
			current: outcome("legs", eff(EffortEasy), 3, set(10, 40, 10, 40), set(10, 40, 10, 40), set(10, 40, 10, 40)),
			want:    Decision{DirectionUp, ReasonEasyMet, 40, 45, 3, 10},
			wantOK:  true,
		},
		{
			name:    "glutes use the large step",
			current: outcome("glutes", eff(EffortEasy), 1, set(10, 60, 10, 60)),
			want:    Decision{DirectionUp, ReasonEasyMet, 60, 65, 1, 10},
			wantOK:  true,
		},
		{
			name:    "decimals add exactly",
			current: outcome("chest", eff(EffortEasy), 1, set(12, 12.5, 12, 12.5)),
			want:    Decision{DirectionUp, ReasonEasyMet, 12.5, 15, 1, 12},
			wantOK:  true,
		},
		{
			name:    "non-binary decimals are rounded",
			current: outcome("chest", eff(EffortEasy), 1, set(12, 10.1, 12, 10.1)),
			want:    Decision{DirectionUp, ReasonEasyMet, 10.1, 12.6, 1, 12},
			wantOK:  true,
		},
		{
			name:    "easy to failure that still met reps counts as met",
			current: outcome("chest", eff(EffortEasy), 2, set(12, 10, 12, 10), set(12, 10, 15, 10)),
			want:    Decision{DirectionUp, ReasonEasyMet, 10, 12.5, 2, 12},
			wantOK:  true,
		},
		{
			name:    "AC-9 extra sets never change the result (met stays met)",
			current: outcome("chest", eff(EffortEasy), 2, append(metSets(2, 10), extra(12, 10, 2, 5))...),
			want:    Decision{DirectionUp, ReasonEasyMet, 10, 12.5, 2, 12},
			wantOK:  true,
		},
		{
			name:    "easy with a set at 10 reps keeps",
			current: outcome("chest", eff(EffortEasy), 3, set(12, 15, 12, 15), set(12, 15, 10, 15), set(12, 15, 12, 15)),
		},
		{
			name:    "AC-9 set at 12 reps with 7.5 kg when 10 kg planned is not met",
			current: outcome("chest", eff(EffortEasy), 1, set(12, 10, 12, 7.5)),
		},
		{
			name:    "easy with a partial execution keeps",
			current: outcome("chest", eff(EffortEasy), 3, metSets(2, 10)...),
		},
		{
			name:    "easy with planned sets nil keeps",
			current: Outcome{Effort: eff(EffortEasy), MuscleGroup: "chest", Sets: metSets(3, 10)},
		},
		{
			name:    "no effort keeps",
			current: outcome("chest", nil, 3, metSets(3, 10)...),
		},
		{
			name:    "no effort and not met keeps",
			current: outcome("chest", nil, 3, set(12, 15, 12, 15), set(12, 15, 10, 15), set(12, 15, 8, 15)),
		},
		{
			name:     "AC-6 moderate met after moderate met goes up",
			current:  outcome("chest", eff(EffortModerate), 3, metSets(3, 10)...),
			previous: prevModerateMet(10),
			want:     Decision{DirectionUp, ReasonModerateMetTwice, 10, 12.5, 3, 12},
			wantOK:   true,
		},
		{
			name:    "AC-6 moderate met without previous keeps",
			current: outcome("chest", eff(EffortModerate), 3, metSets(3, 10)...),
		},
		{
			name:     "AC-6 moderate met after easy met keeps",
			current:  outcome("chest", eff(EffortModerate), 3, metSets(3, 10)...),
			previous: prevWith(eff(EffortEasy), 3, metSets(3, 10)...),
		},
		{
			name:     "AC-6 moderate met after hard keeps",
			current:  outcome("chest", eff(EffortModerate), 3, metSets(3, 10)...),
			previous: prevWith(eff(EffortHard), 3, metSets(3, 10)...),
		},
		{
			name:     "AC-6 moderate met after moderate not met keeps",
			current:  outcome("chest", eff(EffortModerate), 3, metSets(3, 10)...),
			previous: prevWith(eff(EffortModerate), 3, set(12, 10, 12, 10), set(12, 10, 9, 10), set(12, 10, 12, 10)),
		},
		{
			name:     "AC-6 moderate met after moderate met at a different planned weight keeps",
			current:  outcome("chest", eff(EffortModerate), 3, metSets(3, 12.5)...),
			previous: prevModerateMet(10),
		},
		{
			name:     "previous without effort keeps",
			current:  outcome("chest", eff(EffortModerate), 3, metSets(3, 10)...),
			previous: prevWith(nil, 3, metSets(3, 10)...),
		},
		{
			name:     "moderate not met after moderate met keeps",
			current:  outcome("chest", eff(EffortModerate), 3, set(12, 10, 12, 10), set(12, 10, 9, 10), set(12, 10, 12, 10)),
			previous: prevModerateMet(10),
		},
		{
			name:    "AC-7 hard not met goes down",
			current: outcome("chest", eff(EffortHard), 3, set(12, 15, 12, 15), set(12, 15, 10, 15), set(12, 15, 8, 15)),
			want:    Decision{DirectionDown, ReasonHardNotMet, 15, 12.5, 3, 12},
			wantOK:  true,
		},
		{
			name:    "hard legs not met goes down five",
			current: outcome("legs", eff(EffortHard), 3, set(10, 40, 6, 40), set(10, 40, 5, 40), set(10, 40, 4, 40)),
			want:    Decision{DirectionDown, ReasonHardNotMet, 40, 35, 3, 10},
			wantOK:  true,
		},
		{
			name:    "hard with partial execution goes down",
			current: outcome("chest", eff(EffortHard), 3, metSets(2, 15)...),
			want:    Decision{DirectionDown, ReasonHardNotMet, 15, 12.5, 3, 12},
			wantOK:  true,
		},
		{
			name:    "AC-7 hard met all keeps",
			current: outcome("chest", eff(EffortHard), 3, metSets(3, 15)...),
		},
		{
			name:    "AC-8 down that would reach zero or less keeps",
			current: outcome("chest", eff(EffortHard), 1, set(12, 2, 8, 2)),
		},
		{
			name:    "down to exactly zero keeps",
			current: outcome("chest", eff(EffortHard), 1, set(12, 2.5, 8, 2.5)),
		},
		{
			name:    "down just above zero is allowed",
			current: outcome("chest", eff(EffortHard), 1, set(12, 5, 8, 5)),
			want:    Decision{DirectionDown, ReasonHardNotMet, 5, 2.5, 1, 12},
			wantOK:  true,
		},
		{
			name:    "AC-10 cardio never gets a suggestion",
			current: outcome("cardio", eff(EffortEasy), 1, set(12, 10, 12, 10)),
		},
		{
			name:    "AC-10 unknown group never gets a suggestion",
			current: outcome("neck", eff(EffortHard), 1, set(12, 10, 5, 10)),
		},
		{
			name:    "AC-10 empty planned weight never gets a suggestion",
			current: outcome("chest", eff(EffortEasy), 1, SetResult{PlannedReps: ptr(12), Reps: 12, Weight: ptr(10.0)}),
		},
		{
			name:    "AC-10 empty planned weight with hard never gets a suggestion",
			current: outcome("chest", eff(EffortHard), 1, SetResult{PlannedReps: ptr(12), Reps: 5}),
		},
		{
			name:    "planned weights that disagree keep",
			current: outcome("chest", eff(EffortHard), 2, set(12, 10, 5, 10), set(12, 12.5, 5, 12.5)),
		},
		{
			name:    "no non-extra sets keeps",
			current: outcome("chest", eff(EffortHard), 3, extra(12, 10, 5, 10)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Decide(tc.current, tc.previous)
			if ok != tc.wantOK {
				t.Fatalf("Decide() ok = %v; want %v (decision %+v)", ok, tc.wantOK, got)
			}
			if got != tc.want {
				t.Fatalf("Decide() = %+v; want %+v", got, tc.want)
			}
		})
	}
}
