package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"fittracker-api/internal/completedworkout/infrastructure"
	"fittracker-api/internal/completedworkout/service"
	"fittracker-api/pkg/auth"
	"fittracker-api/pkg/database"
)

const (
	profileA = "profile-a"
	profileB = "profile-b"
)

// fixture wires the real router to the real service on a temporary SQLite file.
type fixture struct {
	mux   *http.ServeMux
	db    *sql.DB
	token string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	db := database.InitDB(filepath.Join(t.TempDir(), "test.db"))
	t.Cleanup(func() { _ = db.Close() })

	for _, id := range []string{profileA, profileB} {
		if _, err := db.Exec(`INSERT INTO UserProfiles (id, name) VALUES (?, ?)`, id, id); err != nil {
			t.Fatalf("seed profile %s: %v", id, err)
		}
	}

	signer, err := auth.NewSigner("test-secret")
	if err != nil {
		t.Fatalf("NewSigner: %v", err)
	}
	token, _, err := signer.GenerateToken(auth.Claims{UserID: "u1", Email: "a@b.com", Name: "A", ProfileID: profileA})
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}

	svc := service.New(infrastructure.NewCompletedWorkoutRepository(db))
	mux := http.NewServeMux()
	Router(mux, signer, svc)

	return &fixture{mux: mux, db: db, token: token}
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

func (r response) decodeList(t *testing.T) []map[string]any {
	t.Helper()
	var l []map[string]any
	if err := json.Unmarshal([]byte(r.body), &l); err != nil {
		t.Fatalf("decode list %q: %v", r.body, err)
	}
	return l
}

func (f *fixture) do(method, path, body string, withToken bool) response {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if withToken {
		req.Header.Set("Authorization", "Bearer "+f.token)
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return response{status: rec.Code, body: strings.TrimSpace(rec.Body.String())}
}

func (f *fixture) post(profile, body string) response {
	return f.do(http.MethodPost, "/api/profiles/"+profile+"/completed-workouts", body, true)
}

func (f *fixture) get(path string) response {
	return f.do(http.MethodGet, path, "", true)
}

func (f *fixture) getExecution(profile, id string) response {
	return f.get("/api/profiles/" + profile + "/completed-workouts/" + id)
}

func (f *fixture) counts(t *testing.T) [3]int {
	t.Helper()
	var c [3]int
	for i, table := range []string{"CompletedWorkouts", "CompletedWorkoutExercises", "CompletedWorkoutSets"} {
		if err := f.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&c[i]); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
	}
	return c
}

const fullBody = `{
  "workoutId": "w1",
  "durationSeconds": 2710,
  "sessionId": "sess-1",
  "feedback": "ok",
  "exercises": [
    {
      "exerciseId": "e1",
      "name": "Supino reto",
      "muscleGroup": "chest",
      "skipped": false,
      "sets": [
        { "setNumber": 3, "plannedReps": 10, "plannedWeight": 60, "reps": 8, "weight": 60, "toFailure": true, "isExtra": false },
        { "setNumber": 1, "plannedReps": 10, "plannedWeight": 60, "reps": 10, "weight": 60, "toFailure": false, "isExtra": false },
        { "setNumber": 2, "plannedReps": 10, "plannedWeight": 60, "reps": 10, "weight": 62.5, "toFailure": false, "isExtra": false },
        { "setNumber": 4, "plannedReps": null, "plannedWeight": null, "reps": 6, "weight": 60, "toFailure": false, "isExtra": true }
      ]
    },
    { "exerciseId": "e2", "name": "Crucifixo", "muscleGroup": "chest", "skipped": true, "sets": [] }
  ]
}`

func TestCreateAndGetFullExecution(t *testing.T) {
	f := newFixture(t)

	created := f.post(profileA, fullBody)
	if created.status != http.StatusCreated {
		t.Fatalf("POST status = %d, want 201 (body %s)", created.status, created.body)
	}
	summary := created.decode(t)
	id, _ := summary["id"].(string)
	if id == "" {
		t.Fatalf("POST response has no id: %s", created.body)
	}
	if summary["feedback"] != "ok" || summary["workoutId"] != "w1" ||
		summary["userProfileId"] != profileA || summary["durationSeconds"] != float64(2710) {
		t.Errorf("POST summary = %s", created.body)
	}
	if _, exposed := summary["sessionId"]; exposed {
		t.Errorf("POST summary exposes sessionId: %s", created.body)
	}
	if got := f.counts(t); got != [3]int{1, 2, 4} {
		t.Errorf("rows (workouts, exercises, sets) = %v, want [1 2 4]", got)
	}

	got := f.getExecution(profileA, id)
	if got.status != http.StatusOK {
		t.Fatalf("GET status = %d, want 200 (body %s)", got.status, got.body)
	}
	detail := got.decode(t)
	if detail["id"] != id || detail["feedback"] != "ok" || detail["durationSeconds"] != float64(2710) {
		t.Errorf("GET summary fields = %s", got.body)
	}

	exercises, ok := detail["exercises"].([]any)
	if !ok || len(exercises) != 2 {
		t.Fatalf("exercises = %v, want 2 items", detail["exercises"])
	}

	first := exercises[0].(map[string]any)
	if first["name"] != "Supino reto" || first["exerciseId"] != "e1" || first["muscleGroup"] != "chest" ||
		first["position"] != float64(0) || first["skipped"] != false {
		t.Errorf("first exercise = %v", first)
	}
	if first["id"] == "" || first["id"] == nil {
		t.Errorf("first exercise has no id: %v", first)
	}

	sets := first["sets"].([]any)
	type want struct {
		number        float64
		plannedReps   any
		plannedWeight any
		reps          float64
		weight        float64
		toFailure     bool
		isExtra       bool
	}
	wants := []want{
		{1, float64(10), float64(60), 10, 60, false, false},
		{2, float64(10), float64(60), 10, 62.5, false, false},
		{3, float64(10), float64(60), 8, 60, true, false},
		{4, nil, nil, 6, 60, false, true},
	}
	if len(sets) != len(wants) {
		t.Fatalf("sets = %d, want %d", len(sets), len(wants))
	}
	for i, w := range wants {
		s := sets[i].(map[string]any)
		if s["setNumber"] != w.number || s["plannedReps"] != w.plannedReps || s["plannedWeight"] != w.plannedWeight ||
			s["reps"] != w.reps || s["weight"] != w.weight || s["toFailure"] != w.toFailure || s["isExtra"] != w.isExtra {
			t.Errorf("set[%d] = %v, want %+v", i, s, w)
		}
		if _, present := s["plannedReps"]; !present {
			t.Errorf("set[%d] omits plannedReps instead of null", i)
		}
		if s["id"] == "" || s["id"] == nil {
			t.Errorf("set[%d] has no id", i)
		}
	}

	second := exercises[1].(map[string]any)
	if second["name"] != "Crucifixo" || second["position"] != float64(1) || second["skipped"] != true {
		t.Errorf("second exercise = %v", second)
	}
	secondSets, ok := second["sets"].([]any)
	if !ok || len(secondSets) != 0 {
		t.Errorf("skipped exercise sets = %v, want empty array", second["sets"])
	}
}

func TestCreateLegacyBody(t *testing.T) {
	f := newFixture(t)

	created := f.post(profileA, `{"workoutId":"w1","durationSeconds":600}`)
	if created.status != http.StatusCreated {
		t.Fatalf("POST status = %d, want 201 (body %s)", created.status, created.body)
	}
	summary := created.decode(t)
	feedback, present := summary["feedback"]
	if !present || feedback != nil {
		t.Errorf("feedback = %v (present %v), want explicit null", feedback, present)
	}

	got := f.getExecution(profileA, summary["id"].(string))
	if got.status != http.StatusOK {
		t.Fatalf("GET status = %d, want 200 (body %s)", got.status, got.body)
	}
	detail := got.decode(t)
	exercises, ok := detail["exercises"].([]any)
	if !ok || len(exercises) != 0 {
		t.Errorf("exercises = %v, want [] (body %s)", detail["exercises"], got.body)
	}
	if detail["feedback"] != nil {
		t.Errorf("GET feedback = %v, want null", detail["feedback"])
	}
}

func TestCreateRepeatedSessionIsIdempotent(t *testing.T) {
	f := newFixture(t)

	body := `{"workoutId":"w1","durationSeconds":600,"sessionId":"s-1","feedback":"light"}`
	first := f.post(profileA, body)
	if first.status != http.StatusCreated {
		t.Fatalf("first POST status = %d, want 201 (body %s)", first.status, first.body)
	}
	second := f.post(profileA, body)
	if second.status != http.StatusOK {
		t.Fatalf("repeated POST status = %d, want 200 (body %s)", second.status, second.body)
	}
	if first.decode(t)["id"] != second.decode(t)["id"] {
		t.Errorf("repeated POST id = %v, want %v", second.decode(t)["id"], first.decode(t)["id"])
	}
	if got := f.counts(t); got[0] != 1 {
		t.Errorf("CompletedWorkouts rows = %d, want 1", got[0])
	}
}

func TestCreateInvalidBodyStoresNothing(t *testing.T) {
	cases := map[string]string{
		"invalid feedback": `{"workoutId":"w1","durationSeconds":60,"feedback":"great",
			"exercises":[{"name":"A","skipped":false,"sets":[{"setNumber":1,"reps":5,"weight":10}]}]}`,
		"negative reps": `{"workoutId":"w1","durationSeconds":60,"feedback":"ok",
			"exercises":[{"name":"A","skipped":false,"sets":[{"setNumber":1,"reps":-1,"weight":10}]}]}`,
		"negative load": `{"workoutId":"w1","durationSeconds":60,"feedback":"ok",
			"exercises":[{"name":"A","skipped":false,"sets":[{"setNumber":1,"reps":5,"weight":-0.5}]}]}`,
		"zero set number": `{"workoutId":"w1","durationSeconds":60,
			"exercises":[{"name":"A","skipped":false,"sets":[{"setNumber":0,"reps":5,"weight":10}]}]}`,
		"negative set number": `{"workoutId":"w1","durationSeconds":60,
			"exercises":[{"name":"A","skipped":false,"sets":[{"setNumber":-2,"reps":5,"weight":10}]}]}`,
		"invalid set after a valid exercise": `{"workoutId":"w1","durationSeconds":60,
			"exercises":[
				{"name":"A","skipped":false,"sets":[{"setNumber":1,"reps":5,"weight":10}]},
				{"name":"B","skipped":false,"sets":[{"setNumber":1,"reps":-3,"weight":10}]}]}`,
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			got := f.post(profileA, body)
			if got.status != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body %s)", got.status, got.body)
			}
			if c := f.counts(t); c != [3]int{} {
				t.Errorf("rows (workouts, exercises, sets) = %v, want all zero", c)
			}
		})
	}
}

func TestGetExecutionNotFound(t *testing.T) {
	f := newFixture(t)

	if got := f.getExecution(profileA, "does-not-exist"); got.status != http.StatusNotFound {
		t.Errorf("unknown id status = %d, want 404 (body %s)", got.status, got.body)
	}

	created := f.post(profileA, fullBody)
	if created.status != http.StatusCreated {
		t.Fatalf("POST status = %d (body %s)", created.status, created.body)
	}
	id := created.decode(t)["id"].(string)

	if got := f.getExecution(profileB, id); got.status != http.StatusForbidden {
		t.Errorf("other profile's execution status = %d, want 403 (body %s)", got.status, got.body)
	}
	if got := f.getExecution(profileA, id); got.status != http.StatusOK {
		t.Errorf("own execution status = %d, want 200", got.status)
	}
}

func TestListIncludesFeedbackNewestFirst(t *testing.T) {
	f := newFixture(t)

	ids := make([]string, 0, 3)
	bodies := []string{
		`{"workoutId":"w1","durationSeconds":100}`,
		`{"workoutId":"w2","durationSeconds":200,"feedback":"heavy"}`,
		`{"workoutId":"w3","durationSeconds":300,"feedback":"light"}`,
	}
	for _, body := range bodies {
		created := f.post(profileA, body)
		if created.status != http.StatusCreated {
			t.Fatalf("POST status = %d (body %s)", created.status, created.body)
		}
		ids = append(ids, created.decode(t)["id"].(string))
		time.Sleep(15 * time.Millisecond) // distinct completion instants
	}
	// An execution of another profile must not leak into the list.
	if _, err := f.db.Exec(
		`INSERT INTO CompletedWorkouts (id, workout_id, user_profile_id, duration_seconds) VALUES ('other', 'wx', ?, 1)`,
		profileB,
	); err != nil {
		t.Fatalf("seed other profile: %v", err)
	}

	got := f.get("/api/profiles/" + profileA + "/completed-workouts")
	if got.status != http.StatusOK {
		t.Fatalf("list status = %d, want 200 (body %s)", got.status, got.body)
	}
	list := got.decodeList(t)
	if len(list) != 3 {
		t.Fatalf("list length = %d, want 3 (body %s)", len(list), got.body)
	}

	gotIDs := []string{list[0]["id"].(string), list[1]["id"].(string), list[2]["id"].(string)}
	wantIDs := []string{ids[2], ids[1], ids[0]}
	if !reflect.DeepEqual(gotIDs, wantIDs) {
		t.Errorf("list order = %v, want newest first %v", gotIDs, wantIDs)
	}

	wantFeedback := []any{"light", "heavy", nil}
	for i, item := range list {
		feedback, present := item["feedback"]
		if !present {
			t.Errorf("list[%d] has no feedback key", i)
		}
		if feedback != wantFeedback[i] {
			t.Errorf("list[%d] feedback = %v, want %v", i, feedback, wantFeedback[i])
		}
		for _, key := range []string{"id", "workoutId", "completedAt", "durationSeconds"} {
			if _, ok := item[key]; !ok {
				t.Errorf("list[%d] lacks %q", i, key)
			}
		}
	}
}

func TestStatsRouteKeepsPrecedenceOverID(t *testing.T) {
	f := newFixture(t)
	if got := f.post(profileA, `{"workoutId":"w1","durationSeconds":120}`); got.status != http.StatusCreated {
		t.Fatalf("POST status = %d (body %s)", got.status, got.body)
	}

	got := f.get("/api/profiles/" + profileA + "/completed-workouts/stats")
	if got.status != http.StatusOK {
		t.Fatalf("stats status = %d, want 200 (body %s)", got.status, got.body)
	}
	stats := got.decode(t)
	for _, key := range []string{"totalWorkoutsCompleted", "workoutsThisWeek", "totalMinutesSpent"} {
		if _, ok := stats[key]; !ok {
			t.Errorf("stats lacks %q: %s", key, got.body)
		}
	}
	if stats["totalWorkoutsCompleted"] != float64(1) || stats["totalMinutesSpent"] != float64(2) {
		t.Errorf("stats = %s, want 1 workout and 2 minutes", got.body)
	}
}

func TestExecutionIsImmutableOverHTTP(t *testing.T) {
	f := newFixture(t)
	created := f.post(profileA, `{"workoutId":"w1","durationSeconds":120}`)
	if created.status != http.StatusCreated {
		t.Fatalf("POST status = %d (body %s)", created.status, created.body)
	}
	path := "/api/profiles/" + profileA + "/completed-workouts/" + created.decode(t)["id"].(string)

	for _, method := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete} {
		got := f.do(method, path, `{"workoutId":"w1","durationSeconds":1}`, true)
		if got.status != http.StatusMethodNotAllowed && got.status != http.StatusNotFound {
			t.Errorf("%s status = %d, want 405 or 404", method, got.status)
		}
	}

	if c := f.counts(t); c[0] != 1 {
		t.Errorf("CompletedWorkouts rows = %d, want 1 after the rejected writes", c[0])
	}
	var duration int
	if err := f.db.QueryRow(`SELECT duration_seconds FROM CompletedWorkouts`).Scan(&duration); err != nil || duration != 120 {
		t.Errorf("stored duration = %d (err %v), want 120", duration, err)
	}
}

// exerciseBody is one executed exercise e1 (Supino reto, chest) planned 3x12 at
// the given weight and executed as planned, with an optional extra JSON member.
func exerciseBody(weight string, extra string) string {
	set := func(n string) string {
		return `{"setNumber":` + n + `,"plannedReps":12,"plannedWeight":` + weight + `,"reps":12,"weight":` + weight + `}`
	}
	return `{"exerciseId":"e1","name":"Supino reto","muscleGroup":"chest","skipped":false,"plannedSets":3` + extra +
		`,"sets":[` + set("1") + `,` + set("2") + `,` + set("3") + `]}`
}

func completeBody(session string, exercises ...string) string {
	return `{"workoutId":"w1","durationSeconds":600,"sessionId":"` + session + `","exercises":[` +
		strings.Join(exercises, ",") + `]}`
}

// seedExercise puts Treino w1 with exercise e1 at the given weight in the database.
func (f *fixture) seedExercise(t *testing.T, weight float64) {
	t.Helper()
	for _, q := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO Workouts (id, name, user_profile_id) VALUES ('w1', 'Peito', ?)`, []any{profileA}},
		{`INSERT INTO Exercises (id, name, muscle_group, weight, workout_id) VALUES ('e1', 'Supino reto', 'chest', ?, 'w1')`, []any{weight}},
	} {
		if _, err := f.db.Exec(q.query, q.args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
}

func (f *fixture) suggestionStates(t *testing.T) []string {
	t.Helper()
	rows, err := f.db.Query(`SELECT state FROM LoadSuggestions ORDER BY created_at, id`)
	if err != nil {
		t.Fatalf("list suggestions: %v", err)
	}
	defer rows.Close()
	var states []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatalf("scan: %v", err)
		}
		states = append(states, s)
	}
	return states
}

// AC-3: the effort is stored and returned by GET.
func TestEffortIsStoredAndReturned(t *testing.T) {
	f := newFixture(t)

	created := f.post(profileA, completeBody("s-1", exerciseBody("10", `,"effort":"easy"`)))
	if created.status != http.StatusCreated {
		t.Fatalf("POST status = %d, want 201 (body %s)", created.status, created.body)
	}

	got := f.getExecution(profileA, created.decode(t)["id"].(string))
	if got.status != http.StatusOK {
		t.Fatalf("GET status = %d, want 200 (body %s)", got.status, got.body)
	}
	exercise := got.decode(t)["exercises"].([]any)[0].(map[string]any)
	if exercise["effort"] != "easy" || exercise["plannedSets"] != float64(3) {
		t.Errorf("exercise effort/plannedSets = %v/%v, want easy/3", exercise["effort"], exercise["plannedSets"])
	}

	// Without them, both are explicit nulls.
	legacy := f.post(profileA, fullBody)
	if legacy.status != http.StatusCreated {
		t.Fatalf("POST status = %d (body %s)", legacy.status, legacy.body)
	}
	plain := f.getExecution(profileA, legacy.decode(t)["id"].(string)).decode(t)["exercises"].([]any)[0].(map[string]any)
	for _, key := range []string{"effort", "plannedSets"} {
		if value, present := plain[key]; !present || value != nil {
			t.Errorf("%s = %v (present %v), want explicit null", key, value, present)
		}
	}
}

func TestInvalidEffortIsRejected(t *testing.T) {
	cases := map[string]string{
		"unknown effort": completeBody("s", exerciseBody("10", `,"effort":"great"`)),
		"effort on a skipped exercise": `{"workoutId":"w1","durationSeconds":60,"exercises":[
			{"exerciseId":"e1","name":"A","skipped":true,"effort":"easy","sets":[]}]}`,
		"effort without planned weight": `{"workoutId":"w1","durationSeconds":60,"exercises":[
			{"exerciseId":"e1","name":"A","skipped":false,"effort":"easy","sets":[{"setNumber":1,"reps":5,"weight":10}]}]}`,
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			got := f.post(profileA, body)
			if got.status != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body %s)", got.status, got.body)
			}
			if c := f.counts(t); c != [3]int{} {
				t.Errorf("rows = %v, want all zero", c)
			}
		})
	}
}

// Plan review attempt 2 F1: plannedSets 0 never blocks a completion.
func TestPlannedSetsZeroIsAcceptedAndStoredAsNull(t *testing.T) {
	f := newFixture(t)
	f.seedExercise(t, 10)

	body := completeBody("s-1", strings.Replace(exerciseBody("10", `,"effort":"easy"`), `"plannedSets":3`, `"plannedSets":0`, 1))
	created := f.post(profileA, body)
	if created.status != http.StatusCreated {
		t.Fatalf("POST status = %d, want 201 (body %s)", created.status, created.body)
	}

	exercise := f.getExecution(profileA, created.decode(t)["id"].(string)).decode(t)["exercises"].([]any)[0].(map[string]any)
	if value, present := exercise["plannedSets"]; !present || value != nil {
		t.Errorf("plannedSets = %v (present %v), want explicit null", value, present)
	}
	if exercise["effort"] != "easy" {
		t.Errorf("effort = %v, want easy", exercise["effort"])
	}
	if states := f.suggestionStates(t); len(states) != 0 {
		t.Errorf("suggestions = %v, want none: never met all", states)
	}
}

// AC-4, AC-12, AC-20 and FR-8 over HTTP on real SQLite.
func TestCompletionGeneratesAndReplacesSuggestions(t *testing.T) {
	f := newFixture(t)
	f.seedExercise(t, 10)

	if got := f.post(profileA, completeBody("s-1", exerciseBody("10", `,"effort":"easy"`))); got.status != http.StatusCreated {
		t.Fatalf("POST status = %d, want 201 (body %s)", got.status, got.body)
	}

	var direction, reason string
	var previous, suggested float64
	var sets, reps int
	err := f.db.QueryRow(
		`SELECT direction, reason, previous_weight, suggested_weight, planned_sets, planned_reps FROM LoadSuggestions WHERE state = 'pending'`,
	).Scan(&direction, &reason, &previous, &suggested, &sets, &reps)
	if err != nil {
		t.Fatalf("reading the pending suggestion: %v", err)
	}
	if direction != "up" || reason != "easy_met" || previous != 10 || suggested != 12.5 || sets != 3 || reps != 12 {
		t.Errorf("suggestion = %s %s %v->%v %dx%d, want up easy_met 10->12.5 3x12", direction, reason, previous, suggested, sets, reps)
	}

	// A replay creates nothing new.
	if got := f.post(profileA, completeBody("s-1", exerciseBody("10", `,"effort":"easy"`))); got.status != http.StatusOK {
		t.Fatalf("replay status = %d, want 200 (body %s)", got.status, got.body)
	}
	if states := f.suggestionStates(t); len(states) != 1 {
		t.Errorf("states after replay = %v, want one", states)
	}

	// A keep leaves the pending one alone.
	time.Sleep(15 * time.Millisecond)
	if got := f.post(profileA, completeBody("s-2", exerciseBody("10", `,"effort":"hard"`))); got.status != http.StatusCreated {
		t.Fatalf("POST status = %d, want 201 (body %s)", got.status, got.body)
	}
	if states := f.suggestionStates(t); len(states) != 1 || states[0] != "pending" {
		t.Errorf("states after a keep = %v, want [pending]", states)
	}

	// A newer up replaces it.
	time.Sleep(15 * time.Millisecond)
	if got := f.post(profileA, completeBody("s-3", exerciseBody("10", `,"effort":"easy"`))); got.status != http.StatusCreated {
		t.Fatalf("POST status = %d, want 201 (body %s)", got.status, got.body)
	}
	states := f.suggestionStates(t)
	if len(states) != 2 || states[0] != "discarded" || states[1] != "pending" {
		t.Errorf("states after a newer up = %v, want [discarded pending]", states)
	}

	// The Treino weight changed after the session started: nothing is created.
	if _, err := f.db.Exec(`UPDATE Exercises SET weight = 15 WHERE id = 'e1'`); err != nil {
		t.Fatalf("update weight: %v", err)
	}
	time.Sleep(15 * time.Millisecond)
	if got := f.post(profileA, completeBody("s-4", exerciseBody("10", `,"effort":"easy"`))); got.status != http.StatusCreated {
		t.Fatalf("POST status = %d, want 201 (body %s)", got.status, got.body)
	}
	if states := f.suggestionStates(t); len(states) != 2 {
		t.Errorf("states after a stale weight = %v, want still two", states)
	}
}

func TestRequiresToken(t *testing.T) {
	f := newFixture(t)

	base := "/api/profiles/" + profileA + "/completed-workouts"
	cases := []struct {
		method, path, body string
	}{
		{http.MethodPost, base, `{"workoutId":"w1","durationSeconds":1}`},
		{http.MethodGet, base, ""},
		{http.MethodGet, base + "/stats", ""},
		{http.MethodGet, base + "/some-id", ""},
	}
	for _, c := range cases {
		if got := f.do(c.method, c.path, c.body, false); got.status != http.StatusUnauthorized {
			t.Errorf("%s %s without token: status = %d, want 401", c.method, c.path, got.status)
		}
	}
	if c := f.counts(t); c != [3]int{} {
		t.Errorf("rows = %v after unauthenticated requests, want all zero", c)
	}
}
