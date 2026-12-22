package admin_test

import (
	"errors"
	"html/template"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aidarbn/platform-go/kit/modules/admin"
)

func navPage(title, path, group, icon string, roles ...string) admin.Page {
	return admin.Page{Title: title, Path: path, Group: group, Icon: icon, Roles: roles,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})}
}

func order(t *testing.T, body string, parts ...string) {
	t.Helper()
	last := -1
	for _, p := range parts {
		i := strings.Index(body, p)
		if i < 0 {
			t.Fatalf("no %q in the menu:\n%s", p, body)
		}
		if i < last {
			t.Fatalf("%q is out of order in the menu:\n%s", p, body)
		}
		last = i
	}
}

func TestNavGroupsInOrderOfFirstUse(t *testing.T) {
	p := newPanel(t,
		navPage("Alpha", "/alpha", "", "box"),
		navPage("Dealers", "/dealers", "Partners", "store"),
		navPage("Cities", "/cities", "Lists", "pin"),
		navPage("Services", "/services", "Partners", "wrench"),
		navPage("Keys", "/keys", "System", "key"),
	)
	p.login("admin@example.com", "hunter2")
	_, body := p.get("/")

	order(t, body, `href="/"`, `href="/alpha"`,
		`<div class="grp">Partners</div>`, `href="/dealers"`, `href="/services"`,
		`<div class="grp">Lists</div>`, `href="/cities"`,
		`<div class="grp">System</div>`, `href="/keys"`, `href="/settings"`, `href="/audit"`)
	if n := strings.Count(body, `<div class="grp">System</div>`); n != 1 {
		t.Errorf("the project group System must join the panel's: %d groups", n)
	}
}

func TestNavIconDefaultAndUnknown(t *testing.T) {
	p := newPanel(t, navPage("Plain", "/plain", "", ""))
	p.login("admin@example.com", "hunter2")
	_, body := p.get("/")
	if !strings.Contains(body, `<a href="/plain"><svg`) || !strings.Contains(body, string(admin.Icon("file"))+"Plain") {
		t.Errorf("a page without an icon must get the default one:\n%s", body)
	}

	defer func() {
		if recover() == nil {
			t.Error("an unknown icon must panic")
		}
	}()
	var r admin.Registry
	r.Add(navPage("Bad", "/bad", "", "no-such-icon"))
}

func TestIconsSet(t *testing.T) {
	names := admin.Icons()
	for _, want := range []string{"home", "box", "alert", "store", "wrench", "users", "pin", "tag", "key", "swap", "list", "gear", "search", "file", "chart", "card", "bell", "doc", "clock"} {
		found := false
		for _, n := range names {
			found = found || n == want
		}
		if !found {
			t.Errorf("no icon %q", want)
		}
		if !strings.HasPrefix(string(admin.Icon(want)), "<svg") {
			t.Errorf("icon %q is not an svg", want)
		}
	}
}

func TestNavCounter(t *testing.T) {
	var calls atomic.Int32
	count := 0
	counted := navPage("Violations", "/violations", "Work", "alert")
	counted.Count = admin.CountFunc(func(*http.Request) int { calls.Add(1); return count })
	secret := navPage("Secret", "/secret", "Work", "key", "superboss")
	secret.Count = admin.CountFunc(func(*http.Request) int { calls.Add(100); return 5 })

	p := newPanel(t, counted, secret)
	p.login("support@example.com", "hunter2")

	_, body := p.get("/")
	if strings.Contains(body, `<span class="cnt">`) {
		t.Errorf("a zero count must show no badge:\n%s", body)
	}
	count = 3
	_, body = p.get("/")
	if !strings.Contains(body, `<span class="cnt">3</span>`) {
		t.Errorf("no badge:\n%s", body)
	}
	if got := calls.Load(); got == 0 || got >= 100 {
		t.Errorf("the counter of a page the account cannot open must not be called: %d", got)
	}
}

func TestOverviewBlocks(t *testing.T) {
	ok := func(html string) func(*http.Request) (template.HTML, error) {
		return func(*http.Request) (template.HTML, error) { return template.HTML(html), nil }
	}
	p := newPanelWith(t, admin.Config{Insecure: true, SessionTTL: time.Hour, Overview: []admin.Block{
		{Render: ok(`<p>first-block</p>`)},
		{Roles: []string{"support"}, Render: ok(`<p>support-block</p>`)},
		{Render: func(*http.Request) (template.HTML, error) { return "", errors.New("boom <secret>") }},
		{Render: ok(`<p>last-block</p>`)},
	}})
	p.login("admin@example.com", "hunter2")
	_, body := p.get("/")
	order(t, body, "first-block", `<div class="banner error">`, "last-block", `class="cards"`)
	if !strings.Contains(body, "support-block") {
		t.Error("the admin sees every block, as with pages")
	}
	if strings.Contains(body, "boom") || strings.Contains(body, "<secret>") {
		t.Errorf("the error text must not reach the page:\n%s", body)
	}

	q := newPanelWith(t, admin.Config{Insecure: true, SessionTTL: time.Hour, Overview: []admin.Block{
		{Roles: []string{"support"}, Render: ok(`<p>support-block</p>`)},
		{Roles: []string{"dealer"}, Render: ok(`<p>dealer-block</p>`)},
	}})
	q.login("support@example.com", "hunter2")
	if _, body := q.get("/"); !strings.Contains(body, "support-block") {
		t.Errorf("the block must show to its role:\n%s", body)
	} else if strings.Contains(body, "dealer-block") {
		t.Error("a block for another role is shown")
	}
}

func TestAddOverviewRules(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("a block without Render must panic")
		}
	}()
	var r admin.Registry
	r.AddOverview(admin.Block{})
}
