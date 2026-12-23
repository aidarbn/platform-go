package admin_test

import (
	"fmt"
	"html/template"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aidarbn/platform-go/kit/modules/admin"
)

func contains(t *testing.T, got template.HTML, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(string(got), w) {
			t.Errorf("missing %q in\n%s", w, got)
		}
	}
}

func TestStatsBlock(t *testing.T) {
	got := admin.Stats{
		{Label: "Shipped", Value: "412", Note: "all time", Icon: "box"},
		{Label: "<script>x</script>", Value: "2", Icon: "alert", Tone: admin.Bad},
		{Label: "Plain", Value: "1"},
	}.HTML()
	contains(t, got, `<div class="cards">`, `<div class="val">412</div>`, `<div class="note">all time</div>`,
		`class="ic bad"`, `class="ic"`, "&lt;script&gt;")
	if strings.Contains(string(got), "<script>") {
		t.Errorf("label not escaped: %s", got)
	}
	if strings.Count(string(got), `class="ic`) != 2 {
		t.Errorf("a card without an icon must not draw one: %s", got)
	}
}

func TestStatusTones(t *testing.T) {
	for tone, class := range map[admin.Tone]string{admin.Good: "ok", admin.Bad: "no", admin.Warn: "wa", admin.Neutral: "gr"} {
		contains(t, admin.Status{Text: "x", Tone: tone}.HTML(), `<span class="pill `+class+`">x</span>`)
	}
	contains(t, admin.Status{Text: "<b>"}.HTML(), "&lt;b&gt;")
}

func TestButtons(t *testing.T) {
	contains(t, admin.Button{Text: "Save", Href: "/s"}.HTML(), `<a class="btn" href="/s">Save</a>`)
	contains(t, admin.Button{Text: "Hide", Href: "/h", Kind: admin.Ghost, Small: true}.HTML(), `class="btn ghost sm"`)
	contains(t, admin.Button{Text: "Del", Href: "/d", Kind: admin.Danger}.HTML(), `class="btn ghost danger"`)
	got := admin.Button{Text: "x", Href: "javascript:alert(1)"}.HTML()
	if strings.Contains(string(got), "javascript:") {
		t.Errorf("unsafe href kept: %s", got)
	}
}

func TestPersonBlock(t *testing.T) {
	a := admin.Person{Name: "Yerlan Satpayev", Sub: "8 701 555 12 40"}.HTML()
	contains(t, a, `<div class="who">`, ">YS<", "<b>Yerlan Satpayev</b>", "<span>8 701 555 12 40</span>")
	b := admin.Person{Name: "Yerlan Satpayev"}.HTML()
	if !strings.Contains(string(b), "<b>Yerlan Satpayev</b></div></div>") {
		t.Errorf("no second line expected: %s", b)
	}
	// The colour depends on the name only.
	colour := func(h template.HTML) string {
		s := string(h)
		i := strings.Index(s, "background:")
		return s[i : i+len("background:#000000")]
	}
	if colour(a) != colour(admin.Person{Name: "Yerlan Satpayev", Sub: "else"}.HTML()) {
		t.Error("the avatar colour must be stable for a name")
	}
	seen := map[string]bool{}
	for i := range 30 {
		seen[colour(admin.Person{Name: fmt.Sprintf("name %d", i)}.HTML())] = true
	}
	if len(seen) < 3 {
		t.Errorf("colours do not vary: %v", seen)
	}
	contains(t, admin.Person{Name: "<script>alert(1)</script>"}.HTML(), "&lt;script&gt;")
	contains(t, admin.Person{Name: ""}.HTML(), ">?<")
}

func TestPanelAndTable(t *testing.T) {
	table := admin.Table{
		Columns: []string{"Name", "Status"},
		Rows: [][]template.HTML{
			{admin.Person{Name: "A B"}.HTML(), admin.Status{Text: "On", Tone: admin.Good}.HTML()},
		},
	}.HTML()
	contains(t, table, "<thead><tr><th>Name</th><th>Status</th></tr></thead>", `<span class="pill ok">On</span>`)

	empty := admin.Table{Columns: []string{"a", "b"}, Empty: "Nothing <here>"}.HTML()
	contains(t, empty, `colspan="2"`, "Nothing &lt;here&gt;")

	got := admin.Panel{
		Title:   "Staff",
		Tabs:    []admin.Tab{{Title: "All", Href: "?", Count: 3, Active: true}, {Title: "Admins", Href: "?role=admin"}},
		Search:  &admin.Search{Name: "q", Value: `"><x`, Placeholder: "Find"},
		Actions: []admin.Button{{Text: "+ Add", Href: "/new", Small: true}},
		Body:    table,
	}.HTML()
	contains(t, got, `<div class="panel"><div class="panel-h"><h2>Staff</h2>`,
		`<a href="?" class="on">All<i>3</i></a>`, `<a href="?role=admin">Admins</a>`,
		`<form class="search" method="get">`, `name="q"`, `placeholder="Find"`, `class="btn sm"`, "<table>")
	if strings.Contains(string(got), `"><x`) {
		t.Errorf("search value not escaped: %s", got)
	}

	bare := admin.Panel{Body: "<p>hi</p>"}.HTML()
	if strings.Contains(string(bare), "panel-h") {
		t.Errorf("a panel with no heading draws no heading row: %s", bare)
	}
}

func TestFieldsAndGrid(t *testing.T) {
	f := admin.Fields{{Label: "City", Value: "Almaty"}, {Label: "<i>", Value: "<b>ok</b>"}}.HTML()
	contains(t, f, `<dl class="kv"><dt>City</dt><dd>Almaty</dd>`, "<dt>&lt;i&gt;</dt>", "<dd><b>ok</b></dd>")
	g := admin.Grid("<p>1</p>", "<p>2</p>")
	contains(t, g, `<div class="grid2"><p>1</p><p>2</p></div>`)
}

func TestRenderHeader(t *testing.T) {
	page := admin.Page{Title: "Dealer", Path: "/dealer", Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		admin.RenderHeader(w, r, admin.Header{
			Title:    "Gaz <Auto>",
			Subtitle: "BIN 1 · Almaty",
			Crumbs:   []admin.Link{{Title: "Dealers", Href: "/dealers"}, {Title: "Gaz"}},
			Status:   &admin.Status{Text: "Active", Tone: admin.Good},
			Actions:  []admin.Button{{Text: "Block", Href: "/b", Kind: admin.Ghost}, {Text: "Save", Href: "/s"}},
		}, func(w io.Writer) error {
			_, err := io.WriteString(w, `<p id="body">body</p>`)
			return err
		})
	})}
	p := newPanel(t, page)
	p.login("admin@example.com", "hunter2")
	code, body := p.get("/dealer")
	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	for _, want := range []string{
		`<div class="crumbs"><a href="/dealers">Dealers</a> / Gaz</div>`,
		"<h1>Gaz &lt;Auto&gt; ", `<span class="pill ok">Active</span>`, `<div class="sub">BIN 1 · Almaty</div>`,
		`class="btn ghost" href="/b"`, `class="btn" href="/s"`, `<p id="body">body</p>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in\n%s", want, body)
		}
	}
	if n := strings.Count(body, "<h1>"); n != 1 {
		t.Errorf("want one h1, got %d", n)
	}
}

func TestRenderKeepsPlainTitle(t *testing.T) {
	page := admin.Page{Title: "Plain", Path: "/plain", Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		admin.Render(w, r, "Plain title", func(w io.Writer) error { _, err := io.WriteString(w, "x"); return err })
	})}
	p := newPanel(t, page)
	p.login("admin@example.com", "hunter2")
	_, body := p.get("/plain")
	if !strings.Contains(body, `<div class="top"><div><h1>Plain title</h1></div></div>`) {
		t.Errorf("plain header changed:\n%s", body)
	}
}

func TestTablePlainHasNoSortOrFilters(t *testing.T) {
	got := admin.Table{Columns: []string{"a", "b"}, Rows: [][]template.HTML{{"1", "2"}}}.HTML()
	contains(t, got, "<th>a</th><th>b</th>")
	for _, no := range []string{"sort", "filters", "aria-sort"} {
		if strings.Contains(string(got), no) {
			t.Errorf("plain table has %q: %s", no, got)
		}
	}
}

func TestTableSortHeaders(t *testing.T) {
	href := func(key string, desc bool) string {
		d := "asc"
		if desc {
			d = "desc"
		}
		return "/x?sort=" + key + "&dir=" + d
	}
	cols := []string{"Serial", "Name", "Plain"}
	keys := []string{"serial", "name", ""}
	asc := admin.Table{Columns: cols, Sort: &admin.TableSort{Keys: keys, Key: "serial", Href: href}}.HTML()
	contains(t, asc, `<th aria-sort="ascending"><a class="sort" href="/x?sort=serial&amp;dir=desc">Serial <i>↑</i></a></th>`,
		`<a class="sort" href="/x?sort=name&amp;dir=asc">Name</a>`, "<th>Plain</th>")
	desc := admin.Table{Columns: cols, Sort: &admin.TableSort{Keys: keys, Key: "serial", Desc: true, Href: href}}.HTML()
	contains(t, desc, `aria-sort="descending"`, `href="/x?sort=serial&amp;dir=asc"`, "↓")
}

func TestTableFiltersRow(t *testing.T) {
	got := admin.Table{Columns: []string{"a", "b", "c"}, Filters: []template.HTML{`<input name="a">`}}.HTML()
	contains(t, got, `<tr class="filters"><th><input name="a"></th><th></th><th></th></tr>`)
}

func TestPager(t *testing.T) {
	href := func(p int) string { return fmt.Sprintf("/x?page=%d&q=<a>", p) }
	if got := (admin.Pager{Page: 1, Pages: 1, Href: href}).HTML(); got != "" {
		t.Errorf("one page draws a pager: %s", got)
	}
	first := admin.Pager{Page: 1, Pages: 3, Href: href}.HTML()
	contains(t, first, "Page 1 of 3", `page=2&amp;q=%3ca%3e`, ">Forward<")
	if strings.Contains(string(first), ">Back<") {
		t.Errorf("first page has Back: %s", first)
	}
	last := admin.Pager{Page: 9, Pages: 3, Href: href, Prev: "Назад", Next: "Вперёд", Of: "Стр. %d из %d"}.HTML()
	contains(t, last, "Стр. 3 из 3", ">Назад<", "page=2")
	if strings.Contains(string(last), "Вперёд") {
		t.Errorf("last page has Next: %s", last)
	}
}
