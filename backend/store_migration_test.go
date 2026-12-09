package main

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func makeVersionOneDatabase(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "migration.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	migration, err := migrationFiles.ReadFile("migrations/001_initial.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(string(migration)); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO schema_migrations(version,applied_at) VALUES(1,?)", now()); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func migrationHistory(t *testing.T, db *sql.DB) []int {
	t.Helper()
	history, err := readMigrationHistory(db)
	if err != nil {
		t.Fatal(err)
	}
	return history
}

func TestFreshDatabaseAppliesAllMigrationsAndCreatesManagedIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fresh.db")
	s, err := openServer(Config{DBPath: path})
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	if got := migrationHistory(t, s.db); len(got) != latestMigrationVersion {
		t.Fatalf("migration history = %v, want [1..%d]", got, latestMigrationVersion)
	}
	for i, v := range migrationHistory(t, s.db) {
		if v != i+1 {
			t.Fatalf("migration history = %v, want sequential from 1", migrationHistory(t, s.db))
		}
	}
	if err = validateSupportedSchema(s.db, latestMigrationVersion); err != nil {
		t.Fatal(err)
	}
}

func TestVersionOneDatabaseUpgradePreservesDataAndBackfillsManagedIndex(t *testing.T) {
	path := makeVersionOneDatabase(t)
	seed, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = seed.Exec("INSERT INTO records(kind,id,owner,data,created_at) VALUES('fixture','preserved','owner','{}',?)", now()); err != nil {
		seed.Close()
		t.Fatal(err)
	}
	if _, err = seed.Exec(`CREATE TABLE managed_roads (rowid INTEGER PRIMARY KEY,id TEXT NOT NULL UNIQUE,kind TEXT NOT NULL,latitude REAL NOT NULL,longitude REAL NOT NULL,data TEXT NOT NULL)`); err != nil {
		seed.Close()
		t.Fatal(err)
	}
	if _, err = seed.Exec(`INSERT INTO managed_roads(id,kind,latitude,longitude,data) VALUES('road-1','road',10.1,106.2,'{"id":"road-1"}')`); err != nil {
		seed.Close()
		t.Fatal(err)
	}
	if err = seed.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := openServer(Config{DBPath: path})
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	var data string
	if err = s.db.QueryRow("SELECT data FROM records WHERE kind='fixture' AND id='preserved'").Scan(&data); err != nil || data != "{}" {
		t.Fatalf("preserved record = %q, err=%v", data, err)
	}
	var count int
	if err = s.db.QueryRow("SELECT count(*) FROM managed_road_index idx JOIN managed_roads roads ON roads.rowid=idx.id WHERE roads.id='road-1'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("managed index count = %d, err=%v", count, err)
	}
	if got := migrationHistory(t, s.db); len(got) != latestMigrationVersion {
		t.Fatalf("migration history = %v, want [1..%d]", got, latestMigrationVersion)
	}
}

func TestAlreadyVersionTwoDatabaseDoesNotReapplyMigrations(t *testing.T) {
	path := makeVersionOneDatabase(t)
	s, err := openServer(Config{DBPath: path})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("INSERT INTO deepgram_usage(month_utc,audio_ms) VALUES('fixture',7)"); err != nil {
		s.db.Close()
		t.Fatal(err)
	}
	if err = s.db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := openServer(Config{DBPath: path})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.db.Close()
	var used int
	if err = reopened.db.QueryRow("SELECT audio_ms FROM deepgram_usage WHERE month_utc='fixture'").Scan(&used); err != nil || used != 7 {
		t.Fatalf("existing v2 data = %d, err=%v", used, err)
	}
}

func TestMigrationRejectsFutureAndMalformedHistory(t *testing.T) {
	for name, history := range map[string][]int{
		"future":    {3},
		"malformed": {2},
		"gap":       {1, 3},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name+".db")
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = db.Exec("CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY,applied_at TEXT NOT NULL)"); err != nil {
				db.Close()
				t.Fatal(err)
			}
			for _, version := range history {
				if _, err = db.Exec("INSERT INTO schema_migrations(version,applied_at) VALUES(?,?)", version, now()); err != nil {
					db.Close()
					t.Fatal(err)
				}
			}
			if err = db.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err = openServer(Config{DBPath: path}); err == nil {
				t.Fatal("invalid migration history was accepted")
			}
		})
	}
}

func TestFailedMigrationRollsBackDDLAndMigrationRecord(t *testing.T) {
	path := makeVersionOneDatabase(t)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("CREATE TABLE managed_roads(id TEXT PRIMARY KEY)"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO managed_roads(id) VALUES('preserved')"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = openServer(Config{DBPath: path}); err == nil {
		t.Fatal("malformed migration was accepted")
	}

	check, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	if got := migrationHistory(t, check); len(got) != 1 || got[0] != 1 {
		t.Fatalf("history after failed migration = %v, want [1]", got)
	}
	for _, table := range []string{"speech_provider_checks", "deepgram_usage", "azure_tts_usage", "managed_road_index"} {
		var count int
		if err = check.QueryRow("SELECT count(*) FROM sqlite_master WHERE name=?", table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("failed migration left table %q", table)
		}
	}
	var preserved string
	if err = check.QueryRow("SELECT id FROM managed_roads").Scan(&preserved); err != nil || preserved != "preserved" {
		t.Fatalf("existing malformed table was not preserved: %q, err=%v", preserved, err)
	}
}

func TestMigrationRejectsOrdinaryManagedRoadIndexTable(t *testing.T) {
	path := makeVersionOneDatabase(t)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`CREATE TABLE managed_road_index(id INTEGER, min_lat REAL, max_lat REAL, min_lon REAL, max_lon REAL)`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = openServer(Config{DBPath: path}); err == nil {
		t.Fatal("ordinary managed-road index table was accepted")
	}

	check, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	if got := migrationHistory(t, check); len(got) != 1 || got[0] != 1 {
		t.Fatalf("history after rejected index = %v, want [1]", got)
	}
	var tableType string
	if err = check.QueryRow("SELECT type FROM sqlite_master WHERE name='managed_road_index'").Scan(&tableType); err != nil {
		t.Fatal(err)
	}
	if tableType != "table" {
		t.Fatalf("ordinary index table type = %q, want table", tableType)
	}
}
