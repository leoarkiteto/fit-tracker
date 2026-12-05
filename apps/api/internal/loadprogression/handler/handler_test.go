package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fittracker-api/internal/loadprogression/infrastructure"
	"fittracker-api/internal/loadprogression/service"
	"fittracker-api/pkg/auth"
	"fittracker-api/pkg/database"
)

const (
	profileA = "profile-a"
	profileB = "profile-b"
	workoutA = "workout-a"
	workoutB = "workout-b"
)

// fixture wires the real router to the real service on a temporary SQLite file
// holding Treino A of profile A (exercise e1 at 10 kg, pending suggestion s1
// 10 -> 12.5 kg) and Treino B of profile B.
type fixture struct {
	mux   *http.ServeMux
	db    *sql.DB
	token string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	db := database.InitDB(filepath.Join(t.TempDir(), "test.db"))
	t.Cleanup(func() { _ = db.Close() })

	statements := []string{
		`INSERT INTO UserProfiles (id, name) VALUES ('profile-a', 'a')`,
		`INSERT INTO UserProfiles (id, name) VALUES ('profile-b', 'b')`,
		`INSERT INTO Workouts (id, name, user_profile_id) VALUES ('workout-a', 'A', 'profile-a')`,
		`INSERT INTO Workouts (id, name, user_profile_id) VALUES ('workout-b', 'B', 'profile-b')`,
		`INSERT INTO Exercises (id, name, muscle_group, sets, reps, weight, workout_id) VALUES ('e1', 'Supino', 'chest', 3, 12, 10, 'workout-a')`,
		`INSERT INTO CompletedWorkouts (id, workout_id, user_profile_id, duration_seconds) VALUES ('c1', 'workout-a', 'profile-a', 100)`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed %q: %v", statement, err)
		}
	}
	insertSuggestion(t, db, "s1", "pending")

	signer, err := auth.NewSigner("test-secret")
	if err != nil {
		t.Fatalf("NewSigner: %v", err)
	}
	token, _, err := signer.GenerateToken(auth.Claims{UserID: "u1", Email: "a@b.com", Name: "A", ProfileID: profileA})
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}

	mux := http.NewServeMux()
	Router(mux, signer, service.New(infrastructure.NewSuggestionRepository(db)))

	return &fixture{mux: mux, db: db, token: token}
}

func insertSuggestion(t *testing.T, db *sql.DB, id, state string) {
	t.Helper()

	if _, err := db.Exec(
		`INSERT INTO LoadSuggestions (id, user_profile_id, workout_id, exercise_id, completed_workout_id, direction, reason,
			previous_weight, suggested_weight, planned_sets, planned_reps, state, created_at)
		 VALUES (?, 'profile-a', 'workout-a', 'e1', 'c1', 'up', 'easy_met', 10, 12.5, 3, 12, ?, ?)`,
		id, state, time.Now().UTC(),
	); err != nil {
		t.Fatalf("seed suggestion %s: %v", id, err)
	}
}

type response struct {
	status int
	body   string
}

func (r response) decode(t *testing.T) map[string]any {
	t.Helper()

	var m map[string]any
	if err := json.Unmarshal([]byte(r.body), &m); err != nil {
		t.Fatalf("decode %q: %v", r.body, err)
	}

	return m
}

func (f *fixture) do(method, path string, withToken bool) response {
	req := httptest.NewRequest(method, path, nil)
	if withToken {
		req.Header.Set("Authorization", "Bearer "+f.token)
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)

	return response{status: rec.Code, body: strings.TrimSpace(rec.Body.String())}
}

func listPath(profile, workout string) string {
	return "/api/profiles/" + profile + "/workouts/" + workout + "/load-suggestions"
}

func (f *fixture) weight(t *testing.T) float64 {
	t.Helper()

	var weight float64
	if err := f.db.QueryRow(`SELECT weight FROM Exercises WHERE id = 'e1'`).Scan(&weight); err != nil {
		t.Fatalf("reading weight: %v", err)
	}

	return weight
}

func TestListReturnsPendingOnly(t *testing.T) {
	f := newFixture(t)
	insertSuggestion(t, f.db, "s-rejected", "rejected")

	got := f.do(http.MethodGet, listPath(profileA, workoutA), true)
	if got.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", got.status, got.body)
	}

	var list []map[string]any
	if err := json.Unmarshal([]byte(got.body), &list); err != nil {
		t.Fatalf("decode %q: %v", got.body, err)
	}
	if len(list) != 1 {
		t.Fatalf("list length = %d, want 1 (body %s)", len(list), got.body)
	}

	s := list[0]
	if s["id"] != "s1" || s["workoutId"] != workoutA || s["exerciseId"] != "e1" || s["completedWorkoutId"] != "c1" ||
		s["direction"] != "up" || s["reason"] != "easy_met" || s["previousWeight"] != float64(10) ||
		s["suggestedWeight"] != 12.5 || s["plannedSets"] != float64(3) || s["plannedReps"] != float64(12) ||
		s["state"] != "pending" || s["decidedAt"] != nil {
		t.Errorf("suggestion = %v", s)
	}
	if _, present := s["decidedAt"]; !present {
		t.Error("suggestion omits decidedAt instead of null")
	}
	if _, exposed := s["ProfileID"]; exposed {
		t.Error("suggestion exposes the profile id")
	}
	if s["createdAt"] == nil || s["createdAt"] == "" {
		t.Errorf("suggestion has no createdAt: %v", s)
	}
}

func TestListEmptyIsAnArray(t *testing.T) {
	f := newFixture(t)
	if _, err := f.db.Exec(`DELETE FROM LoadSuggestions`); err != nil {
		t.Fatalf("clear: %v", err)
	}

	got := f.do(http.MethodGet, listPath(profileA, workoutA), true)
	if got.status != http.StatusOK || got.body != "[]" {
		t.Errorf("status = %d, body = %q, want 200 and []", got.status, got.body)
	}
}

func TestListOfAnotherProfilesWorkoutIs404(t *testing.T) {
	f := newFixture(t)

	// Treino B belongs to profile B, so it is unknown inside the caller's own profile.
	for _, path := range []string{listPath(profileA, workoutB), listPath(profileA, "missing")} {
		if got := f.do(http.MethodGet, path, true); got.status != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404 (body %s)", path, got.status, got.body)
		}
	}
}

func TestListUnderAnotherProfileIs403(t *testing.T) {
	f := newFixture(t)

	path := listPath(profileB, workoutA)
	if got := f.do(http.MethodGet, path, true); got.status != http.StatusForbidden {
		t.Errorf("GET %s status = %d, want 403 (body %s)", path, got.status, got.body)
	}
}

func TestAppliedListsAcceptedInEffect(t *testing.T) {
	f := newFixture(t)

	// Nothing accepted yet: an empty array, not null.
	if got := f.do(http.MethodGet, listPath(profileA, workoutA)+"/applied", true); got.status != http.StatusOK || got.body != "[]" {
		t.Fatalf("status = %d, body = %q, want 200 and []", got.status, got.body)
	}

	f.do(http.MethodPost, listPath(profileA, workoutA)+"/s1/accept", true)

	got := f.do(http.MethodGet, listPath(profileA, workoutA)+"/applied", true)
	if got.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", got.status, got.body)
	}
	var list []map[string]any
	if err := json.Unmarshal([]byte(got.body), &list); err != nil {
		t.Fatalf("decode %q: %v", got.body, err)
	}
	if len(list) != 1 || list[0]["id"] != "s1" || list[0]["state"] != "accepted" ||
		list[0]["suggestedWeight"] != 12.5 || list[0]["decidedAt"] == nil {
		t.Fatalf("applied = %s", got.body)
	}

	// Editing the weight by hand ends the indication.
	if _, err := f.db.Exec(`UPDATE Exercises SET weight = 15 WHERE id = 'e1'`); err != nil {
		t.Fatalf("edit weight: %v", err)
	}
	if got := f.do(http.MethodGet, listPath(profileA, workoutA)+"/applied", true); got.body != "[]" {
		t.Errorf("applied after edit = %s, want []", got.body)
	}
}

func TestAppliedErrors(t *testing.T) {
	f := newFixture(t)

	for _, path := range []string{
		listPath(profileA, workoutB) + "/applied",
		listPath(profileA, "missing") + "/applied",
	} {
		if got := f.do(http.MethodGet, path, true); got.status != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404 (body %s)", path, got.status, got.body)
		}
	}
	if got := f.do(http.MethodGet, listPath(profileB, workoutA)+"/applied", true); got.status != http.StatusForbidden {
		t.Errorf("another profile's applied status = %d, want 403", got.status)
	}
	if got := f.do(http.MethodGet, listPath(profileA, workoutA)+"/applied", false); got.status != http.StatusUnauthorized {
		t.Errorf("without token status = %d, want 401", got.status)
	}
}

func TestAcceptAppliesTheSuggestedWeight(t *testing.T) {
	f := newFixture(t)

	got := f.do(http.MethodPost, listPath(profileA, workoutA)+"/s1/accept", true)
	if got.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", got.status, got.body)
	}
	s := got.decode(t)
	if s["id"] != "s1" || s["state"] != "accepted" || s["decidedAt"] == nil {
		t.Errorf("accepted suggestion = %s", got.body)
	}
	if w := f.weight(t); w != 12.5 {
		t.Errorf("exercise weight = %v, want 12.5", w)
	}

	// Once decided, the suggestion leaves the pending list and cannot be decided again.
	if list := f.do(http.MethodGet, listPath(profileA, workoutA), true); list.body != "[]" {
		t.Errorf("pending list after accept = %s, want []", list.body)
	}
	for _, action := range []string{"accept", "reject"} {
		again := f.do(http.MethodPost, listPath(profileA, workoutA)+"/s1/"+action, true)
		if again.status != http.StatusConflict {
			t.Errorf("%s again status = %d, want 409 (body %s)", action, again.status, again.body)
		}
	}
	if w := f.weight(t); w != 12.5 {
		t.Errorf("exercise weight after repeats = %v, want 12.5", w)
	}
}

func TestRejectKeepsTheWeight(t *testing.T) {
	f := newFixture(t)

	got := f.do(http.MethodPost, listPath(profileA, workoutA)+"/s1/reject", true)
	if got.status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", got.status, got.body)
	}
	if s := got.decode(t); s["state"] != "rejected" || s["decidedAt"] == nil {
		t.Errorf("rejected suggestion = %s", got.body)
	}
	if w := f.weight(t); w != 10 {
		t.Errorf("exercise weight = %v, want 10", w)
	}

	for _, action := range []string{"reject", "accept"} {
		again := f.do(http.MethodPost, listPath(profileA, workoutA)+"/s1/"+action, true)
		if again.status != http.StatusConflict {
			t.Errorf("%s again status = %d, want 409 (body %s)", action, again.status, again.body)
		}
	}
}

func TestAcceptStaleWeightIs409(t *testing.T) {
	f := newFixture(t)
	if _, err := f.db.Exec(`UPDATE Exercises SET weight = 11 WHERE id = 'e1'`); err != nil {
		t.Fatalf("edit weight: %v", err)
	}

	got := f.do(http.MethodPost, listPath(profileA, workoutA)+"/s1/accept", true)
	if got.status != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body %s)", got.status, got.body)
	}
	if w := f.weight(t); w != 11 {
		t.Errorf("exercise weight = %v, want 11", w)
	}
}

func TestDecideUnknownOrForeignIs404(t *testing.T) {
	f := newFixture(t)

	paths := []string{
		listPath(profileA, workoutA) + "/nope",
		listPath(profileA, workoutB) + "/s1", // suggestion of another Treino
	}
	for _, path := range paths {
		for _, action := range []string{"accept", "reject"} {
			if got := f.do(http.MethodPost, path+"/"+action, true); got.status != http.StatusNotFound {
				t.Errorf("POST %s/%s status = %d, want 404 (body %s)", path, action, got.status, got.body)
			}
		}
	}
	// Another profile's URL is refused before reaching the use case.
	for _, action := range []string{"accept", "reject"} {
		path := listPath(profileB, workoutA) + "/s1/" + action
		if got := f.do(http.MethodPost, path, true); got.status != http.StatusForbidden {
			t.Errorf("POST %s status = %d, want 403 (body %s)", path, got.status, got.body)
		}
	}
	if w := f.weight(t); w != 10 {
		t.Errorf("exercise weight = %v, want 10", w)
	}
}

func TestRequiresToken(t *testing.T) {
	f := newFixture(t)

	cases := []struct{ method, path string }{
		{http.MethodGet, listPath(profileA, workoutA)},
		{http.MethodPost, listPath(profileA, workoutA) + "/s1/accept"},
		{http.MethodPost, listPath(profileA, workoutA) + "/s1/reject"},
	}
	for _, c := range cases {
		if got := f.do(c.method, c.path, false); got.status != http.StatusUnauthorized {
			t.Errorf("%s %s without token: status = %d, want 401", c.method, c.path, got.status)
		}
	}
	if w := f.weight(t); w != 10 {
		t.Errorf("exercise weight = %v, want 10", w)
	}
}
