package admin

import (
	"strings"
	"unicode"
)

// initials is what an avatar shows: the first letters of two words of a name, or the
// first two letters of a single word or an email. Empty names give "?".
func initials(name string) string {
	name = strings.TrimSpace(name)
	if at := strings.IndexByte(name, '@'); at > 0 {
		name = name[:at]
	}
	words := strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	var out []rune
	switch {
	case len(words) >= 2:
		for _, w := range words[:2] {
			out = append(out, []rune(w)[0])
		}
	case len(words) == 1:
		out = []rune(words[0])
		if len(out) > 2 {
			out = out[:2]
		}
	default:
		return "?"
	}
	return strings.ToUpper(string(out))
}

// logoText is the text of the logo plate: Theme.Logo, else the first letter of the name.
func logoText(logo, name string) string {
	if logo != "" {
		return logo
	}
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return strings.ToUpper(string(r))
		}
	}
	return "A"
}
