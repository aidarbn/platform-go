package adminx

import (
	"context"
	"errors"
	"regexp"
	"strings"
)

// ErrNoLogin is returned when an account would have no email, phone or username.
var ErrNoLogin = errors.New("an account needs an email, a phone or a username")

// ErrLoginTaken is returned when an email, phone or username belongs to another account.
var ErrLoginTaken = errors.New("the login is taken")

// ErrBadEmail, ErrBadPhone and ErrBadUsername are returned for a value of the wrong shape.
var (
	ErrBadEmail    = errors.New("bad email")
	ErrBadPhone    = errors.New("bad phone")
	ErrBadUsername = errors.New("bad username")
)

var usernameRe = regexp.MustCompile(`^[a-z][a-z0-9._-]{2,31}$`)

// LoginRepo is an optional part of UserRepo: a lookup by any of the three logins. A
// repository without it is searched by email only, as before.
type LoginRepo interface {
	ByLogin(ctx context.Context, login string) (User, error)
}

// NewAccount describes an account to create. At least one of Email, Phone and
// Username is required.
type NewAccount struct {
	Email    string
	Phone    string
	Username string
	Password string
	Roles    []string
}

// Name is how the account is shown in the audit log, the header and the logs: the
// username, else the email, else the phone.
func (u User) Name() string {
	switch {
	case u.Username != "":
		return u.Username
	case u.Email != "":
		return u.Email
	default:
		return u.Phone
	}
}

// NormalizePhone returns the stored form of a phone: "+" and 10 to 15 digits. Spaces,
// dashes and brackets are dropped, and 8 followed by 10 digits means +7. An empty
// string stays empty.
func NormalizePhone(phone string) (string, error) {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return "", nil
	}
	plus := strings.HasPrefix(phone, "+")
	phone = strings.TrimPrefix(phone, "+")
	var digits strings.Builder
	for _, r := range phone {
		switch {
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
		case r == ' ' || r == '-' || r == '(' || r == ')':
		default:
			return "", ErrBadPhone
		}
	}
	d := digits.String()
	if !plus && len(d) == 11 && d[0] == '8' {
		d = "7" + d[1:]
	}
	if len(d) < 10 || len(d) > 15 {
		return "", ErrBadPhone
	}
	return "+" + d, nil
}

// NormalizeUsername returns the stored form of a username: lower case, a letter first,
// then letters, digits, dot, dash and underscore, 3 to 32 characters. An empty string
// stays empty.
func NormalizeUsername(username string) (string, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" {
		return "", nil
	}
	if !usernameRe.MatchString(username) {
		return "", ErrBadUsername
	}
	return username, nil
}

// normalizeEmailStrict is NormalizeEmail that also rejects a value without "@", since
// the login form tells an email from the other logins by it.
func normalizeEmailStrict(email string) (string, error) {
	email = NormalizeEmail(email)
	if email != "" && !strings.Contains(email, "@") {
		return "", ErrBadEmail
	}
	return email, nil
}

// LoginKind is what a typed login is.
type LoginKind int

// The kinds of login.
const (
	LoginEmail LoginKind = iota + 1
	LoginUsername
	LoginPhone
)

// ParseLogin tells which of the three a login is and returns its stored form. The
// formats do not overlap: an "@" is an email, a letter first is a username, the rest
// is a phone.
func ParseLogin(login string) (LoginKind, string, error) {
	login = strings.TrimSpace(login)
	switch {
	case login == "":
		return 0, "", ErrNoLogin
	case strings.Contains(login, "@"):
		v, err := normalizeEmailStrict(login)
		return LoginEmail, v, err
	case isLetter(login[0]):
		v, err := NormalizeUsername(login)
		return LoginUsername, v, err
	default:
		v, err := NormalizePhone(login)
		return LoginPhone, v, err
	}
}

func isLetter(b byte) bool { return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') }

// normalizeLogins validates the three logins of an account.
func normalizeLogins(email, phone, username string) (string, string, string, error) {
	email, err := normalizeEmailStrict(email)
	if err != nil {
		return "", "", "", err
	}
	if phone, err = NormalizePhone(phone); err != nil {
		return "", "", "", err
	}
	if username, err = NormalizeUsername(username); err != nil {
		return "", "", "", err
	}
	if email == "" && phone == "" && username == "" {
		return "", "", "", ErrNoLogin
	}
	return email, phone, username, nil
}
