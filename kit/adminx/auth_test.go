package adminx_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/aidarbn/platform-go/kit/adminx"
)

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := adminx.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	if err := adminx.VerifyPassword(hash, "correct horse battery staple"); err != nil {
		t.Errorf("VerifyPassword: %v", err)
	}
	if err := adminx.VerifyPassword(hash, "correct horse battery stapl"); !errors.Is(err, adminx.ErrWrongPassword) {
		t.Errorf("a wrong password gave %v", err)
	}
	if !strings.HasPrefix(hash, "pbkdf2-sha256$600000$") {
		t.Errorf("hash = %q", hash)
	}
}

// The salt is random, so the same password hashes differently every time.
func TestPasswordHashesDiffer(t *testing.T) {
	first, err := adminx.HashPassword("secret")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	second, err := adminx.HashPassword("secret")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if first == second {
		t.Error("two hashes of one password are identical")
	}
	if err := adminx.VerifyPassword(second, "secret"); err != nil {
		t.Errorf("VerifyPassword: %v", err)
	}
}

func TestPasswordRejectsEmpty(t *testing.T) {
	if _, err := adminx.HashPassword(""); err == nil {
		t.Fatal("an empty password was accepted")
	}
}

// The iteration count is read from the hash, so hashes made with other parameters keep
// working after the recommendation changes.
func TestVerifyPasswordReadsStoredParameters(t *testing.T) {
	cases := map[string]string{
		"not a hash":      "hunter2",
		"unknown scheme":  "bcrypt$10$abc$def",
		"bad iterations":  "pbkdf2-sha256$many$YWJj$ZGVm",
		"zero iterations": "pbkdf2-sha256$0$YWJj$ZGVm",
		"bad base64 salt": "pbkdf2-sha256$1000$!!!$ZGVm",
		"bad base64 key":  "pbkdf2-sha256$1000$YWJj$!!!",
		"too few fields":  "pbkdf2-sha256$1000$YWJj",
	}
	for name, hash := range cases {
		t.Run(name, func(t *testing.T) {
			err := adminx.VerifyPassword(hash, "secret")
			if err == nil || errors.Is(err, adminx.ErrWrongPassword) {
				t.Fatalf("err = %v, want a format error", err)
			}
		})
	}
}

// RFC 6238 test vector: the secret "12345678901234567890" at 59 seconds.

func TestNormalizePhone(t *testing.T) {
	tests := []struct {
		in, want string
		bad      bool
	}{
		{in: "", want: ""},
		{in: "+7 (701) 123-45-67", want: "+77011234567"},
		{in: "87011234567", want: "+77011234567"},
		{in: "77011234567", want: "+77011234567"},
		{in: "7011234567", want: "+7011234567"},
		{in: "+1 202 555 0143", want: "+12025550143"},
		{in: "12345", bad: true},
		{in: "+1234567890123456", bad: true},
		{in: "70112x4567", bad: true},
	}
	for _, tt := range tests {
		got, err := adminx.NormalizePhone(tt.in)
		if tt.bad != (err != nil) || got != tt.want {
			t.Errorf("NormalizePhone(%q) = %q, %v", tt.in, got, err)
		}
	}
}

func TestNormalizeUsername(t *testing.T) {
	tests := []struct {
		in, want string
		bad      bool
	}{
		{in: "", want: ""},
		{in: " SuperAdmin ", want: "superadmin"},
		{in: "a.b-c_1", want: "a.b-c_1"},
		{in: "ab", bad: true},
		{in: "1abc", bad: true},
		{in: "has space", bad: true},
		{in: strings.Repeat("a", 33), bad: true},
	}
	for _, tt := range tests {
		got, err := adminx.NormalizeUsername(tt.in)
		if tt.bad != (err != nil) || got != tt.want {
			t.Errorf("NormalizeUsername(%q) = %q, %v", tt.in, got, err)
		}
	}
}

func TestParseLogin(t *testing.T) {
	tests := []struct {
		in    string
		kind  adminx.LoginKind
		value string
		bad   bool
	}{
		{in: " Admin@Example.com ", kind: adminx.LoginEmail, value: "admin@example.com"},
		{in: "SuperAdmin", kind: adminx.LoginUsername, value: "superadmin"},
		{in: "8 701 123 45 67", kind: adminx.LoginPhone, value: "+77011234567"},
		{in: "+77011234567", kind: adminx.LoginPhone, value: "+77011234567"},
		{in: "", bad: true},
		{in: "12", bad: true},
		{in: "a b", bad: true},
	}
	for _, tt := range tests {
		kind, value, err := adminx.ParseLogin(tt.in)
		if tt.bad {
			if err == nil {
				t.Errorf("ParseLogin(%q) accepted", tt.in)
			}
			continue
		}
		if err != nil || kind != tt.kind || value != tt.value {
			t.Errorf("ParseLogin(%q) = %v, %q, %v", tt.in, kind, value, err)
		}
	}
}

func TestUserName(t *testing.T) {
	tests := []struct {
		u    adminx.User
		want string
	}{
		{adminx.User{Email: "a@b.c", Phone: "+7701", Username: "root"}, "root"},
		{adminx.User{Email: "a@b.c", Phone: "+7701"}, "a@b.c"},
		{adminx.User{Phone: "+77011234567"}, "+77011234567"},
	}
	for _, tt := range tests {
		if got := tt.u.Name(); got != tt.want {
			t.Errorf("Name() = %q, want %q", got, tt.want)
		}
	}
}
