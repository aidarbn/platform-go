package admin

import (
	"strings"
	"testing"
	"time"
)

func TestHumanTime(t *testing.T) {
	now := time.Date(2026, 12, 22, 15, 0, 0, 0, time.UTC)
	cases := []struct {
		at   time.Time
		lang string
		want string
	}{
		{time.Date(2026, 12, 22, 14, 2, 0, 0, time.UTC), "ru", "сегодня, 14:02"},
		{time.Date(2026, 12, 21, 18, 20, 0, 0, time.UTC), "ru", "вчера, 18:20"},
		{time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC), "ru", "12 дек"},
		{time.Date(2025, 12, 12, 9, 0, 0, 0, time.UTC), "ru", "12 дек 2025"},
		{time.Time{}, "ru", "ещё не входил"},
		{time.Date(2026, 12, 22, 14, 2, 0, 0, time.UTC), "en", "today, 14:02"},
		{time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC), "en", "12 Dec"},
		{time.Time{}, "en", "never signed in"},
	}
	for _, c := range cases {
		if got := humanTime(now, c.at, c.lang); got != c.want {
			t.Errorf("humanTime(%v, %s) = %q, want %q", c.at, c.lang, got, c.want)
		}
	}
}

func TestInitials(t *testing.T) {
	for in, want := range map[string]string{
		"Айдар Бекенов":     "АБ",
		"admin@example.com": "AD",
		"ivan":              "IV",
		"  ":                "?",
		"a.b@x.kz":          "AB",
	} {
		if got := initials(in); got != want {
			t.Errorf("initials(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLogoText(t *testing.T) {
	if got := logoText("", "dămdala"); got != "D" {
		t.Errorf("got %q", got)
	}
	if got := logoText("GBO", "x"); got != "GBO" {
		t.Errorf("got %q", got)
	}
	if got := logoText("", "—"); got != "A" {
		t.Errorf("got %q", got)
	}
}

func TestMenuScrollbarIsThinAndDark(t *testing.T) {
	for _, want := range []string{"scrollbar-width: thin", "scrollbar-color: var(--side-2)", ".side nav::-webkit-scrollbar-thumb"} {
		if !strings.Contains(pageSrc, want) {
			t.Errorf("menu css lacks %q", want)
		}
	}
}
