package adminx

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// DefaultSessionTTL is how long a session lives.
const DefaultSessionTTL = 12 * time.Hour

// Auth is the sign in of the admin panel: it checks the password and issues sessions.
type Auth struct {
	users    UserRepo
	sessions SessionRepo
	ttl      time.Duration

	// Now is the clock. Tests replace it; production leaves it alone.
	Now func() time.Time
}

// NewAuth creates the service. A zero ttl means DefaultSessionTTL.
func NewAuth(users UserRepo, sessions SessionRepo, ttl time.Duration) *Auth {
	if ttl <= 0 {
		ttl = DefaultSessionTTL
	}
	return &Auth{users: users, sessions: sessions, ttl: ttl, Now: time.Now}
}

func (a *Auth) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

// Login checks the credentials and returns the token for the cookie.
//
// The login is an email, a phone or a username. An unknown login and a wrong password
// give the same error, so the answer does not tell whether an account exists.
func (a *Auth) Login(ctx context.Context, login, password, ip, userAgent string) (string, error) {
	user, err := a.findByLogin(ctx, login)
	switch {
	case errors.Is(err, ErrNoUser):
		return "", ErrWrongPassword
	case err != nil:
		return "", err
	}
	if user.Disabled {
		return "", ErrUserDisabled
	}
	if err := VerifyPassword(user.PasswordHash, password); err != nil {
		return "", err
	}

	now := a.now()
	user.LastLoginAt = now
	if err := a.users.Update(ctx, user); err != nil {
		return "", err
	}

	token, id, err := NewSessionToken()
	if err != nil {
		return "", err
	}
	session := Session{
		ID:        id,
		UserID:    user.ID,
		CreatedAt: now,
		ExpiresAt: now.Add(a.ttl),
		IP:        ip,
		UserAgent: userAgent,
	}
	if err := a.sessions.Create(ctx, session); err != nil {
		return "", err
	}
	return token, nil
}

// Session returns the signed in user for a token. An expired session is deleted, so a
// stale cookie does not keep a row alive.
func (a *Auth) Session(ctx context.Context, token string) (User, Session, error) {
	if token == "" {
		return User{}, Session{}, ErrNoSession
	}

	session, err := a.sessions.ByID(ctx, SessionID(token))
	if err != nil {
		return User{}, Session{}, err
	}
	if !session.ExpiresAt.After(a.now()) {
		if err := a.sessions.Delete(ctx, session.ID); err != nil {
			return User{}, Session{}, err
		}
		return User{}, Session{}, ErrSessionExpired
	}

	user, err := a.users.ByID(ctx, session.UserID)
	if err != nil {
		return User{}, Session{}, err
	}
	// An account disabled while signed in loses access at once.
	if user.Disabled {
		if err := a.sessions.DeleteByUser(ctx, user.ID); err != nil {
			return User{}, Session{}, err
		}
		return User{}, Session{}, ErrUserDisabled
	}
	return user, session, nil
}

// Logout revokes one session.
func (a *Auth) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	err := a.sessions.Delete(ctx, SessionID(token))
	if errors.Is(err, ErrNoSession) {
		return nil
	}
	return err
}

// CreateUser adds an account.
func (a *Auth) CreateUser(ctx context.Context, email, password string, roles []string) (User, error) {
	email = NormalizeEmail(email)
	if email == "" {
		return User{}, errors.New("an empty address")
	}

	hash, err := HashPassword(password)
	if err != nil {
		return User{}, err
	}

	return a.users.Create(ctx, User{
		Email:        email,
		PasswordHash: hash,
		Roles:        roles,
		CreatedAt:    a.now(),
	})
}

// SetPassword changes a password and revokes every session of that user: after a
// password change the old browsers must sign in again.
func (a *Auth) SetPassword(ctx context.Context, id int64, password string) error {
	user, err := a.users.ByID(ctx, id)
	if err != nil {
		return err
	}
	if user.PasswordHash, err = HashPassword(password); err != nil {
		return err
	}
	if err := a.users.Update(ctx, user); err != nil {
		return err
	}
	return a.sessions.DeleteByUser(ctx, id)
}

// Cleanup deletes the sessions that have expired.
func (a *Auth) Cleanup(ctx context.Context) (int, error) {
	n, err := a.sessions.DeleteExpired(ctx, a.now())
	if err != nil {
		return 0, fmt.Errorf("adminx: clean up sessions: %w", err)
	}
	return n, nil
}

func (a *Auth) findByLogin(ctx context.Context, login string) (User, error) {
	if repo, ok := a.users.(LoginRepo); ok {
		_, value, err := ParseLogin(login)
		if err != nil {
			return User{}, ErrNoUser
		}
		return repo.ByLogin(ctx, value)
	}
	return a.users.ByEmail(ctx, NormalizeEmail(login))
}

// CreateAccount adds an account with any of an email, a phone and a username; at least
// one is required.
func (a *Auth) CreateAccount(ctx context.Context, acc NewAccount) (User, error) {
	email, phone, username, err := normalizeLogins(acc.Email, acc.Phone, acc.Username)
	if err != nil {
		return User{}, err
	}
	hash, err := HashPassword(acc.Password)
	if err != nil {
		return User{}, err
	}
	return a.users.Create(ctx, User{
		Email:        email,
		Phone:        phone,
		Username:     username,
		PasswordHash: hash,
		Roles:        acc.Roles,
		CreatedAt:    a.now(),
	})
}

// UpdateLogins replaces the email, phone and username of an account; at least one must
// stay.
func (a *Auth) UpdateLogins(ctx context.Context, id int64, email, phone, username string) error {
	email, phone, username, err := normalizeLogins(email, phone, username)
	if err != nil {
		return err
	}
	user, err := a.users.ByID(ctx, id)
	if err != nil {
		return err
	}
	user.Email, user.Phone, user.Username = email, phone, username
	return a.users.Update(ctx, user)
}

// UpdateAccount replaces the logins and the roles of an account in one write, so a
// failure leaves both as they were. The caller checks that the roles are allowed.
func (a *Auth) UpdateAccount(ctx context.Context, id int64, email, phone, username string, roles []string) error {
	email, phone, username, err := normalizeLogins(email, phone, username)
	if err != nil {
		return err
	}
	user, err := a.users.ByID(ctx, id)
	if err != nil {
		return err
	}
	user.Email, user.Phone, user.Username, user.Roles = email, phone, username, roles
	return a.users.Update(ctx, user)
}
