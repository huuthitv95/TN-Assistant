package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed migrations/001_initial.sql migrations/002_runtime_tables.sql migrations/003_email_auth.sql migrations/004_external_identities.sql
var migrationFiles embed.FS

const latestMigrationVersion = 4

var migrationPlan = []struct {
	version int
	file    string
}{
	{1, "migrations/001_initial.sql"},
	{2, "migrations/002_runtime_tables.sql"},
	{3, "migrations/003_email_auth.sql"},
	{4, "migrations/004_external_identities.sql"},
}

// requiredSchemaColumns is intentionally kept in code rather than inferred from
// the migration files. A database can claim a migration version while having a
// partially-created or manually altered table; maintenance operations must not
// treat that database as supported merely because schema_migrations looks right.
var requiredSchemaColumns = map[string][]string{
	"schema_migrations":      {"version", "applied_at"},
	"users":                  {"id", "username", "name", "role", "password_hash", "device_limit", "created_at", "email", "email_verified"},
	"devices":                {"id", "user_id", "name", "created_at"},
	"sessions":               {"id", "user_id", "device_id", "access_hash", "refresh_hash", "family", "access_expires", "refresh_expires", "revoked"},
	"settings":               {"user_id", "data"},
	"records":                {"kind", "id", "owner", "data", "created_at"},
	"activation_codes":       {"code", "product_id", "remaining", "expires_at", "created_at"},
	"redemptions":            {"code", "user_id", "entitlement_id"},
	"payments":               {"id", "user_id", "product_id", "status", "amount", "currency", "duration_days", "created_at"},
	"payment_events":         {"event_id", "order_id", "status", "created_at"},
	"entitlements":           {"id", "user_id", "product_id", "source", "starts_at", "expires_at"},
	"link_codes":             {"code", "user_id", "device_id", "status", "expires_at", "linked_user_id", "source"},
	"speech_provider_checks": {"kind", "provider", "last_success_utc"},
	"deepgram_usage":         {"month_utc", "audio_ms"},
	"azure_tts_usage":        {"month_utc", "chars"},
	"managed_roads":          {"id", "kind", "latitude", "longitude", "data"},
	"managed_road_index":     {"id", "min_lat", "max_lat", "min_lon", "max_lon"},
	"external_identities":    {"provider", "subject", "user_id", "email", "created_at"},
}

type Object = map[string]any
type Config struct {
	DBPath, Addr, AdminUser, AdminPassword, ProviderFile, WebhookSecret, PublicURL, StaticDir, DownloadDir string
	RuntimeMode                                                                                            string
	AccessTTL                                                                                              time.Duration
	GoogleJWKSURL                                                                                          string
	GoogleClientID                                                                                         string
}
type Server struct {
	db                     *sql.DB
	cfg                    Config
	aiMu                   sync.Mutex
	locationMu             sync.Mutex
	privateLocations       map[string]privateLocationRequest
	privateLocationReplies map[string]privateLocationReply
	callAPIWorkers         chan struct{}
	zaloMu                 sync.Mutex
	zaloPending            map[string]*zaloAttempt
	weatherMu              sync.Mutex
	weatherCache           map[string]weatherCacheEntry
	weatherBase            string
}

func ident() string {
	b := make([]byte, 24)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func hash(s string) string          { b := sha256.Sum256([]byte(s)); return hex.EncodeToString(b[:]) }
func now() string                   { return time.Now().UTC().Format(time.RFC3339Nano) }
func str(m Object, k string) string { s, _ := m[k].(string); return s }
func integer(m Object, k string, def int) int {
	if v, ok := m[k].(float64); ok {
		return int(v)
	}
	if v, ok := m[k].(int); ok {
		return v
	}
	return def
}
func jsonText(v any) string { b, _ := json.Marshal(v); return string(b) }
func openServer(c Config) (*Server, error) {
	if c.RuntimeMode != "" && c.RuntimeMode != "independent" {
		return nil, errors.New("TN_RUNTIME_MODE must be independent")
	}
	if c.DBPath == "" {
		c.DBPath = "data/tn-assistant.db"
	}
	if c.AccessTTL == 0 {
		c.AccessTTL = 15 * time.Minute
	}
	if c.AdminUser == "" {
		c.AdminUser = "admin"
	}
	if c.Addr == "" {
		c.Addr = "127.0.0.1:8080"
	}
	if c.PublicURL == "" {
		c.PublicURL = "http://" + c.Addr
	}
	if e := os.MkdirAll(filepath.Dir(c.DBPath), 0700); e != nil {
		return nil, e
	}
	db, e := sql.Open("sqlite", c.DBPath)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	s := &Server{db: db, cfg: c, weatherCache: map[string]weatherCacheEntry{}, weatherBase: "https://api.met.no/weatherapi/locationforecast/2.0/compact"}
	if e = s.migrate(); e != nil {
		db.Close()
		return nil, e
	}
	if e = s.initializeIndependentRuntime(); e != nil {
		db.Close()
		return nil, e
	}
	return s, nil
}

type schemaQueryer interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

func readMigrationHistory(db schemaQueryer) ([]int, error) {
	rows, err := db.Query("SELECT version FROM schema_migrations ORDER BY version")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	history := []int{}
	for rows.Next() {
		var version int
		if err = rows.Scan(&version); err != nil {
			return nil, err
		}
		history = append(history, version)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return history, nil
}

func validateMigrationHistory(history []int, expectedVersion int) error {
	if expectedVersion < 0 || len(history) != expectedVersion {
		return errors.New("database schema migration history is invalid")
	}
	for index, version := range history {
		if version != index+1 {
			return errors.New("database schema migration history is invalid")
		}
	}
	return nil
}

func schemaTableColumns(db schemaQueryer, table string) (map[string]struct{}, error) {
	rows, err := db.Query(`PRAGMA table_info("` + strings.ReplaceAll(table, `"`, `""`) + `")`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns := map[string]struct{}{}
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err = rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return nil, err
		}
		columns[name] = struct{}{}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(columns) == 0 {
		return nil, fmt.Errorf("required schema table %q is missing", table)
	}
	return columns, nil
}

func schemaTableSQL(db schemaQueryer, table string) (string, error) {
	rows, err := db.Query("SELECT sql FROM sqlite_master WHERE type='table' AND name=?", table)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	if !rows.Next() {
		if err = rows.Err(); err != nil {
			return "", err
		}
		return "", fmt.Errorf("required schema table %q is missing", table)
	}
	var definition sql.NullString
	if err = rows.Scan(&definition); err != nil {
		return "", err
	}
	if !definition.Valid {
		return "", fmt.Errorf("required schema table %q has no definition", table)
	}
	return definition.String, nil
}

func validateManagedRoadIndex(db schemaQueryer) error {
	definition, err := schemaTableSQL(db, "managed_road_index")
	if err != nil {
		return err
	}
	normalized := strings.ToLower(strings.Join(strings.Fields(definition), " "))
	if !strings.HasPrefix(normalized, "create virtual table ") || !strings.Contains(normalized, " using rtree") {
		return errors.New("managed_road_index must be a SQLite RTree virtual table")
	}
	for _, shadow := range []string{
		"managed_road_index_node",
		"managed_road_index_rowid",
		"managed_road_index_parent",
	} {
		var present int
		if err = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", shadow).Scan(&present); err != nil {
			return err
		}
		if present != 1 {
			return fmt.Errorf("managed_road_index shadow table %q is missing", shadow)
		}
	}
	return nil
}

func validateSchemaShape(db schemaQueryer, expectedVersion int) error {
	for table, required := range requiredSchemaColumns {
		if expectedVersion < 2 {
			switch table {
			case "speech_provider_checks", "deepgram_usage", "azure_tts_usage", "managed_roads", "managed_road_index":
				continue
			}
		}
		// External identities arrive with migration 004.
		if expectedVersion < 4 && table == "external_identities" {
			continue
		}
		columns, columnErr := schemaTableColumns(db, table)
		if columnErr != nil {
			return columnErr
		}
		for _, column := range required {
			// Email columns arrive with migration 003; a database still at
			// version 1 or 2 validates without them mid-upgrade.
			if expectedVersion < 3 && table == "users" && (column == "email" || column == "email_verified") {
				continue
			}
			// External identities arrive with migration 004.
			if expectedVersion < 4 && table == "external_identities" {
				continue
			}
			if _, ok := columns[column]; !ok {
				return fmt.Errorf("required schema table %q is missing column %q", table, column)
			}
		}
	}
	if expectedVersion >= 2 {
		if err := validateManagedRoadIndex(db); err != nil {
			return err
		}
	}
	return nil
}

func validateSupportedSchema(db *sql.DB, expectedVersion int) error {
	if expectedVersion < 1 || expectedVersion > latestMigrationVersion {
		return errors.New("database schema version is unsupported")
	}
	history, err := readMigrationHistory(db)
	if err != nil {
		return err
	}
	if err = validateMigrationHistory(history, expectedVersion); err != nil {
		return err
	}
	return validateSchemaShape(db, expectedVersion)
}

func (s *Server) migrate() error {
	_, err := s.db.Exec("PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON; PRAGMA busy_timeout=10000; CREATE TABLE IF NOT EXISTS schema_migrations(version INTEGER PRIMARY KEY,applied_at TEXT NOT NULL)")
	if err != nil {
		return err
	}
	history, err := readMigrationHistory(s.db)
	if err != nil {
		return err
	}
	version := 0
	if len(history) > 0 {
		version = history[len(history)-1]
	}
	if version > latestMigrationVersion {
		return errors.New("database schema is newer than this server")
	}
	if err = validateMigrationHistory(history, version); err != nil {
		return err
	}
	for _, migration := range migrationPlan {
		if migration.version <= version {
			continue
		}
		sqlText, readErr := migrationFiles.ReadFile(migration.file)
		if readErr != nil {
			return readErr
		}
		tx, beginErr := s.db.Begin()
		if beginErr != nil {
			return beginErr
		}
		if _, beginErr = tx.Exec(string(sqlText)); beginErr == nil {
			beginErr = validateSchemaShape(tx, migration.version)
		}
		if beginErr == nil {
			_, beginErr = tx.Exec("INSERT INTO schema_migrations(version,applied_at) VALUES(?,?)", migration.version, now())
		}
		if beginErr == nil {
			beginErr = tx.Commit()
		} else {
			_ = tx.Rollback()
		}
		if beginErr != nil {
			return fmt.Errorf("apply migration %03d: %w", migration.version, beginErr)
		}
		version = migration.version
	}
	if err = validateSupportedSchema(s.db, latestMigrationVersion); err != nil {
		return fmt.Errorf("validate database schema: %w", err)
	}

	if s.cfg.AdminPassword != "" {
		var n int
		s.db.QueryRow("SELECT count(*) FROM users WHERE username=?", s.cfg.AdminUser).Scan(&n)
		if n == 0 {
			if !validPasswordLength(s.cfg.AdminPassword) {
				return errors.New("TN_ADMIN_PASSWORD must contain at least 10 characters")
			}
			p, e := bcrypt.GenerateFromPassword([]byte(s.cfg.AdminPassword), 12)
			if e != nil {
				return e
			}
			_, e = s.db.Exec("INSERT INTO users(id,username,name,role,password_hash,created_at) VALUES(?,?,?,?,?,?)", ident(), s.cfg.AdminUser, "Administrator", "admin", string(p), now())
			if e != nil {
				return e
			}
		}
	}
	s.db.Exec(`INSERT OR IGNORE INTO records VALUES('products','premium-month','','{"id":"premium-month","name":"Premium — sandbox","description":"Sản phẩm thử nghiệm, không thu tiền thật","price":49000,"currency":"VND","duration_days":30,"features":["premium"]}',?)`, now())
	return nil
}
func (s *Server) record(kind, id string) (Object, error) {
	var b string
	e := s.db.QueryRow("SELECT data FROM records WHERE kind=? AND id=?", kind, id).Scan(&b)
	if e != nil {
		return nil, e
	}
	var m Object
	e = json.Unmarshal([]byte(b), &m)
	return m, e
}
func (s *Server) put(kind, id, owner string, m Object) error {
	m["id"] = id
	_, e := s.db.Exec("INSERT INTO records(kind,id,owner,data,created_at) VALUES(?,?,?,?,?) ON CONFLICT(kind,id) DO UPDATE SET owner=excluded.owner,data=excluded.data", kind, id, owner, jsonText(m), now())
	return e
}
func (s *Server) list(kind, owner, q string) ([]Object, error) {
	query := "SELECT data FROM records WHERE kind=?"
	args := []any{kind}
	if owner != "" {
		query += " AND owner=?"
		args = append(args, owner)
	}
	query += " ORDER BY created_at DESC LIMIT 500"
	rows, e := s.db.Query(query, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Object{}
	for rows.Next() {
		var b string
		rows.Scan(&b)
		if q != "" && !strings.Contains(strings.ToLower(b), strings.ToLower(q)) {
			continue
		}
		var m Object
		if json.Unmarshal([]byte(b), &m) == nil {
			out = append(out, m)
		}
	}
	return out, rows.Err()
}

type Principal struct {
	User      Object
	Device    Object
	SessionID string
}

func (s *Server) user(id string) (Object, error) {
	m := Object{}
	var username sql.NullString
	var name, role string
	var limit int
	e := s.db.QueryRow("SELECT username,name,role,device_limit FROM users WHERE id=?", id).Scan(&username, &name, &role, &limit)
	if e != nil {
		return nil, e
	}
	m["id"] = id
	m["username"] = username.String
	m["name"] = name
	m["role"] = role
	m["device_limit"] = limit
	return m, nil
}
func (s *Server) tokens(tx *sql.Tx, uid, did, family string) (Object, error) {
	a, r := ident(), ident()
	if family == "" {
		family = ident()
	}
	id := ident()
	var dev any
	if did != "" {
		dev = did
	}
	_, e := tx.Exec("INSERT INTO sessions(id,user_id,device_id,access_hash,refresh_hash,family,access_expires,refresh_expires) VALUES(?,?,?,?,?,?,?,?)", id, uid, dev, hash(a), hash(r), family, time.Now().Add(s.cfg.AccessTTL).Unix(), time.Now().Add(30*24*time.Hour).Unix())
	if e != nil {
		return nil, e
	}
	return Object{"access_token": a, "refresh_token": r, "expires_in": int(s.cfg.AccessTTL.Seconds()), "user": Object{"id": uid}, "device": Object{"id": did}}, nil
}
func (s *Server) hydrateTokens(m Object) Object {
	uid := str(m["user"].(Object), "id")
	u, _ := s.user(uid)
	m["user"] = u
	did := str(m["device"].(Object), "id")
	if did != "" {
		var name string
		s.db.QueryRow("SELECT name FROM devices WHERE id=?", did).Scan(&name)
		m["device"] = Object{"id": did, "name": name}
	}
	return m
}
func (s *Server) authenticate(token string) (*Principal, error) {
	var id, uid, did string
	var dev sql.NullString
	e := s.db.QueryRow("SELECT id,user_id,device_id FROM sessions WHERE access_hash=? AND revoked=0 AND access_expires>?", hash(token), time.Now().Unix()).Scan(&id, &uid, &dev)
	if e != nil {
		return nil, e
	}
	u, e := s.user(uid)
	if e != nil {
		return nil, e
	}
	did = dev.String
	d := Object{"id": did}
	if did != "" {
		var name string
		if e = s.db.QueryRow("SELECT name FROM devices WHERE id=? AND user_id=?", did, uid).Scan(&name); e != nil {
			return nil, e
		}
		d["name"] = name
	}
	return &Principal{u, d, id}, nil
}
func (s *Server) entitlements(uid string) []Object {
	clock := time.Now().UTC()
	rows, e := s.db.Query("SELECT id,product_id,source,starts_at,expires_at FROM entitlements WHERE user_id=?", uid)
	if e != nil {
		return []Object{}
	}
	defer rows.Close()
	out := []Object{}
	for rows.Next() {
		var id, product, source, start, end string
		if rows.Scan(&id, &product, &source, &start, &end) != nil {
			continue
		}
		if strings.HasPrefix(source, "local-admin:") && source != "local-admin:"+uid {
			continue
		}
		startsAt, startsErr := time.Parse(time.RFC3339Nano, start)
		expiresAt, expiresErr := time.Parse(time.RFC3339Nano, end)
		// Entitlement timestamps are authorization input. Never let SQLite's
		// lexical comparison treat malformed dates as an active grant.
		if startsErr != nil || expiresErr != nil || startsAt.After(clock) || !expiresAt.After(clock) {
			continue
		}
		out = append(out, Object{"id": id, "product_id": product, "source": source, "starts_at": start, "expires_at": end})
	}
	return out
}
func (s *Server) backup(path string) error {
	if _, e := os.Stat(path); e == nil {
		return errors.New("backup destination exists")
	}
	abs, e := filepath.Abs(path)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(abs), 0700); e != nil {
		return e
	}
	_, e = s.db.ExecContext(context.Background(), "VACUUM INTO ?", abs)
	return e
}
func restoreDB(source, dest string) error {
	if _, e := os.Stat(dest); !os.IsNotExist(e) {
		return fmt.Errorf("restore requires a new destination; existing DB is never overwritten")
	}
	db, e := sql.Open("sqlite", "file:"+filepath.ToSlash(source)+"?mode=ro")
	if e != nil {
		return e
	}
	defer db.Close()
	var check string
	if e = db.QueryRow("PRAGMA integrity_check").Scan(&check); e != nil || check != "ok" {
		return errors.New("backup integrity check failed")
	}
	if e = os.MkdirAll(filepath.Dir(dest), 0700); e != nil {
		return e
	}
	_, e = db.Exec("VACUUM INTO ?", dest)
	return e
}
