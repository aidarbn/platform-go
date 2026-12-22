package admin

import "testing"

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
