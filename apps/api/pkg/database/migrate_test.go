package database

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func mustExec(t *testing.T, x interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, query string, args ...any) {
	t.Helper()
	if _, err := x.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func count(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func openLegacy(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", withForeignKeys(path))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	createSchema(db) // base schema only: the pre-migration CompletedWorkouts
	return db
}

func userVersion(t *testing.T, db *sql.DB) int {
	t.Helper()
	return count(t, db, "PRAGMA user_version")
}

// seedLegacy builds a database as the previous code created it, holding valid
// rows, an orphan Exercises row and an execution of a deleted profile.
func seedLegacy(t *testing.T, path string) {
	t.Helper()
	db := openLegacy(t, path)

	mustExec(t, db, `INSERT INTO UserProfiles (id, name) VALUES ('p1', 'One'), ('p2', 'Gone')`)
	mustExec(t, db, `INSERT INTO Workouts (id, name, user_profile_id) VALUES ('w1', 'A', 'p1'), ('w2', 'B', 'p2')`)
	mustExec(t, db, `INSERT INTO Exercises (id, name, workout_id) VALUES ('e1', 'Squat', 'w1')`)
	mustExec(t, db, `INSERT INTO CompletedWorkouts (id, workout_id, user_profile_id, duration_seconds)
		VALUES ('c1', 'w1', 'p1', 100), ('c2', 'w1', 'p1', 200), ('c3', 'w2', 'p2', 300)`)

	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	mustExec(t, conn, `PRAGMA foreign_keys = OFF`)
	mustExec(t, conn, `INSERT INTO Exercises (id, name, workout_id) VALUES ('orphan', 'Ghost', 'no-such-workout')`)
	mustExec(t, conn, `DELETE FROM UserProfiles WHERE id = 'p2'`)
	mustExec(t, conn, `PRAGMA foreign_keys = ON`)
}

func TestLegacySchemaCascadesOnWorkoutDelete(t *testing.T) {
	db := openLegacy(t, filepath.Join(t.TempDir(), "legacy.db"))
	mustExec(t, db, `INSERT INTO UserProfiles (id, name) VALUES ('p1', 'One')`)
	mustExec(t, db, `INSERT INTO Workouts (id, name, user_profile_id) VALUES ('w1', 'A', 'p1')`)
	mustExec(t, db, `INSERT INTO CompletedWorkouts (id, workout_id, user_profile_id) VALUES ('c1', 'w1', 'p1')`)

	mustExec(t, db, `DELETE FROM Workouts WHERE id = 'w1'`)

	if n := count(t, db, `SELECT count(*) FROM CompletedWorkouts`); n != 0 {
		t.Fatalf("legacy schema should cascade, %d executions left", n)
	}
}

func TestInitDBMigratesLegacyDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	seedLegacy(t, path)

	db := InitDB(path)
	defer db.Close()

	if v := userVersion(t, db); v != 1 {
		t.Fatalf("user_version = %d, want 1", v)
	}
	if n := count(t, db, `SELECT count(*) FROM CompletedWorkouts`); n != 2 {
		t.Fatalf("executions = %d, want 2 (orphan profile dropped)", n)
	}
	if n := count(t, db, `SELECT count(*) FROM CompletedWorkouts WHERE id = 'c3'`); n != 0 {
		t.Fatal("execution of the deleted profile should have been dropped")
	}
	if n := count(t, db, `SELECT count(*) FROM CompletedWorkouts WHERE id = 'c1' AND duration_seconds = 100
		AND completed_at IS NOT NULL AND feedback IS NULL AND session_id IS NULL`); n != 1 {
		t.Fatal("c1 lost its data or new columns are not NULL")
	}
	if n := count(t, db, `SELECT count(*) FROM Exercises`); n != 2 {
		t.Fatalf("Exercises = %d, orphan row must be left untouched", n)
	}
	for _, table := range []string{"CompletedWorkoutExercises", "CompletedWorkoutSets"} {
		if n := count(t, db, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table); n != 1 {
			t.Fatalf("table %s missing", table)
		}
	}

	mustExec(t, db, `DELETE FROM Workouts WHERE id = 'w1'`)
	if n := count(t, db, `SELECT count(*) FROM CompletedWorkouts`); n != 2 {
		t.Fatalf("executions after deleting the Workout = %d, want 2", n)
	}
	if n := count(t, db, `SELECT count(*) FROM Exercises WHERE workout_id = 'w1'`); n != 0 {
		t.Fatal("Exercises should still cascade from Workouts")
	}
}

func TestInitDBIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	seedLegacy(t, path)

	first := InitDB(path)
	mustExec(t, first, `INSERT INTO CompletedWorkoutExercises (id, completed_workout_id, position, name)
		VALUES ('x1', 'c1', 1, 'Squat')`)
	mustExec(t, first, `INSERT INTO CompletedWorkoutSets (id, completed_workout_exercise_id, set_number, reps)
		VALUES ('s1', 'x1', 1, 5)`)
	tables := []string{"CompletedWorkouts", "CompletedWorkoutExercises", "CompletedWorkoutSets", "Exercises", "Workouts"}
	before := map[string]int{}
	for _, tb := range tables {
		before[tb] = count(t, first, `SELECT count(*) FROM `+tb)
	}
	schemaBefore := schemaOf(t, first)
	first.Close()

	second := InitDB(path)
	defer second.Close()

	if v := userVersion(t, second); v != 1 {
		t.Fatalf("user_version = %d, want 1", v)
	}
	for _, tb := range tables {
		if n := count(t, second, `SELECT count(*) FROM `+tb); n != before[tb] {
			t.Fatalf("%s rows = %d, was %d", tb, n, before[tb])
		}
	}
	if got := schemaOf(t, second); got != schemaBefore {
		t.Fatalf("schema changed on second start:\n%s\n---\n%s", schemaBefore, got)
	}
}

func schemaOf(t *testing.T, db *sql.DB) string {
	t.Helper()
	rows, err := db.Query(`SELECT name, sql FROM sqlite_master
		WHERE tbl_name IN ('CompletedWorkouts', 'CompletedWorkoutExercises', 'CompletedWorkoutSets')
		AND sql IS NOT NULL ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var name, ddl string
		if err := rows.Scan(&name, &ddl); err != nil {
			t.Fatal(err)
		}
		b.WriteString(name + ": " + strings.Join(strings.Fields(ddl), " ") + "\n")
	}
	return b.String()
}

func TestNewDatabaseReachesSameSchema(t *testing.T) {
	legacyPath := filepath.Join(t.TempDir(), "legacy.db")
	seedLegacy(t, legacyPath)
	migrated := InitDB(legacyPath)
	defer migrated.Close()

	fresh := InitDB(filepath.Join(t.TempDir(), "fresh.db"))
	defer fresh.Close()

	if v := userVersion(t, fresh); v != 1 {
		t.Fatalf("fresh user_version = %d, want 1", v)
	}
	want, got := schemaOf(t, migrated), schemaOf(t, fresh)
	if want != got {
		t.Fatalf("schemas differ:\nmigrated:\n%s\nfresh:\n%s", want, got)
	}
	if !strings.Contains(got, "CompletedWorkoutSets") || strings.Contains(got, "REFERENCES Workouts") {
		t.Fatalf("unexpected schema:\n%s", got)
	}
}

func TestEveryPooledConnectionEnforcesForeignKeys(t *testing.T) {
	db := InitDB(filepath.Join(t.TempDir(), "pool.db"))
	defer db.Close()

	const n = 8
	ctx := context.Background()
	conns := make([]*sql.Conn, n)
	for i := range conns {
		c, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		conns[i] = c
	}

	var wg sync.WaitGroup
	results := make([]int, n)
	errs := make([]error, n)
	for i, c := range conns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = c.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&results[i])
		}()
	}
	wg.Wait()
	for i, c := range conns {
		c.Close()
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if results[i] != 1 {
			t.Fatalf("connection %d: foreign_keys = %d, want 1", i, results[i])
		}
	}
}

func TestWithForeignKeysDSN(t *testing.T) {
	if got := withForeignKeys("a.db"); got != "a.db?_pragma=foreign_keys(1)" {
		t.Fatalf("got %q", got)
	}
	if got := withForeignKeys("file:a.db?cache=shared"); got != "file:a.db?cache=shared&_pragma=foreign_keys(1)" {
		t.Fatalf("got %q", got)
	}
}

func TestMigrateRollsBackOnForeignKeyViolation(t *testing.T) {
	db := InitDB(filepath.Join(t.TempDir(), "fk.db"))
	defer db.Close()

	bad := migrationStep{
		version: 2,
		tables:  []string{"Broken"},
		apply: func(ctx context.Context, tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `
				CREATE TABLE Broken (id TEXT PRIMARY KEY, profile_id TEXT REFERENCES UserProfiles(id));
				INSERT INTO Broken (id, profile_id) VALUES ('b1', 'no-such-profile')`)
			return err
		},
	}
	if err := migrate(db, append(append([]migrationStep{}, migrations...), bad)); err == nil {
		t.Fatal("expected a foreign key violation error")
	}

	if v := userVersion(t, db); v != 1 {
		t.Fatalf("user_version = %d, want 1", v)
	}
	if n := count(t, db, `SELECT count(*) FROM sqlite_master WHERE name = 'Broken'`); n != 0 {
		t.Fatal("failed step was not rolled back")
	}

	ctx := context.Background()
	for i := 0; i < 3; i++ {
		c, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var fk int
		if err := c.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil {
			t.Fatal(err)
		}
		c.Close()
		if fk != 1 {
			t.Fatalf("foreign_keys = %d after failed migration, want 1", fk)
		}
	}
}

func TestMigrateIgnoresOrphansOutsideStepTables(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	seedLegacy(t, path) // holds an orphan Exercises row
	db := InitDB(path)
	defer db.Close()

	if v := userVersion(t, db); v != 1 {
		t.Fatalf("user_version = %d, want 1", v)
	}
}
