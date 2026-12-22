package admin

import (
	"html/template"
	"sort"
)

// defaultIcon is the icon of a menu item without one, so the items line up.
const defaultIcon = "file"

// iconPaths is the built-in icon set: 24x24 outline paths, drawn in the current colour.
var iconPaths = map[string]string{
	"home":   `<path d="M3 10.5 12 3l9 7.5V21h-6v-6H9v6H3z"/>`,
	"box":    `<path d="M21 8 12 3 3 8v8l9 5 9-5z M3 8l9 5 9-5 M12 13v8"/>`,
	"alert":  `<path d="M12 3 2 21h20z M12 10v5 M12 18v.5"/>`,
	"store":  `<path d="M3 9h18l-1.5-5h-15z M4 9v11h16V9 M9 20v-6h6v6"/>`,
	"wrench": `<path d="M14.5 6.5a4 4 0 0 0 5 5L12 19a2.1 2.1 0 0 1-3-3l7.5-7.5a4 4 0 0 0-5-5z"/>`,
	"users":  `<path d="M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8z M2 21a7 7 0 0 1 14 0 M17 11a3 3 0 1 0 0-6 M22 21a6 6 0 0 0-4-5.6"/>`,
	"pin":    `<path d="M12 21s7-6.5 7-12a7 7 0 0 0-14 0c0 5.5 7 12 7 12z M12 11.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5z"/>`,
	"tag":    `<path d="M3 3h8l10 10-8 8L3 11z M7.5 7.5h.01"/>`,
	"key":    `<path d="M15 9a4 4 0 1 1-3.5 6L4 21H2v-3l6.5-6.5A4 4 0 0 1 15 9z"/>`,
	"swap":   `<path d="M4 7h14l-3-3 M20 17H6l3 3"/>`,
	"list":   `<path d="M8 6h13 M8 12h13 M8 18h13 M3 6h.01 M3 12h.01 M3 18h.01"/>`,
	"gear":   `<path d="M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-2.9 1.2V21a2 2 0 0 1-4 0v-.1a1.7 1.7 0 0 0-2.9-1.2l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1A1.7 1.7 0 0 0 3 15H3a2 2 0 0 1 0-4h.1a1.7 1.7 0 0 0 1.2-2.9l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1A1.7 1.7 0 0 0 9 3.1V3a2 2 0 0 1 4 0v.1a1.7 1.7 0 0 0 2.9 1.2l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0 1.2 2.9H21a2 2 0 0 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>`,
	"search": `<path d="M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14z M21 21l-4.3-4.3"/>`,
	"file":   `<path d="M6 3h8l5 5v13H6z M14 3v5h5"/>`,
	"chart":  `<path d="M4 20V4 M4 20h16 M8 16v-5 M12 16V8 M16 16v-3"/>`,
	"card":   `<path d="M3 6h18v12H3z M3 10h18 M7 15h3"/>`,
	"bell":   `<path d="M6 16V11a6 6 0 0 1 12 0v5l2 2H4z M10 21h4"/>`,
	"doc":    `<path d="M5 3h14v18H5z M9 8h6 M9 12h6 M9 16h4"/>`,
	"clock":  `<path d="M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18z M12 7v5l3 2"/>`,
}

// Icons returns the names of the built-in icons, sorted.
func Icons() []string {
	names := make([]string, 0, len(iconPaths))
	for n := range iconPaths {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Icon returns the inline SVG of a built-in icon, or the default icon for an unknown
// name. It uses the current text colour, so it fits any theme.
func Icon(name string) template.HTML {
	p, ok := iconPaths[name]
	if !ok {
		p = iconPaths[defaultIcon]
	}
	return template.HTML(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">` + p + `</svg>`) //nolint:gosec // static paths from the table above
}

func validIcon(name string) bool {
	if name == "" {
		return true
	}
	_, ok := iconPaths[name]
	return ok
}
