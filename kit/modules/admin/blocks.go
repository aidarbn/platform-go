package admin

import (
	"bytes"
	"cmp"
	"fmt"
	"hash/fnv"
	"html/template"
	"io"
	"net/http"
)

// The blocks below are the ready-made parts of a page of the panel, drawn the way the
// panel draws its own pages. Every block renders through html/template, so text is
// escaped; the values that are already HTML (Table cells, Panel.Body, Field.Value) are
// template.HTML and are the project's to escape. They work with html/template and with
// templ (templ.Raw(string(b.HTML()))).

// Tone is the colour of a status or of a card icon.
type Tone int

// The tones of a status pill and of a card icon.
const (
	Neutral Tone = iota
	Good
	Bad
	Warn
)

func (t Tone) pill() string {
	switch t {
	case Good:
		return "ok"
	case Bad:
		return "no"
	case Warn:
		return "wa"
	}
	return "gr"
}

func (t Tone) css() string {
	switch t {
	case Good:
		return " good"
	case Bad:
		return " bad"
	case Warn:
		return " warn"
	}
	return ""
}

// ButtonKind is the look of a Button.
type ButtonKind int

// The looks of a button: the filled one, the outlined one, the outlined red one.
const (
	Primary ButtonKind = iota
	Ghost
	Danger
)

// Button is a link that looks like a button. A POST form is the project's own: a
// <button class="btn"> inside it.
type Button struct {
	Text  string
	Href  string
	Kind  ButtonKind
	Small bool
}

func (b Button) class() string {
	c := "btn"
	switch b.Kind {
	case Ghost:
		c += " ghost"
	case Danger:
		c += " ghost danger"
	}
	if b.Small {
		c += " sm"
	}
	return c
}

// Link is a crumb: a title and where it leads; an empty Href is plain text.
type Link struct {
	Title string
	Href  string
}

// Header is the top of a page: the title, a line under it, crumbs above it, a status
// next to the title and the buttons on the right.
type Header struct {
	Title    string
	Subtitle string
	Crumbs   []Link
	Status   *Status
	Actions  []Button
}

// Status is a coloured pill with a short text.
type Status struct {
	Text string
	Tone Tone
}

// Stat is a card with a number.
type Stat struct {
	Label string
	Value string
	Note  string
	Icon  string // a name from Icons(); empty means no icon
	Tone  Tone   // the colour of the icon
}

// Stats is a row of cards with numbers.
type Stats []Stat

// Tab is a tab of a Panel: a link, with an optional counter.
type Tab struct {
	Title  string
	Href   string
	Count  int // zero means no counter
	Active bool
}

// Search is the search field of a Panel: a GET form with one input.
type Search struct {
	Name        string
	Value       string
	Placeholder string
}

// Panel is a card with a heading row (title, tabs, search, buttons) and a body.
type Panel struct {
	Title   string
	Tabs    []Tab
	Search  *Search
	Actions []Button
	Body    template.HTML
}

// Table is a table for a Panel body: the cells are HTML, so a cell may hold a Person, a
// Status or a button.
type Table struct {
	Columns []string
	Rows    [][]template.HTML
	Empty   string // shown when there are no rows
	// Sort makes the headers of the columns that have a key clickable; nil keeps plain headers.
	Sort *TableSort
	// Filters is a second row of the head: one cell per column, HTML of the project (an input,
	// a select). An empty cell stays empty. Nil draws no row.
	Filters []template.HTML
}

// TableSort describes the sorting of a Table. The project sorts the rows itself; the table
// only draws the headers and the links.
type TableSort struct {
	Keys []string // the sort key of each column, "" for a column that does not sort
	Key  string   // the key the rows are sorted by now
	Desc bool     // the rows are sorted from the largest to the smallest
	// Href is the address of the page sorted by key in the given direction; the project keeps
	// its filters in it.
	Href func(key string, desc bool) string
}

// Pager is the line under a table: the previous and the next page and "Page N of M".
// Nothing is drawn for one page or fewer.
type Pager struct {
	Page  int // the current page, from 1
	Pages int // how many pages there are
	Href  func(page int) string
	// The texts; empty ones are English ("Back", "Forward", "Page %d of %d").
	Prev, Next, Of string
}

// Person is an avatar with initials, a name and a line under it (a phone, a login).
type Person struct {
	Name string
	Sub  string
}

// Field is one line of a Fields list.
type Field struct {
	Label string
	Value template.HTML
}

// Fields is a list of "field — value" lines.
type Fields []Field

var blockTmpl = template.Must(template.New("blocks").Funcs(template.FuncMap{
	"icon": func(name string) template.HTML { return Icon(name) },
}).Parse(`
{{define "button"}}<a class="{{.Class}}" href="{{.Button.Href}}">{{.Button.Text}}</a>{{end}}
{{define "status"}}<span class="pill {{.Pill}}">{{.Text}}</span>{{end}}
{{define "stats"}}<div class="cards">{{range .}}<div class="card"><div class="lbl">{{if .Icon}}<span class="ic{{.ToneClass}}">{{icon .Icon}}</span>{{end}}{{.Label}}</div><div class="val">{{.Value}}</div>{{with .Note}}<div class="note">{{.}}</div>{{end}}</div>{{end}}</div>{{end}}
{{define "panel"}}<div class="panel">{{if or .Title .Tabs .Search .ActionLinks}}<div class="panel-h">{{with .Title}}<h2>{{.}}</h2>{{end}}{{with .Tabs}}<div class="tabs">{{range .}}<a href="{{.Href}}"{{if .Active}} class="on"{{end}}>{{.Title}}{{if .Count}}<i>{{.Count}}</i>{{end}}</a>{{end}}</div>{{end}}<div class="sp"></div>{{with .Search}}<form class="search" method="get">{{icon "search"}}<input type="search" name="{{.Name}}" value="{{.Value}}" placeholder="{{.Placeholder}}"></form>{{end}}{{range .ActionLinks}}{{template "button" .}}{{end}}</div>{{end}}{{.Body}}</div>{{end}}
{{define "table"}}<table>{{if .Columns}}<thead><tr>{{range .Heads}}<th{{with .Aria}} aria-sort="{{.}}"{{end}}>{{if .Href}}<a class="sort" href="{{.Href}}">{{.Title}}{{with .Arrow}} <i>{{.}}</i>{{end}}</a>{{else}}{{.Title}}{{end}}</th>{{end}}</tr>{{if .Filters}}<tr class="filters">{{range .Filters}}<th>{{.}}</th>{{end}}</tr>{{end}}</thead>{{end}}<tbody>{{range .Rows}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{else}}<tr><td class="muted" colspan="{{.Span}}">{{.Empty}}</td></tr>{{end}}</tbody></table>{{end}}
{{define "pager"}}<div class="pager">{{if .PrevHref}}<a class="btn ghost sm" href="{{.PrevHref}}">{{.Prev}}</a>{{end}}<span>{{.Label}}</span>{{if .NextHref}}<a class="btn ghost sm" href="{{.NextHref}}">{{.Next}}</a>{{end}}</div>{{end}}
{{define "person"}}<div class="who"><div class="av" style="background:{{.Color}}">{{.Initials}}</div><div><b>{{.Name}}</b>{{with .Sub}}<span>{{.}}</span>{{end}}</div></div>{{end}}
{{define "fields"}}<dl class="kv">{{range .}}<dt>{{.Label}}</dt><dd>{{.Value}}</dd>{{end}}</dl>{{end}}
{{define "header"}}{{with .Crumbs}}<div class="crumbs">{{range $i, $c := .}}{{if $i}} / {{end}}{{if $c.Href}}<a href="{{$c.Href}}">{{$c.Title}}</a>{{else}}{{$c.Title}}{{end}}{{end}}</div>{{end}}<div class="top"><div><h1>{{.Title}}{{with .StatusHTML}} <span style="vertical-align:middle">{{.}}</span>{{end}}</h1>{{with .Subtitle}}<div class="sub">{{.}}</div>{{end}}</div><div class="sp"></div>{{range .ActionLinks}}{{template "button" .}}{{end}}</div>{{end}}
`))

func renderBlock(name string, data any) template.HTML {
	var buf bytes.Buffer
	if err := blockTmpl.ExecuteTemplate(&buf, name, data); err != nil {
		return template.HTML(template.HTMLEscapeString("admin: " + err.Error()))
	}
	// #nosec G203 -- the template escapes every value it prints; only HTML typed by the project passes as is.
	return template.HTML(buf.String())
}

type buttonView struct {
	Button Button
	Class  string
}

func buttonViews(bs []Button) []buttonView {
	out := make([]buttonView, len(bs))
	for i, b := range bs {
		out[i] = buttonView{Button: b, Class: b.class()}
	}
	return out
}

// HTML draws the button.
func (b Button) HTML() template.HTML {
	return renderBlock("button", buttonView{Button: b, Class: b.class()})
}

// HTML draws the status pill.
func (s Status) HTML() template.HTML {
	return renderBlock("status", struct {
		Text string
		Pill string
	}{s.Text, s.Tone.pill()})
}

type statView struct {
	Stat
	ToneClass string
}

// HTML draws the row of cards.
func (s Stats) HTML() template.HTML {
	views := make([]statView, len(s))
	for i, st := range s {
		views[i] = statView{Stat: st, ToneClass: st.Tone.css()}
	}
	return renderBlock("stats", views)
}

// HTML draws the card with its heading row and body.
func (p Panel) HTML() template.HTML {
	return renderBlock("panel", struct {
		Panel
		ActionLinks []buttonView
	}{p, buttonViews(p.Actions)})
}

// HTML draws the table.
func (t Table) HTML() template.HTML {
	heads := make([]headView, len(t.Columns))
	for i, c := range t.Columns {
		heads[i] = headView{Title: c}
		if t.Sort == nil || t.Sort.Href == nil || i >= len(t.Sort.Keys) || t.Sort.Keys[i] == "" {
			continue
		}
		key := t.Sort.Keys[i]
		if key != t.Sort.Key {
			heads[i].Href = t.Sort.Href(key, false)
			continue
		}
		heads[i].Href = t.Sort.Href(key, !t.Sort.Desc)
		heads[i].Aria, heads[i].Arrow = "ascending", "↑"
		if t.Sort.Desc {
			heads[i].Aria, heads[i].Arrow = "descending", "↓"
		}
	}
	filters := t.Filters
	for len(filters) > 0 && len(filters) < len(t.Columns) {
		filters = append(filters[:len(filters):len(filters)], "")
	}
	return renderBlock("table", struct {
		Table
		Heads   []headView
		Filters []template.HTML
		Span    int
	}{t, heads, filters, max(len(t.Columns), 1)})
}

type headView struct {
	Title, Href, Aria, Arrow string
}

// HTML draws the pager.
func (p Pager) HTML() template.HTML {
	if p.Pages <= 1 || p.Href == nil {
		return ""
	}
	page := min(max(p.Page, 1), p.Pages)
	v := struct{ PrevHref, NextHref, Prev, Next, Label string }{
		Prev: cmp.Or(p.Prev, "Back"), Next: cmp.Or(p.Next, "Forward"),
		Label: fmt.Sprintf(cmp.Or(p.Of, "Page %d of %d"), page, p.Pages),
	}
	if page > 1 {
		v.PrevHref = p.Href(page - 1)
	}
	if page < p.Pages {
		v.NextHref = p.Href(page + 1)
	}
	return renderBlock("pager", v)
}

var avatarColors = []string{"#1e5fc8", "#0f8a5f", "#b8602b", "#7a4bc2", "#0d7f9a", "#b23a68", "#5b6b7f", "#8a7a1a"}

// HTML draws the avatar with the name; the colour of the avatar depends on the name only.
func (p Person) HTML() template.HTML {
	h := fnv.New32a()
	_, _ = h.Write([]byte(p.Name))
	return renderBlock("person", struct {
		Person
		Initials string
		Color    string
	}{p, initials(p.Name), avatarColors[h.Sum32()%uint32(len(avatarColors))]})
}

// HTML draws the list.
func (f Fields) HTML() template.HTML { return renderBlock("fields", f) }

// Grid puts blocks side by side in two columns (one column on a phone).
func Grid(blocks ...template.HTML) template.HTML {
	var b bytes.Buffer
	b.WriteString(`<div class="grid2">`)
	for _, x := range blocks {
		b.WriteString(string(x))
	}
	b.WriteString(`</div>`)
	// #nosec G203 -- the blocks are HTML already.
	return template.HTML(b.String())
}

// headerHTML draws the top of a page; the panel puts it in place of the plain title.
func (h Header) headerHTML() template.HTML {
	var st template.HTML
	if h.Status != nil {
		st = h.Status.HTML()
	}
	return renderBlock("header", struct {
		Header
		StatusHTML  template.HTML
		ActionLinks []buttonView
	}{h, st, buttonViews(h.Actions)})
}

// RenderHeader draws a project page like Render, with a full header: the title, the
// line under it, crumbs, a status and buttons. The body must not repeat the title.
func RenderHeader(w http.ResponseWriter, r *http.Request, h Header, body func(w io.Writer) error) {
	s, ok := r.Context().Value(serverKey{}).(*server)
	user, _ := UserFrom(r.Context())
	if !ok {
		http.Error(w, "admin: RenderHeader is for pages registered with AddPage", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := body(&buf); err != nil {
		s.fail(w, r, fmt.Errorf("admin: page %s: %w", r.URL.Path, err))
		return
	}
	// #nosec G203 -- the body is rendered by the project's own templates, which escape it.
	s.render(w, r, user, "project", h.Title, map[string]any{"Body": template.HTML(buf.String()), "Header": h.headerHTML()})
}
