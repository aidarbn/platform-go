package admin_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/aidarbn/platform-go/kit/adminx"
	"github.com/aidarbn/platform-go/kit/logx"
	"github.com/aidarbn/platform-go/kit/modules/admin"
	"github.com/aidarbn/platform-go/kit/modules/postgres"
	"github.com/aidarbn/platform-go/kit/modules/settings"
	"github.com/aidarbn/platform-go/kit/pgdb"
	"github.com/aidarbn/platform-go/kit/platform"
	"github.com/aidarbn/platform-go/kit/settingsx"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_TEST_URL")
	if dsn == "" {
		t.Skip("DATABASE_TEST_URL is not set")
	}
	pool, err := pgdb.Open(context.Background(), pgdb.Config{URL: dsn})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := admin.EnsureSchema(context.Background(), pool); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}
	// Running it twice must be harmless: every start of the service does it.
	if err := admin.EnsureSchema(context.Background(), pool); err != nil {
		t.Fatalf("second EnsureSchema: %v", err)
	}
	return pool
}

// A table made by a release with one time codes still has totp_secret and totp_counter.
// The columns stay, so a rolled back release keeps working, and this release must work
// on such a table too.
func TestRepositoriesOnTableWithOneTimeCodeColumns(t *testing.T) {
	ctx := context.Background()
	base := testPool(t)
	schema := fmt.Sprintf("admin_legacy_%d", time.Now().UnixNano())
	if _, err := base.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() { _, _ = base.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE") })

	dsn := os.Getenv("DATABASE_TEST_URL")
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	pool, err := pgdb.Open(ctx, pgdb.Config{URL: dsn + sep + "search_path=" + schema})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `CREATE TABLE platform_admin_users (
	id            bigserial   PRIMARY KEY,
	email         text        NOT NULL UNIQUE,
	password_hash text        NOT NULL,
	totp_secret   text        NOT NULL DEFAULT '',
	totp_counter  bigint      NOT NULL DEFAULT 0,
	roles         text[]      NOT NULL DEFAULT '{}',
	disabled      boolean     NOT NULL DEFAULT false,
	created_at    timestamptz NOT NULL DEFAULT now(),
	last_login_at timestamptz
)`); err != nil {
		t.Fatalf("old table: %v", err)
	}
	if err := admin.EnsureSchema(ctx, pool); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	users := admin.NewUserRepo(pool)
	created, err := users.Create(ctx, adminx.User{Email: "old@example.com", PasswordHash: "hash", Roles: []string{"support"}})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	created.Disabled = true
	if err := users.Update(ctx, created); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got, err := users.ByEmail(ctx, "old@example.com"); err != nil || !got.Disabled {
		t.Fatalf("ByEmail = %+v, %v", got, err)
	}
}

// The PostgreSQL repositories must behave exactly like the in memory ones the HTTP
// tests run on.
func TestRepositoriesWithRealDatabase(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	users, sessions, audit := admin.NewUserRepo(pool), admin.NewSessionRepo(pool), admin.NewAuditRepo(pool)

	email := fmt.Sprintf("repo-%d@Example.com", time.Now().UnixNano())
	created, err := users.Create(ctx, adminx.User{Email: email, PasswordHash: "hash", Roles: []string{"support"}})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { _ = users.Delete(context.Background(), created.ID) })

	if created.ID == 0 || created.Email != strings.ToLower(email) || !created.LastLoginAt.IsZero() {
		t.Errorf("created = %+v", created)
	}
	if _, err := users.Create(ctx, adminx.User{Email: email, PasswordHash: "hash"}); err == nil {
		t.Error("a duplicate address was accepted")
	}

	got, err := users.ByEmail(ctx, strings.ToUpper(email))
	if err != nil || got.ID != created.ID || len(got.Roles) != 1 {
		t.Fatalf("ByEmail = %+v, %v", got, err)
	}

	got.Roles = []string{"support", "billing"}
	got.Disabled = true
	got.LastLoginAt = time.Now().UTC().Truncate(time.Microsecond)
	if err := users.Update(ctx, got); err != nil {
		t.Fatalf("Update: %v", err)
	}
	again, err := users.ByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("ByID: %v", err)
	}
	if !again.Disabled || len(again.Roles) != 2 || !again.LastLoginAt.Equal(got.LastLoginAt) {
		t.Errorf("after Update = %+v", again)
	}

	if _, err := users.ByID(ctx, -1); !errors.Is(err, adminx.ErrNoUser) {
		t.Errorf("ByID unknown: %v", err)
	}
	if err := users.Update(ctx, adminx.User{ID: -1, Email: "x@example.com"}); !errors.Is(err, adminx.ErrNoUser) {
		t.Errorf("Update unknown: %v", err)
	}

	list, err := users.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	found := false
	for _, u := range list {
		found = found || u.ID == created.ID
	}
	if !found {
		t.Error("List lacks the account")
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	live := adminx.Session{ID: "live-" + email, UserID: created.ID, CreatedAt: now, ExpiresAt: now.Add(time.Hour), IP: "10.0.0.1", UserAgent: "test"}
	stale := adminx.Session{ID: "stale-" + email, UserID: created.ID, CreatedAt: now.Add(-2 * time.Hour), ExpiresAt: now.Add(-time.Hour)}
	for _, s := range []adminx.Session{live, stale} {
		if err := sessions.Create(ctx, s); err != nil {
			t.Fatalf("session Create: %v", err)
		}
	}
	s, err := sessions.ByID(ctx, live.ID)
	if err != nil || s.UserID != created.ID || s.IP != "10.0.0.1" || !s.ExpiresAt.Equal(live.ExpiresAt) {
		t.Fatalf("session ByID = %+v, %v", s, err)
	}
	if n, err := sessions.DeleteExpired(ctx, now); err != nil || n < 1 {
		t.Errorf("DeleteExpired = %d, %v", n, err)
	}
	if _, err := sessions.ByID(ctx, stale.ID); !errors.Is(err, adminx.ErrNoSession) {
		t.Errorf("the expired session stayed: %v", err)
	}
	if err := sessions.Delete(ctx, "no-such-session"); !errors.Is(err, adminx.ErrNoSession) {
		t.Errorf("Delete unknown: %v", err)
	}

	// Deleting an account takes its sessions with it.
	if err := users.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := sessions.ByID(ctx, live.ID); !errors.Is(err, adminx.ErrNoSession) {
		t.Errorf("the session outlived its account: %v", err)
	}
	if err := users.Delete(ctx, created.ID); !errors.Is(err, adminx.ErrNoUser) {
		t.Errorf("second Delete: %v", err)
	}

	actor := "audit-" + email
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM platform_admin_audit WHERE actor = $1", actor)
	})
	for i := range 3 {
		if err := audit.Add(ctx, adminx.AuditEntry{Actor: actor, Action: fmt.Sprintf("step.%d", i), Target: "t"}); err != nil {
			t.Fatalf("audit Add: %v", err)
		}
	}
	entries, err := audit.List(ctx, 2, 0)
	if err != nil || len(entries) != 2 || entries[0].ID <= entries[1].ID {
		t.Fatalf("audit List = %+v, %v", entries, err)
	}
	older, err := audit.List(ctx, 100, entries[1].ID)
	if err != nil {
		t.Fatalf("audit List older: %v", err)
	}
	for _, e := range older {
		if e.ID >= entries[1].ID {
			t.Errorf("an entry newer than the cursor: %+v", e)
		}
	}
}

// The whole module in the platform lifecycle: the first account is created from the
// environment, it signs in over HTTP, and /health reports the panel.
func TestLifecycleWithRealDatabase(t *testing.T) {
	pool := testPool(t)
	dsn := os.Getenv("DATABASE_TEST_URL")

	email := fmt.Sprintf("boot-%d@example.com", time.Now().UnixNano())
	var existing int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM platform_admin_users").Scan(&existing); err != nil {
		t.Fatal(err)
	}
	if existing > 0 {
		t.Skip("platform_admin_users is not empty: the bootstrap account is only created on an empty table")
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM platform_admin_users WHERE email = $1", email)
		_, _ = pool.Exec(context.Background(), "DELETE FROM platform_admin_audit WHERE actor = $1", email)
	})

	// The settings table goes with its recorded version, before and after the run: a
	// version left without its table would keep the next run from creating it. Before the
	// first run the versions table does not exist, so the errors are ignored.
	dropSettings := func() {
		_, _ = pool.Exec(context.Background(), "DROP TABLE IF EXISTS platform_settings_admin_test")
		_, _ = pool.Exec(context.Background(),
			"DELETE FROM "+pgdb.SchemaVersionsTable+" WHERE owner = 'settings:platform_settings_admin_test'")
	}
	dropSettings()
	t.Cleanup(dropSettings)

	panel := admin.New(admin.Config{
		Addr: "127.0.0.1:0", Insecure: true,
		BootstrapEmail: email, BootstrapPassword: "first-password",
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	opsCh, errCh := make(chan string, 1), make(chan error, 1)
	cfg := platform.Config{
		Service: "shop-api", OpsAddr: "127.0.0.1:0", ShutdownTimeout: 5 * time.Second,
		Logger:    logx.New(logx.Options{Writer: io.Discard}),
		OnStarted: func(addr string) { opsCh <- addr },
	}
	go func() {
		// The panel comes before settings, the way generation orders them: the settings
		// pages must still appear.
		schema := settingsx.MustSchema(settingsx.Definition{
			Key: "app.maintenance", Group: "app", Name: "maintenance", Kind: settingsx.KindBool, Default: "false",
		})
		modules := []platform.Module{
			postgres.New(postgres.Config{URL: dsn}),
			panel,
			settings.New(settings.Config{Table: "platform_settings_admin_test"}, schema),
		}
		errCh <- platform.RunContext(ctx, cfg, modules, nil)
	}()

	var ops string
	select {
	case ops = <-opsCh:
	case err := <-errCh:
		t.Fatalf("Run returned before startup: %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("the application did not start")
	}

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	resp, err := client.PostForm("http://"+panel.Addr()+"/login", url.Values{"email": {email}, "password": {"first-password"}})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "shop-api") || !strings.Contains(string(body), "Overview") {
		t.Fatalf("login: %d\n%s", resp.StatusCode, body)
	}

	page, err := client.Get("http://" + panel.Addr() + "/settings")
	if err != nil {
		t.Fatalf("settings page: %v", err)
	}
	pageBody, _ := io.ReadAll(page.Body)
	page.Body.Close()
	if page.StatusCode != http.StatusOK || !strings.Contains(string(pageBody), "maintenance") {
		t.Errorf("the settings page does not show the settings: %d\n%s", page.StatusCode, pageBody)
	}

	health, err := http.Get("http://" + ops + "/health")
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	defer health.Body.Close()
	var h struct {
		Checks map[string]string `json:"checks"`
	}
	if err := json.NewDecoder(health.Body).Decode(&h); err != nil {
		t.Fatal(err)
	}
	if h.Checks["admin"] != "ok" {
		t.Errorf("health = %+v", h)
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return")
	}
}

// Step 2 on a table of version 1 with an old account: it keeps working, signs in by
// email, and the new columns are empty.
func TestSchemaStep2KeepsOldAccounts(t *testing.T) {
	ctx := context.Background()
	pool := isolatedPool(t, "admin_step2")
	if _, err := pool.Exec(ctx, `CREATE TABLE platform_admin_users (
	id            bigserial   PRIMARY KEY,
	email         text        NOT NULL UNIQUE,
	password_hash text        NOT NULL,
	roles         text[]      NOT NULL DEFAULT '{}',
	disabled      boolean     NOT NULL DEFAULT false,
	created_at    timestamptz NOT NULL DEFAULT now(),
	last_login_at timestamptz
)`); err != nil {
		t.Fatalf("old table: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO platform_admin_users (email, password_hash, roles) VALUES ('admin@oiapp.kz', 'hash', '{admin}')`); err != nil {
		t.Fatalf("old row: %v", err)
	}
	if err := admin.EnsureSchema(ctx, pool); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	users := admin.NewUserRepo(pool)
	old, err := users.ByEmail(ctx, "Admin@oiapp.kz")
	if err != nil || old.Phone != "" || old.Username != "" || !old.DeletedAt.IsZero() {
		t.Fatalf("old account = %+v, %v", old, err)
	}
	// The old account gets its username the way /users does it: an update.
	old.Username = "superadmin"
	if err := users.Update(ctx, old); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, err := users.(adminx.LoginRepo).ByLogin(ctx, "superadmin")
	if err != nil || got.ID != old.ID || got.Email != "admin@oiapp.kz" {
		t.Fatalf("ByLogin = %+v, %v", got, err)
	}
}

func isolatedPool(t *testing.T, prefix string) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	base := testPool(t)
	schema := fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	if _, err := base.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() { _, _ = base.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE") })

	dsn := os.Getenv("DATABASE_TEST_URL")
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	pool, err := pgdb.Open(ctx, pgdb.Config{URL: dsn + sep + "search_path=" + schema})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// The three logins: lookup by each, uniqueness among live accounts only, the CHECK, and
// a deleted account gone from every read.
func TestLoginsWithRealDatabase(t *testing.T) {
	ctx := context.Background()
	pool := isolatedPool(t, "admin_logins")
	if err := admin.EnsureSchema(ctx, pool); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}
	repo := admin.NewUserRepo(pool)
	byLogin := repo.(adminx.LoginRepo)

	a, err := repo.Create(ctx, adminx.User{Email: "a@example.com", Phone: "+77011234567", Username: "alice", PasswordHash: "h"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	for _, login := range []string{"a@example.com", "A@Example.com", "+7 (701) 123-45-67", "87011234567", "alice", "ALICE"} {
		if got, err := byLogin.ByLogin(ctx, login); err != nil || got.ID != a.ID {
			t.Errorf("ByLogin(%q) = %+v, %v", login, got, err)
		}
	}
	for _, login := range []string{"", "nobody", "x@example.com", "+79990000000", "!!"} {
		if _, err := byLogin.ByLogin(ctx, login); !errors.Is(err, adminx.ErrNoUser) {
			t.Errorf("ByLogin(%q): %v", login, err)
		}
	}

	// Two accounts may have no email, phone or username at the same time: '' is not unique.
	b, err := repo.Create(ctx, adminx.User{Username: "bob", PasswordHash: "h"})
	if err != nil {
		t.Fatalf("Create bob: %v", err)
	}
	if _, err := repo.Create(ctx, adminx.User{Phone: "+77019999999", PasswordHash: "h"}); err != nil {
		t.Fatalf("Create phone only: %v", err)
	}

	// A duplicate of any field among live accounts.
	for name, u := range map[string]adminx.User{
		"email":    {Email: "a@example.com", PasswordHash: "h"},
		"phone":    {Phone: "+77011234567", PasswordHash: "h"},
		"username": {Username: "alice", PasswordHash: "h"},
	} {
		if _, err := repo.Create(ctx, u); !errors.Is(err, adminx.ErrLoginTaken) {
			t.Errorf("duplicate %s: %v", name, err)
		}
	}
	b.Username = "alice"
	if err := repo.Update(ctx, b); !errors.Is(err, adminx.ErrLoginTaken) {
		t.Errorf("Update to a taken username: %v", err)
	}

	// The CHECK: not a single login.
	if _, err := repo.Create(ctx, adminx.User{PasswordHash: "h"}); !errors.Is(err, adminx.ErrNoLogin) {
		t.Errorf("Create without logins: %v", err)
	}
	b.Username = ""
	if err := repo.Update(ctx, b); !errors.Is(err, adminx.ErrNoLogin) {
		t.Errorf("Update without logins: %v", err)
	}

	// A deleted account is invisible and frees its logins.
	if err := repo.Delete(ctx, a.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.ByID(ctx, a.ID); !errors.Is(err, adminx.ErrNoUser) {
		t.Errorf("ByID deleted: %v", err)
	}
	if _, err := repo.ByEmail(ctx, "a@example.com"); !errors.Is(err, adminx.ErrNoUser) {
		t.Errorf("ByEmail deleted: %v", err)
	}
	if _, err := byLogin.ByLogin(ctx, "alice"); !errors.Is(err, adminx.ErrNoUser) {
		t.Errorf("ByLogin deleted: %v", err)
	}
	list, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, u := range list {
		if u.ID == a.ID {
			t.Error("List has the deleted account")
		}
	}
	var disabled bool
	var deleted *time.Time
	if err := pool.QueryRow(ctx, "SELECT disabled, deleted_at FROM platform_admin_users WHERE id = $1", a.ID).Scan(&disabled, &deleted); err != nil || !disabled || deleted == nil {
		t.Errorf("the row of the deleted account: disabled=%v deleted=%v err=%v", disabled, deleted, err)
	}
	if err := repo.Update(ctx, a); !errors.Is(err, adminx.ErrNoUser) {
		t.Errorf("Update deleted: %v", err)
	}
	if _, err := repo.Create(ctx, adminx.User{Email: "a@example.com", Phone: "+77011234567", Username: "alice", PasswordHash: "h"}); err != nil {
		t.Errorf("the logins of a deleted account stayed taken: %v", err)
	}
}
