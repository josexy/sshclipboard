package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/plugins/sqlite"
)

// requireSQLite is storetest.RequireSQLite, which this package's tests
// can't import.
func requireSQLite(t *testing.T) {
	t.Helper()
	if err := sqlite.Load(); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("the SQLite native library is unavailable: %v", err)
		}
		t.Skipf("skipping: the SQLite native library is unavailable: %v", err)
	}
}

func openApp(t *testing.T) *Store {
	t.Helper()
	requireSQLite(t)
	st, err := Open(context.Background(), filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestSchemaV1Objects(t *testing.T) {
	st := openApp(t)
	ctx := context.Background()
	if v, _ := st.SchemaVersion(ctx); v != 1 {
		t.Errorf("schema version %d, want 1", v)
	}
	rows, err := st.db.Query(ctx, "SELECT type, name FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' ORDER BY type, name")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows.Values {
		got = append(got, str(r[0])+" "+str(r[1]))
	}
	want := []string{
		"index history_capture_id", "index history_captured_at", "index history_status", "index rules_position",
		"table counters", "table history", "table known_hosts", "table naming", "table profiles", "table rules",
		"table settings",
	}
	if !slices.Equal(got, want) {
		t.Errorf("schema objects\n got %q\nwant %q", got, want)
	}

	fk := func(table string) map[string]string {
		rows, err := st.db.Query(ctx, "SELECT \"table\", on_delete FROM pragma_foreign_key_list(?)", table)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		for _, r := range rows.Values {
			m[str(r[0])] = str(r[1])
		}
		return m
	}
	if got := fk("history"); got["profiles"] != "SET NULL" {
		t.Errorf("history → profiles on delete %q, want SET NULL", got["profiles"])
	}
	if got := fk("counters"); got["profiles"] != "CASCADE" {
		t.Errorf("counters → profiles on delete %q, want CASCADE", got["profiles"])
	}
}

func TestSchemaV1Checks(t *testing.T) {
	st := openApp(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) error {
		_, err := st.db.Execute(ctx, sql, args...)
		return err
	}
	const profile = `INSERT INTO profiles (name, host, port, username, auth_method, conflict_policy, file_mode,
		copy_separator, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0)`
	if err := exec(profile, "ok", "h", 22, "u", "password", "rename", nil, " "); err != nil {
		t.Fatalf("a valid profile was rejected: %v", err)
	}
	const proxy = `INSERT INTO profiles (name, host, username, auth_method, proxy_type, proxy_port,
		created_at, updated_at) VALUES (?, 'h', 'u', 'password', ?, ?, 0, 0)`
	if err := exec(proxy, "proxied", "socks5", 1080); err != nil {
		t.Fatalf("a valid proxy was rejected: %v", err)
	}
	const history = `INSERT INTO history (capture_id, captured_at, "trigger", kind, original_name, action, status)
		VALUES ('c', 0, ?, ?, 'n', ?, ?)`
	if err := exec(history, "auto", "image", "upload", "queued"); err != nil {
		t.Fatalf("a valid history row was rejected: %v", err)
	}

	bad := []struct {
		name string
		sql  string
		args []any
	}{
		{"auth method", profile, []any{"a", "h", 22, "u", "kerberos", "rename", nil, " "}},
		{"port 0", profile, []any{"b", "h", 0, "u", "password", "rename", nil, " "}},
		{"port 70000", profile, []any{"c", "h", 70000, "u", "password", "rename", nil, " "}},
		{"empty host", profile, []any{"d", " ", 22, "u", "password", "rename", nil, " "}},
		{"conflict policy", profile, []any{"e", "h", 22, "u", "password", "replace", nil, " "}},
		{"file mode", profile, []any{"f", "h", 22, "u", "password", "rename", 0o10000, " "}},
		{"separator", profile, []any{"g", "h", 22, "u", "password", "rename", nil, ","}},
		{"proxy type", proxy, []any{"p1", "http", 1080}},
		{"proxy port 0", proxy, []any{"p2", "socks5", 0}},
		{"proxy port 70000", proxy, []any{"p3", "none", 70000}},
		{"rule action", "INSERT INTO rules (position, name, action) VALUES (1, 'r', 'delete')", nil},
		{"rule conditions", "INSERT INTO rules (position, name, action, conditions) VALUES (1, 'r', 'skip', '{')", nil},
		{"naming kind", "INSERT INTO naming (kind, template) VALUES ('video', 'x')", nil},
		{"settings json", "INSERT INTO settings (key, value) VALUES ('k', 'not json')", nil},
		{"history trigger", history, []any{"hotkey", "image", "upload", "queued"}},
		{"history kind", history, []any{"auto", "folder", "upload", "queued"}},
		{"history action", history, []any{"auto", "image", "maybe", "queued"}},
		{"history status", history, []any{"auto", "image", "upload", "done"}},
	}
	for _, b := range bad {
		err := exec(b.sql, b.args...)
		var se *sqlite.Error
		if !errors.As(err, &se) || se.Code != 19 /* SQLITE_CONSTRAINT */ {
			t.Errorf("%s: got %v, want a constraint error", b.name, err)
		}
	}
	if err := exec(profile, "OK", "h", 22, "u", "password", "rename", nil, " "); err == nil {
		t.Error("profile names must be unique, case-insensitively")
	}
}

func TestFreshDatabaseHasExactlyTheDefaults(t *testing.T) {
	st := openApp(t)
	ctx := context.Background()

	// Settings: every key, with the spec's values.
	rows, err := st.db.Query(ctx, "SELECT key, value FROM settings ORDER BY key")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]any{}
	for _, r := range rows.Values {
		var v any
		if err := json.Unmarshal([]byte(str(r[1])), &v); err != nil {
			t.Fatal(err)
		}
		got[str(r[0])] = v
	}
	want := map[string]any{
		"monitoring": true, "capture_mode": "auto", "confidential_protection": true,
		"default_action": "upload", "active_profile": 0.0, "appearance": "system", "language": "system",
		"notifications": "errors", "retention_count": 1000.0, "retention_days": 30.0,
		"start_at_login": false, "start_hidden": false, "close_to_tray": true,
		"close_notice_shown": false, "hotkey": "Ctrl+Alt+U", "staging_dir": "",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("settings\n got %v\nwant %v", got, want)
	}
	s, err := st.Settings.Load(ctx)
	if err != nil || s != DefaultSettings() {
		t.Errorf("loaded settings %+v, %v", s, err)
	}

	// Naming templates per kind.
	naming, err := st.Naming.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rows, _ = st.db.Query(ctx, "SELECT count(*) FROM naming")
	wantNaming := []Naming{
		{Kind: KindImage, Template: "screenshot_{datetime}.{ext}"},
		{Kind: KindFile, Template: "{name}.{ext}"},
		{Kind: KindText, Template: "clip_{datetime}.{ext}"},
	}
	if i64(rows.Values[0][0]) != 3 || !reflect.DeepEqual(naming, wantNaming) {
		t.Errorf("naming %+v (%v rows)", naming, rows.Values[0][0])
	}

	// "Skip text" then "Skip large files"; the default action is upload.
	rules, err := st.Rules.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 2 {
		t.Fatalf("rules %+v", rules)
	}
	r0, r1 := rules[0], rules[1]
	if r0.Name != "Skip text" || !r0.Enabled || r0.Action != ActionSkip ||
		!reflect.DeepEqual(r0.Conditions, Conditions{Kinds: []Kind{KindText}}) {
		t.Errorf("first rule %+v", r0)
	}
	if r1.Name != "Skip large files" || !r1.Enabled || r1.Action != ActionSkip ||
		!reflect.DeepEqual(r1.Conditions.Kinds, []Kind{KindFile}) || r1.Conditions.MinSize == nil ||
		*r1.Conditions.MinSize != 100*MB || r1.Conditions.MaxSize != nil || r1.DirOverride != "" {
		t.Errorf("second rule %+v", r1)
	}

	// No profiles, known hosts, counters, or history.
	for _, table := range []string{"profiles", "known_hosts", "counters", "history"} {
		rows, err := st.db.Query(ctx, "SELECT count(*) FROM "+table)
		if err != nil || i64(rows.Values[0][0]) != 0 {
			t.Errorf("%s has %v rows, %v", table, rows.Values, err)
		}
	}
}

func TestMissingOrUnknownLanguage(t *testing.T) {
	st := openApp(t)
	ctx := context.Background()
	if err := st.Settings.Set(ctx, KeyAppearance, AppearanceDark); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"DELETE FROM settings WHERE key = 'language'",
		`INSERT INTO settings (key,value) VALUES ('language', '"fr"')`,
		"UPDATE settings SET value = '42' WHERE key = 'language'",
	} {
		if _, err := st.db.Execute(ctx, stmt); err != nil {
			t.Fatal(err)
		}
		got, err := st.Settings.Load(ctx)
		if err != nil || got.Language != LanguageSystem || got.Appearance != AppearanceDark {
			t.Fatalf("%s: %+v, %v", stmt, got, err)
		}
	}
}

// diskFull fails every write, as SQLite does when the disk is full.
type diskFull struct{ conn }

var errFull = &sqlite.Error{Code: 13, ExtendedCode: 13, Message: "database or disk is full"}

func (d diskFull) Execute(ctx context.Context, sql string, args ...any) (sqlite.Result, error) {
	return sqlite.Result{}, errFull
}

func (d diskFull) Transaction(ctx context.Context, s []sqlite.Statement) ([]sqlite.Result, error) {
	return nil, errFull
}

func (d diskFull) Query(ctx context.Context, sql string, args ...any) (sqlite.Rows, error) {
	if strings.HasPrefix(strings.TrimSpace(sql), "SELECT") {
		return d.conn.Query(ctx, sql, args...)
	}
	return sqlite.Rows{}, errFull
}

// Spec "Write fails": the error is returned and nothing changes.
func TestWriteFailureChangesNothing(t *testing.T) {
	st := openApp(t)
	ctx := context.Background()
	before, _ := st.Rules.List(ctx)
	st.db = diskFull{st.db}
	if _, err := st.Rules.Create(ctx, Rule{Name: "x", Enabled: true, Action: ActionSkip}); !errors.Is(err, errFull) {
		t.Errorf("create: %v", err)
	}
	changed := before[0]
	changed.Name = "renamed"
	if err := st.Rules.Update(ctx, changed); !errors.Is(err, errFull) {
		t.Errorf("update: %v", err)
	}
	if err := st.Settings.Set(ctx, KeyStartAtLogin, true); !errors.Is(err, errFull) {
		t.Errorf("setting: %v", err)
	}
	if err := st.Settings.Set(ctx, KeyLanguage, LanguageChinese); !errors.Is(err, errFull) {
		t.Errorf("language: %v", err)
	}
	after, err := st.Rules.List(ctx)
	if err != nil || len(after) != len(before) || after[0].Name != before[0].Name {
		t.Errorf("rules changed: %+v", after)
	}
	if s, err := st.Settings.Load(ctx); err != nil || s.StartAtLogin || s.Language != LanguageSystem {
		t.Error("a failed setting took effect")
	}
}
