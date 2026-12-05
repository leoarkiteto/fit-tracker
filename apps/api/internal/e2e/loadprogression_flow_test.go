// Package e2e holds integration tests that wire several slices together the way
// cmd/api/main.go does. It lives outside the slices so that they never import
// each other.
package e2e

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	completedhandler "fittracker-api/internal/completedworkout/handler"
	completedinfra "fittracker-api/internal/completedworkout/infrastructure"
	completedservice "fittracker-api/internal/completedworkout/service"
	loadhandler "fittracker-api/internal/loadprogression/handler"
	loadinfra "fittracker-api/internal/loadprogression/infrastructure"
	loadservice "fittracker-api/internal/loadprogression/service"
	workouthandler "fittracker-api/internal/workout/handler"
	workoutinfra "fittracker-api/internal/workout/infrastructure"
	workoutservice "fittracker-api/internal/workout/service"
	"fittracker-api/pkg/auth"
	"fittracker-api/pkg/database"
)

const profileID = "profile-1"

// flow wires the real workout, completed-workout and load-progression routers
// on a temporary migrated SQLite database, like main.go, and drives them over
// HTTP with a real JWT.
type flow struct {
	t     *testing.T
	mux   *http.ServeMux
	db    *sql.DB
	token string
}

func newFlow(t *testing.T) *flow {
	t.Helper()

	db := database.InitDB(filepath.Join(t.TempDir(), "e2e.db"))
	t.Cleanup(func() { _ = db.Close() })

	// No profile route is reachable without the user slice: seed the profile.
	if _, err := db.Exec(`INSERT INTO UserProfiles (id, name) VALUES (?, 'Test')`, profileID); err != nil {
		t.Fatalf("seed profile: %v", err)
	}

	signer, err := auth.NewSigner("e2e-test-secret")
	if err != nil {
		t.Fatalf("NewSigner: %v", err)
	}
	token, _, err := signer.GenerateToken(auth.Claims{UserID: "u1", Email: "a@b.com", Name: "A", ProfileID: profileID})
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}

	mux := http.NewServeMux()
	workouthandler.Router(mux, signer, workoutservice.New(workoutinfra.NewWorkoutRepository(db)))
	completedhandler.Router(mux, signer, completedservice.New(completedinfra.NewCompletedWorkoutRepository(db)))
	loadhandler.Router(mux, signer, loadservice.New(loadinfra.NewSuggestionRepository(db)))

	return &flow{t: t, mux: mux, db: db, token: token}
}

type response struct {
	status int
	body   string
}

func (r response) object(t *testing.T) map[string]any {
	t.Helper()

	var m map[string]any
	if err := json.Unmarshal([]byte(r.body), &m); err != nil {
		t.Fatalf("decode object %q: %v", r.body, err)
	}

	return m
}

func (r response) list(t *testing.T) []map[string]any {
	t.Helper()

	var l []map[string]any
	if err := json.Unmarshal([]byte(r.body), &l); err != nil {
		t.Fatalf("decode list %q: %v", r.body, err)
	}

	return l
}

func (f *flow) do(method, path string, body any) response {
	f.t.Helper()

	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			f.t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}

	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Authorization", "Bearer "+f.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)

	return response{status: rec.Code, body: strings.TrimSpace(rec.Body.String())}
}

func (f *flow) expect(got response, want int) response {
	f.t.Helper()

	if got.status != want {
		f.t.Fatalf("status = %d, want %d (body %s)", got.status, want, got.body)
	}

	return got
}

func (f *flow) workoutPath(workoutID string) string {
	return "/api/profiles/" + profileID + "/workouts/" + workoutID
}

func (f *flow) suggestionsPath(workoutID string) string {
	return f.workoutPath(workoutID) + "/load-suggestions"
}

// createWorkout creates a Treino with "Supino Reto" (chest) 3x12 at the given
// weight, and returns the workout id and the exercise id.
func (f *flow) createWorkout(weight float64) (workoutID, exerciseID string) {
	f.t.Helper()

	got := f.expect(f.do(http.MethodPost, "/api/profiles/"+profileID+"/workouts", map[string]any{
		"name": "Treino A",
		"goal": "strength",
		"days": []string{"Monday"},
		"exercises": []map[string]any{
			{"name": "Supino Reto", "muscleGroup": "chest", "sets": 3, "reps": 12, "weight": weight, "restSeconds": 60},
		},
	}), http.StatusCreated).object(f.t)

	exercises, _ := got["exercises"].([]any)
	if len(exercises) != 1 {
		f.t.Fatalf("created workout has %d exercises: %v", len(exercises), got)
	}
	exercise, _ := exercises[0].(map[string]any)

	return got["id"].(string), exercise["id"].(string)
}

func (f *flow) getWorkout(workoutID string) map[string]any {
	f.t.Helper()

	return f.expect(f.do(http.MethodGet, f.workoutPath(workoutID), nil), http.StatusOK).object(f.t)
}

func (f *flow) exerciseOf(workoutID string) map[string]any {
	f.t.Helper()

	exercises, _ := f.getWorkout(workoutID)["exercises"].([]any)
	if len(exercises) != 1 {
		f.t.Fatalf("workout has %d exercises, want 1", len(exercises))
	}
	exercise, _ := exercises[0].(map[string]any)

	return exercise
}

func (f *flow) suggestions(workoutID string) []map[string]any {
	f.t.Helper()

	got := f.expect(f.do(http.MethodGet, f.suggestionsPath(workoutID), nil), http.StatusOK)
	if got.body == "[]" {
		return []map[string]any{}
	}

	return got.list(f.t)
}

func (f *flow) wantNoSuggestions(workoutID string) {
	f.t.Helper()

	got := f.expect(f.do(http.MethodGet, f.suggestionsPath(workoutID), nil), http.StatusOK)
	if got.body != "[]" {
		f.t.Fatalf("suggestions = %s, want []", got.body)
	}
}

// completion is the body the app posts when a session finishes: one exercise
// with the given executed reps (one set per entry), all planned at plannedReps
// and plannedWeight.
func completion(workoutID, sessionID, exerciseID, effort string, plannedWeight float64, reps ...int) map[string]any {
	sets := make([]map[string]any, len(reps))
	for i, r := range reps {
		sets[i] = map[string]any{
			"setNumber":     i + 1,
			"plannedReps":   12,
			"plannedWeight": plannedWeight,
			"reps":          r,
			"weight":        plannedWeight,
		}
	}

	exercise := map[string]any{
		"exerciseId":  exerciseID,
		"name":        "Supino Reto",
		"muscleGroup": "chest",
		"skipped":     false,
		"plannedSets": 3,
		"sets":        sets,
	}
	if effort != "" {
		exercise["effort"] = effort
	}

	body := map[string]any{
		"workoutId":       workoutID,
		"durationSeconds": 1800,
		"exercises":       []map[string]any{exercise},
	}
	if sessionID != "" {
		body["sessionId"] = sessionID
	}

	return body
}

func (f *flow) complete(body map[string]any, wantStatus int) response {
	f.t.Helper()

	return f.expect(f.do(http.MethodPost, "/api/profiles/"+profileID+"/completed-workouts", body), wantStatus)
}

func (f *flow) count(query string, args ...any) int {
	f.t.Helper()

	var n int
	if err := f.db.QueryRow(query, args...).Scan(&n); err != nil {
		f.t.Fatalf("count %q: %v", query, err)
	}

	return n
}

// updateBody returns the stored Treino as an update request, applying edit to it.
func (f *flow) updateBody(workoutID string, edit func(body, exercise map[string]any)) map[string]any {
	f.t.Helper()

	body := f.getWorkout(workoutID)
	exercises, _ := body["exercises"].([]any)
	exercise, _ := exercises[0].(map[string]any)
	edit(body, exercise)

	return body
}

func TestEasyMetSuggestsUpAndAcceptApplies(t *testing.T) {
	f := newFlow(t)
	workoutID, exerciseID := f.createWorkout(10)

	created := f.complete(completion(workoutID, "session-1", exerciseID, "easy", 10, 12, 12, 12), http.StatusCreated).object(t)

	// FR-3: the effort is stored and returned by GET /completed-workouts/{id}.
	stored := f.expect(
		f.do(http.MethodGet, "/api/profiles/"+profileID+"/completed-workouts/"+created["id"].(string), nil),
		http.StatusOK,
	).object(t)
	storedExercises, _ := stored["exercises"].([]any)
	if len(storedExercises) != 1 {
		t.Fatalf("stored execution has %d exercises: %v", len(storedExercises), stored)
	}
	if effort := storedExercises[0].(map[string]any)["effort"]; effort != "easy" {
		t.Errorf("stored effort = %v, want easy", effort)
	}

	pending := f.suggestions(workoutID)
	if len(pending) != 1 {
		t.Fatalf("pending suggestions = %v, want exactly 1", pending)
	}
	s := pending[0]
	if s["state"] != "pending" || s["direction"] != "up" || s["reason"] != "easy_met" ||
		s["previousWeight"] != float64(10) || s["suggestedWeight"] != 12.5 ||
		s["exerciseId"] != exerciseID || s["workoutId"] != workoutID ||
		s["completedWorkoutId"] != created["id"] {
		t.Fatalf("suggestion = %v", s)
	}
	id := s["id"].(string)

	accepted := f.expect(f.do(http.MethodPost, f.suggestionsPath(workoutID)+"/"+id+"/accept", nil), http.StatusOK).object(t)
	if accepted["state"] != "accepted" || accepted["decidedAt"] == nil {
		t.Errorf("accepted suggestion = %v", accepted)
	}

	exercise := f.exerciseOf(workoutID)
	if exercise["weight"] != 12.5 || exercise["id"] != exerciseID {
		t.Errorf("exercise after accept = %v, want weight 12.5 and id %s", exercise, exerciseID)
	}

	f.wantNoSuggestions(workoutID)

	f.expect(f.do(http.MethodPost, f.suggestionsPath(workoutID)+"/"+id+"/accept", nil), http.StatusConflict)
	if w := f.exerciseOf(workoutID)["weight"]; w != 12.5 {
		t.Errorf("weight after second accept = %v, want 12.5", w)
	}
}

func TestAppliedSuggestionLastsUntilTheNextExecution(t *testing.T) {
	f := newFlow(t)
	workoutID, exerciseID := f.createWorkout(10)
	appliedPath := f.suggestionsPath(workoutID) + "/applied"

	f.complete(completion(workoutID, "session-1", exerciseID, "easy", 10, 12, 12, 12), http.StatusCreated)
	f.expect(f.do(http.MethodGet, appliedPath, nil), http.StatusOK)
	if got := f.do(http.MethodGet, appliedPath, nil); got.body != "[]" {
		t.Fatalf("applied before accept = %s, want []", got.body)
	}

	id := f.suggestions(workoutID)[0]["id"].(string)
	f.expect(f.do(http.MethodPost, f.suggestionsPath(workoutID)+"/"+id+"/accept", nil), http.StatusOK)

	applied := f.expect(f.do(http.MethodGet, appliedPath, nil), http.StatusOK).list(t)
	if len(applied) != 1 || applied[0]["id"] != id || applied[0]["state"] != "accepted" ||
		applied[0]["exerciseId"] != exerciseID || applied[0]["suggestedWeight"] != 12.5 ||
		applied[0]["previousWeight"] != float64(10) {
		t.Fatalf("applied after accept = %v", applied)
	}

	// An execution of the Treino with the exercise done ends the indication.
	f.complete(completion(workoutID, "session-2", exerciseID, "moderate", 12.5, 12, 12, 12), http.StatusCreated)
	if got := f.expect(f.do(http.MethodGet, appliedPath, nil), http.StatusOK); got.body != "[]" {
		t.Errorf("applied after execution = %s, want []", got.body)
	}
}

func TestModerateTwiceSuggestsUpThenNoneAtTheNewWeight(t *testing.T) {
	f := newFlow(t)
	workoutID, exerciseID := f.createWorkout(10)

	f.complete(completion(workoutID, "session-1", exerciseID, "moderate", 10, 12, 12, 12), http.StatusCreated)
	f.wantNoSuggestions(workoutID)

	f.complete(completion(workoutID, "session-2", exerciseID, "moderate", 10, 12, 12, 12), http.StatusCreated)
	pending := f.suggestions(workoutID)
	if len(pending) != 1 {
		t.Fatalf("pending suggestions = %v, want exactly 1", pending)
	}
	s := pending[0]
	if s["direction"] != "up" || s["reason"] != "moderate_met_twice" ||
		s["previousWeight"] != float64(10) || s["suggestedWeight"] != 12.5 {
		t.Fatalf("suggestion = %v", s)
	}

	f.expect(f.do(http.MethodPost, f.suggestionsPath(workoutID)+"/"+s["id"].(string)+"/accept", nil), http.StatusOK)
	if w := f.exerciseOf(workoutID)["weight"]; w != 12.5 {
		t.Fatalf("weight after accept = %v, want 12.5", w)
	}

	// One moderate session at the new weight is not enough: the previous
	// execution was at another weight.
	f.complete(completion(workoutID, "session-3", exerciseID, "moderate", 12.5, 12, 12, 12), http.StatusCreated)
	f.wantNoSuggestions(workoutID)
}

func TestHardNotMetSuggestsDownAndRejectKeepsTheWeight(t *testing.T) {
	f := newFlow(t)
	workoutID, exerciseID := f.createWorkout(15)

	f.complete(completion(workoutID, "session-1", exerciseID, "hard", 15, 12, 10, 8), http.StatusCreated)

	pending := f.suggestions(workoutID)
	if len(pending) != 1 {
		t.Fatalf("pending suggestions = %v, want exactly 1", pending)
	}
	s := pending[0]
	if s["direction"] != "down" || s["reason"] != "hard_not_met" ||
		s["previousWeight"] != float64(15) || s["suggestedWeight"] != 12.5 {
		t.Fatalf("suggestion = %v", s)
	}

	rejected := f.expect(f.do(http.MethodPost, f.suggestionsPath(workoutID)+"/"+s["id"].(string)+"/reject", nil), http.StatusOK).object(t)
	if rejected["state"] != "rejected" {
		t.Errorf("rejected suggestion = %v", rejected)
	}
	if w := f.exerciseOf(workoutID)["weight"]; w != float64(15) {
		t.Errorf("weight after reject = %v, want 15", w)
	}
	f.wantNoSuggestions(workoutID)
}

func TestEditingATreinoDiscardsOnlyWhenTheLoadChanges(t *testing.T) {
	f := newFlow(t)
	workoutID, exerciseID := f.createWorkout(10)

	f.complete(completion(workoutID, "session-1", exerciseID, "easy", 10, 12, 12, 12), http.StatusCreated)
	before := f.suggestions(workoutID)
	if len(before) != 1 {
		t.Fatalf("pending suggestions = %v, want exactly 1", before)
	}

	// Renaming the Treino and the exercise keeps the exercise id and the suggestion.
	rename := f.updateBody(workoutID, func(body, exercise map[string]any) {
		body["name"] = "Treino A renomeado"
		exercise["name"] = "Supino Reto com Barra"
	})
	f.expect(f.do(http.MethodPut, f.workoutPath(workoutID), rename), http.StatusOK)

	exercise := f.exerciseOf(workoutID)
	if exercise["id"] != exerciseID || exercise["name"] != "Supino Reto com Barra" || exercise["weight"] != float64(10) {
		t.Errorf("exercise after rename = %v, want id %s kept", exercise, exerciseID)
	}
	after := f.suggestions(workoutID)
	if len(after) != 1 || after[0]["id"] != before[0]["id"] || after[0]["state"] != "pending" {
		t.Fatalf("suggestions after rename = %v, want the same pending %v", after, before[0]["id"])
	}

	// Changing the reps changes the prescribed load: the suggestion is discarded.
	reps := f.updateBody(workoutID, func(_, exercise map[string]any) {
		exercise["reps"] = 10
	})
	f.expect(f.do(http.MethodPut, f.workoutPath(workoutID), reps), http.StatusOK)

	if id := f.exerciseOf(workoutID)["id"]; id != exerciseID {
		t.Errorf("exercise id after reps change = %v, want %s kept", id, exerciseID)
	}
	f.wantNoSuggestions(workoutID)
}

func TestReplayedSessionCreatesNoSecondSuggestion(t *testing.T) {
	f := newFlow(t)
	workoutID, exerciseID := f.createWorkout(10)

	body := completion(workoutID, "session-1", exerciseID, "easy", 10, 12, 12, 12)
	first := f.complete(body, http.StatusCreated).object(t)
	replay := f.complete(body, http.StatusOK).object(t)

	if first["id"] != replay["id"] {
		t.Errorf("replay id = %v, want %v", replay["id"], first["id"])
	}
	if pending := f.suggestions(workoutID); len(pending) != 1 {
		t.Errorf("pending suggestions after replay = %v, want exactly 1", pending)
	}
	if n := f.count(`SELECT COUNT(*) FROM LoadSuggestions`); n != 1 {
		t.Errorf("LoadSuggestions rows = %d, want 1", n)
	}
	if n := f.count(`SELECT COUNT(*) FROM CompletedWorkouts WHERE workout_id = ?`, workoutID); n != 1 {
		t.Errorf("CompletedWorkouts rows = %d, want 1", n)
	}
	if n := f.count(`SELECT COUNT(*) FROM CompletedWorkoutExercises`); n != 1 {
		t.Errorf("CompletedWorkoutExercises rows = %d, want 1", n)
	}
}

func TestStalePlanProducesNoSuggestion(t *testing.T) {
	f := newFlow(t)
	workoutID, exerciseID := f.createWorkout(10)

	// The Treino is edited to 12.5 kg while the session started at 10 kg.
	edit := f.updateBody(workoutID, func(_, exercise map[string]any) {
		exercise["weight"] = 12.5
	})
	f.expect(f.do(http.MethodPut, f.workoutPath(workoutID), edit), http.StatusOK)

	f.complete(completion(workoutID, "session-1", exerciseID, "easy", 10, 12, 12, 12), http.StatusCreated)

	f.wantNoSuggestions(workoutID)
	if n := f.count(`SELECT COUNT(*) FROM LoadSuggestions`); n != 0 {
		t.Errorf("LoadSuggestions rows = %d, want 0", n)
	}
	if w := f.exerciseOf(workoutID)["weight"]; w != 12.5 {
		t.Errorf("weight = %v, want 12.5", w)
	}
}
