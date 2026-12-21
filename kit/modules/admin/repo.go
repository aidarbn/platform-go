package admin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/aidarbn/platform-go/kit/adminx"
	"github.com/aidarbn/platform-go/kit/pgdb"
)

// Table names of the admin panel. They are platform state rather than project data, so
// the module owns them instead of the project migrations.
const (
	usersTable    = "platform_admin_users"
	sessionsTable = "platform_admin_sessions"
	auditTable    = "platform_admin_audit"
)

// EnsureSchema brings the tables of the admin panel to the current version.
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	if err := pgdb.MigrateSchema(ctx, pool, "admin", schemaSteps); err != nil {
		return fmt.Errorf("admin: %w", err)
	}
	return nil
}

// schemaSteps are the versions of the admin tables. Version 1 is the schema releases
// before versioning created, so it keeps IF NOT EXISTS; later steps only append.
var schemaSteps = []pgdb.SchemaStep{{Version: 1, Statements: []string{
	`CREATE TABLE IF NOT EXISTS ` + usersTable + ` (
	id            bigserial   PRIMARY KEY,
	email         text        NOT NULL UNIQUE,
	password_hash text        NOT NULL,
	roles         text[]      NOT NULL DEFAULT '{}',
	disabled      boolean     NOT NULL DEFAULT false,
	created_at    timestamptz NOT NULL DEFAULT now(),
	last_login_at timestamptz
)`,
	`CREATE TABLE IF NOT EXISTS ` + sessionsTable + ` (
	id         text        PRIMARY KEY,
	user_id    bigint      NOT NULL REFERENCES ` + usersTable + `(id) ON DELETE CASCADE,
	created_at timestamptz NOT NULL,
	expires_at timestamptz NOT NULL,
	ip         text        NOT NULL DEFAULT '',
	user_agent text        NOT NULL DEFAULT ''
)`,
	`CREATE INDEX IF NOT EXISTS ` + sessionsTable + `_user_id_idx ON ` + sessionsTable + ` (user_id)`,
	`CREATE INDEX IF NOT EXISTS ` + sessionsTable + `_expires_at_idx ON ` + sessionsTable + ` (expires_at)`,
	`CREATE TABLE IF NOT EXISTS ` + auditTable + ` (
	id      bigserial   PRIMARY KEY,
	at      timestamptz NOT NULL DEFAULT now(),
	actor   text        NOT NULL,
	action  text        NOT NULL,
	target  text        NOT NULL DEFAULT '',
	details text        NOT NULL DEFAULT '',
	ip      text        NOT NULL DEFAULT ''
)`,
}}, {Version: 2, Statements: []string{
	// An account has an email, a phone and a username, any of them, at least one. An
	// empty one is '' and not NULL, so the release before can still read the rows. A
	// deleted account keeps its row: its logins are free again.
	`ALTER TABLE ` + usersTable + ` ADD COLUMN phone text NOT NULL DEFAULT ''`,
	`ALTER TABLE ` + usersTable + ` ADD COLUMN username text NOT NULL DEFAULT ''`,
	`ALTER TABLE ` + usersTable + ` ADD COLUMN deleted_at timestamptz`,
	`ALTER TABLE ` + usersTable + ` DROP CONSTRAINT IF EXISTS ` + usersTable + `_email_key`,
	`CREATE UNIQUE INDEX ` + usersTable + `_email_live_idx ON ` + usersTable + ` (email) WHERE deleted_at IS NULL AND email <> ''`,
	`CREATE UNIQUE INDEX ` + usersTable + `_phone_live_idx ON ` + usersTable + ` (phone) WHERE deleted_at IS NULL AND phone <> ''`,
	`CREATE UNIQUE INDEX ` + usersTable + `_username_live_idx ON ` + usersTable + ` (username) WHERE deleted_at IS NULL AND username <> ''`,
	`ALTER TABLE ` + usersTable + ` ADD CONSTRAINT ` + usersTable + `_login_check CHECK (email <> '' OR phone <> '' OR username <> '')`,
}}}

// NewUserRepo returns the accounts stored in PostgreSQL.
func NewUserRepo(pool *pgxpool.Pool) adminx.UserRepo { return &userRepo{pool: pool} }

// NewSessionRepo returns the sessions stored in PostgreSQL.
func NewSessionRepo(pool *pgxpool.Pool) adminx.SessionRepo { return &sessionRepo{pool: pool} }

// NewAuditRepo returns the audit log stored in PostgreSQL.
func NewAuditRepo(pool *pgxpool.Pool) adminx.AuditRepo { return &auditRepo{pool: pool} }

type userRepo struct{ pool *pgxpool.Pool }

// Tables created by releases with one time codes still have totp_secret and
// totp_counter. The columns are left alone: they have defaults, so inserts here work,
// and an older release rolled back to keeps reading them.
const userColumns = "id, email, phone, username, password_hash, roles, disabled, created_at, last_login_at, deleted_at"

// live is the filter of every read: a deleted account is not there.
const live = " AND deleted_at IS NULL"

func scanUser(row pgx.Row) (adminx.User, error) {
	var (
		u       adminx.User
		last    *time.Time
		deleted *time.Time
	)
	err := row.Scan(&u.ID, &u.Email, &u.Phone, &u.Username, &u.PasswordHash, &u.Roles, &u.Disabled,
		&u.CreatedAt, &last, &deleted)
	if errors.Is(err, pgx.ErrNoRows) {
		return adminx.User{}, adminx.ErrNoUser
	}
	if err != nil {
		return adminx.User{}, err
	}
	if last != nil {
		u.LastLoginAt = *last
	}
	if deleted != nil {
		u.DeletedAt = *deleted
	}
	return u, nil
}

// mapErr turns a unique index violation into ErrLoginTaken and a violated CHECK into
// ErrNoLogin.
func mapErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return adminx.ErrLoginTaken
		case "23514":
			return adminx.ErrNoLogin
		}
	}
	return err
}

func (r *userRepo) ByEmail(ctx context.Context, email string) (adminx.User, error) {
	email = adminx.NormalizeEmail(email)
	if email == "" {
		return adminx.User{}, adminx.ErrNoUser
	}
	return scanUser(r.pool.QueryRow(ctx,
		"SELECT "+userColumns+" FROM "+usersTable+" WHERE email = $1"+live, email))
}

// ByLogin finds an account by its email, phone or username, whichever the login is.
func (r *userRepo) ByLogin(ctx context.Context, login string) (adminx.User, error) {
	kind, value, err := adminx.ParseLogin(login)
	if err != nil {
		return adminx.User{}, adminx.ErrNoUser
	}
	column := map[adminx.LoginKind]string{
		adminx.LoginEmail: "email", adminx.LoginPhone: "phone", adminx.LoginUsername: "username",
	}[kind]
	return scanUser(r.pool.QueryRow(ctx,
		"SELECT "+userColumns+" FROM "+usersTable+" WHERE "+column+" = $1"+live, value))
}

func (r *userRepo) ByID(ctx context.Context, id int64) (adminx.User, error) {
	return scanUser(r.pool.QueryRow(ctx,
		"SELECT "+userColumns+" FROM "+usersTable+" WHERE id = $1"+live, id))
}

func (r *userRepo) Create(ctx context.Context, u adminx.User) (adminx.User, error) {
	roles := u.Roles
	if roles == nil {
		roles = []string{}
	}
	created := u.CreatedAt
	if created.IsZero() {
		created = time.Now()
	}

	row := r.pool.QueryRow(ctx,
		"INSERT INTO "+usersTable+" (email, phone, username, password_hash, roles, disabled, created_at) "+
			"VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING "+userColumns,
		adminx.NormalizeEmail(u.Email), u.Phone, u.Username, u.PasswordHash, roles, u.Disabled, created)
	got, err := scanUser(row)
	return got, mapErr(err)
}

func (r *userRepo) Update(ctx context.Context, u adminx.User) error {
	roles := u.Roles
	if roles == nil {
		roles = []string{}
	}
	var last *time.Time
	if !u.LastLoginAt.IsZero() {
		last = &u.LastLoginAt
	}

	tag, err := r.pool.Exec(ctx,
		"UPDATE "+usersTable+" SET email = $2, phone = $3, username = $4, password_hash = $5, roles = $6, "+
			"disabled = $7, last_login_at = $8 WHERE id = $1"+live,
		u.ID, adminx.NormalizeEmail(u.Email), u.Phone, u.Username, u.PasswordHash, roles, u.Disabled, last)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return adminx.ErrNoUser
	}
	return nil
}

func (r *userRepo) List(ctx context.Context) ([]adminx.User, error) {
	rows, err := r.pool.Query(ctx, "SELECT "+userColumns+" FROM "+usersTable+
		" WHERE deleted_at IS NULL ORDER BY COALESCE(NULLIF(username, ''), NULLIF(email, ''), phone), id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []adminx.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Delete marks the account deleted and disabled (a release rolled back to does not know
// deleted_at, but it does see disabled) and removes its sessions. The row stays.
func (r *userRepo) Delete(ctx context.Context, id int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		"UPDATE "+usersTable+" SET deleted_at = now(), disabled = true WHERE id = $1"+live, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return adminx.ErrNoUser
	}
	if _, err := tx.Exec(ctx, "DELETE FROM "+sessionsTable+" WHERE user_id = $1", id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type sessionRepo struct{ pool *pgxpool.Pool }

func (r *sessionRepo) Create(ctx context.Context, s adminx.Session) error {
	_, err := r.pool.Exec(ctx,
		"INSERT INTO "+sessionsTable+" (id, user_id, created_at, expires_at, ip, user_agent) "+
			"VALUES ($1, $2, $3, $4, $5, $6)",
		s.ID, s.UserID, s.CreatedAt, s.ExpiresAt, s.IP, s.UserAgent)
	return err
}

func (r *sessionRepo) ByID(ctx context.Context, id string) (adminx.Session, error) {
	var s adminx.Session
	err := r.pool.QueryRow(ctx,
		"SELECT id, user_id, created_at, expires_at, ip, user_agent FROM "+sessionsTable+" WHERE id = $1", id).
		Scan(&s.ID, &s.UserID, &s.CreatedAt, &s.ExpiresAt, &s.IP, &s.UserAgent)
	if errors.Is(err, pgx.ErrNoRows) {
		return adminx.Session{}, adminx.ErrNoSession
	}
	if err != nil {
		return adminx.Session{}, err
	}
	return s, nil
}

func (r *sessionRepo) Delete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, "DELETE FROM "+sessionsTable+" WHERE id = $1", id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return adminx.ErrNoSession
	}
	return nil
}

func (r *sessionRepo) DeleteByUser(ctx context.Context, userID int64) error {
	_, err := r.pool.Exec(ctx, "DELETE FROM "+sessionsTable+" WHERE user_id = $1", userID)
	return err
}

func (r *sessionRepo) DeleteExpired(ctx context.Context, now time.Time) (int, error) {
	tag, err := r.pool.Exec(ctx, "DELETE FROM "+sessionsTable+" WHERE expires_at <= $1", now)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

type auditRepo struct{ pool *pgxpool.Pool }

func (r *auditRepo) Add(ctx context.Context, e adminx.AuditEntry) error {
	at := e.At
	if at.IsZero() {
		at = time.Now()
	}
	_, err := r.pool.Exec(ctx,
		"INSERT INTO "+auditTable+" (at, actor, action, target, details, ip) VALUES ($1, $2, $3, $4, $5, $6)",
		at, e.Actor, e.Action, e.Target, e.Details, e.IP)
	return err
}

func (r *auditRepo) List(ctx context.Context, limit int, before int64) ([]adminx.AuditEntry, error) {
	if limit <= 0 {
		limit = 50
	}

	sql := "SELECT id, at, actor, action, target, details, ip FROM " + auditTable
	args := []any{limit}
	if before > 0 {
		sql += " WHERE id < $2"
		args = append(args, before)
	}
	sql += " ORDER BY id DESC LIMIT $1"

	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []adminx.AuditEntry
	for rows.Next() {
		var e adminx.AuditEntry
		if err := rows.Scan(&e.ID, &e.At, &e.Actor, &e.Action, &e.Target, &e.Details, &e.IP); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
