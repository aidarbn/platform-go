package admin_test

import (
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aidarbn/platform-go/kit/adminx"
	"github.com/aidarbn/platform-go/kit/modules/admin"
	"github.com/aidarbn/platform-go/kit/settingsx"
)

// Hashing is deliberately slow, so the accounts of the tests share one hash.
var testHash = sync.OnceValue(func() string {
	hash, err := adminx.HashPassword("hunter2")
	if err != nil {
		panic(err)
	}
	return hash
})

type panel struct {
	t        *testing.T
	srv      *httptest.Server
	client   *http.Client
	store    *adminx.MemoryStore
	settings *settingsx.Store
}

func newPanel(t *testing.T, pages ...admin.Page) *panel {
	t.Helper()
	return newPanelWith(t, admin.Config{Insecure: true, SessionTTL: time.Hour}, pages...)
}

func newPanelWith(t *testing.T, cfg admin.Config, pages ...admin.Page) *panel {
	t.Helper()

	store := adminx.NewMemoryStore()
	ctx := context.Background()
	for _, u := range []adminx.User{
		{Email: "admin@example.com", Phone: "+77011234567", Username: "superadmin", PasswordHash: testHash(), Roles: []string{adminx.RoleAdmin}},
		{Email: "support@example.com", PasswordHash: testHash(), Roles: []string{"support"}},
	} {
		if _, err := store.Create(ctx, u); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}

	schema := settingsx.MustSchema(
		settingsx.Definition{Key: "api.ratelimit.rps", Group: "api.ratelimit", Name: "rps", Kind: settingsx.KindInt, Default: "50", Min: "1", Max: "1000",
			Description: "Requests per second per client", GroupDescription: "Limits of the public API", RequiresRestart: true},
		settingsx.Definition{Key: "app.maintenance", Group: "app", Name: "maintenance", Kind: settingsx.KindBool, Default: "false"},
		settingsx.Definition{Key: "app.mode", Group: "app", Name: "mode", Kind: settingsx.KindString, Default: "fast", Options: []string{"fast", "slow"}},
	)
	settings := settingsx.NewTestStore(schema, nil)

	handler := admin.NewServer(
		cfg,
		"shop-api",
		adminx.NewAuth(store.Users(), store.Sessions(), time.Hour),
		store.Users(), store.Audit(), settings, pages, nil,
	)

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &panel{t: t, srv: srv, client: &http.Client{Jar: jar}, store: store, settings: settings}
}

func (p *panel) get(path string) (int, string) {
	p.t.Helper()
	resp, err := p.client.Get(p.srv.URL + path)
	if err != nil {
		p.t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func (p *panel) post(path string, form url.Values) (*http.Response, string) {
	p.t.Helper()
	resp, err := p.client.PostForm(p.srv.URL+path, form)
	if err != nil {
		p.t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, string(body)
}

// login signs in and returns the CSRF token the forms carry.
func (p *panel) login(email, password string) string {
	p.t.Helper()

	resp, body := p.post("/login", url.Values{"login": {email}, "password": {password}})
	if resp.StatusCode != http.StatusOK {
		p.t.Fatalf("login: %d\n%s", resp.StatusCode, body)
	}
	return p.csrf()
}

func (p *panel) csrf() string {
	p.t.Helper()

	base, err := url.Parse(p.srv.URL)
	if err != nil {
		p.t.Fatal(err)
	}
	for _, c := range p.client.Jar.Cookies(base) {
		if c.Name == "platform_admin_session" {
			return adminx.SessionID(c.Value)
		}
	}
	p.t.Fatal("no session cookie")
	return ""
}

func (p *panel) auditActions() []string {
	p.t.Helper()

	entries, err := p.store.Audit().List(context.Background(), 50, 0)
	if err != nil {
		p.t.Fatalf("audit: %v", err)
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Action)
	}
	return out
}

func TestSignInRequired(t *testing.T) {
	p := newPanel(t)

	// A page opened without a session leads to the sign in form.
	code, body := p.get("/settings")
	if code != http.StatusOK || !strings.Contains(body, "Sign in") {
		t.Fatalf("code = %d\n%s", code, body)
	}
}

func TestLoginAndLogout(t *testing.T) {
	p := newPanel(t)

	resp, body := p.post("/login", url.Values{"email": {"admin@example.com"}, "password": {"wrong"}})
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(body, "Wrong login or password") {
		t.Fatalf("a wrong password: %d\n%s", resp.StatusCode, body)
	}

	csrf := p.login("admin@example.com", "hunter2")
	if code, body := p.get("/"); code != http.StatusOK || !strings.Contains(body, "Overview") {
		t.Fatalf("the overview: %d\n%s", code, body)
	}

	resp, _ = p.post("/logout", url.Values{"csrf": {csrf}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("logout: %d", resp.StatusCode)
	}
	if code, body := p.get("/"); !strings.Contains(body, "Sign in") {
		t.Fatalf("after the logout: %d\n%s", code, body)
	}
	if got := p.auditActions(); len(got) != 2 || got[0] != adminx.ActionLogout || got[1] != adminx.ActionLogin {
		t.Errorf("the log = %v", got)
	}
}

// Signing in takes only the address and the password: the panel has no one time codes.
func TestLoginFormHasNoOneTimeCode(t *testing.T) {
	p := newPanel(t)

	code, body := p.get("/login")
	if code != http.StatusOK || strings.Contains(body, `name="code"`) {
		t.Fatalf("login: %d\n%s", code, body)
	}
	resp, body := p.post("/login", url.Values{"email": {"admin@example.com"}, "password": {"hunter2"}})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "Overview") {
		t.Fatalf("sign in: %d\n%s", resp.StatusCode, body)
	}
}

// The panel must not become a redirect to somebody else's site.
func TestLoginIgnoresForeignNext(t *testing.T) {
	p := newPanel(t)

	resp, body := p.post("/login", url.Values{
		"email": {"admin@example.com"}, "password": {"hunter2"}, "next": {"//evil.example.com/"},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login: %d", resp.StatusCode)
	}
	if !strings.Contains(body, "Overview") {
		t.Errorf("the redirect left the panel:\n%s", body)
	}
	if host := resp.Request.URL.Host; host != strings.TrimPrefix(p.srv.URL, "http://") {
		t.Errorf("ended up at %s", resp.Request.URL)
	}
}

func TestSettingsPage(t *testing.T) {
	p := newPanel(t)
	csrf := p.login("admin@example.com", "hunter2")

	code, body := p.get("/settings")
	if code != http.StatusOK {
		t.Fatalf("code = %d", code)
	}
	for _, want := range []string{"api.ratelimit", "app.maintenance", "app.mode", "Requests per second per client", "Limits of the public API", "applies after a restart"} {
		if !strings.Contains(body, want) {
			t.Errorf("the page lacks %q", want)
		}
	}

	// Saving a value changes what the application reads and lands in the log.
	resp, body := p.post("/settings/set", url.Values{"csrf": {csrf}, "key": {"api.ratelimit.rps"}, "value": {"120"}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("set: %d\n%s", resp.StatusCode, body)
	}
	if got := p.settings.Int("api.ratelimit.rps"); got != 120 {
		t.Errorf("rps = %d", got)
	}
	if !strings.Contains(body, "saved") {
		t.Errorf("no confirmation:\n%s", body)
	}

	// A value the schema refuses must not be stored, and the reason must be shown.
	resp, body = p.post("/settings/set", url.Values{"csrf": {csrf}, "key": {"api.ratelimit.rps"}, "value": {"0"}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("set: %d", resp.StatusCode)
	}
	if got := p.settings.Int("api.ratelimit.rps"); got != 120 {
		t.Errorf("a bad value was stored: %d", got)
	}
	if !strings.Contains(body, "below the minimum") {
		t.Errorf("no reason shown:\n%s", body)
	}

	// Reset brings the default back.
	resp, body = p.post("/settings/reset", url.Values{"csrf": {csrf}, "key": {"api.ratelimit.rps"}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reset: %d\n%s", resp.StatusCode, body)
	}
	if got := p.settings.Int("api.ratelimit.rps"); got != 50 {
		t.Errorf("after the reset rps = %d", got)
	}

	if got := p.auditActions(); len(got) != 3 ||
		got[0] != adminx.ActionSettingReset || got[1] != adminx.ActionSettingSet {
		t.Errorf("the log = %v", got)
	}
}

// Without the token a form submitted from another site must not work.
func TestFormsNeedCSRF(t *testing.T) {
	p := newPanel(t)
	p.login("admin@example.com", "hunter2")

	for name, form := range map[string]url.Values{
		"no token":    {"key": {"api.ratelimit.rps"}, "value": {"200"}},
		"wrong token": {"csrf": {"nonsense"}, "key": {"api.ratelimit.rps"}, "value": {"200"}},
	} {
		t.Run(name, func(t *testing.T) {
			resp, _ := p.post("/settings/set", form)
			if resp.StatusCode != http.StatusForbidden {
				t.Fatalf("code = %d", resp.StatusCode)
			}
			if got := p.settings.Int("api.ratelimit.rps"); got != 50 {
				t.Errorf("the value changed: %d", got)
			}
		})
	}
}

// The settings and the accounts are for admins; support must not see them.
func TestRolesGuardPages(t *testing.T) {
	p := newPanel(t)
	p.login("support@example.com", "hunter2")

	for _, path := range []string{"/settings", "/users", "/audit"} {
		code, body := p.get(path)
		if code != http.StatusForbidden || !strings.Contains(body, "Not enough rights") {
			t.Errorf("%s: %d\n%s", path, code, body)
		}
	}
	if code, body := p.get("/"); code != http.StatusOK || !strings.Contains(body, "Overview") {
		t.Errorf("the overview: %d\n%s", code, body)
	}
}

func TestUsersPage(t *testing.T) {
	p := newPanelWith(t, rolesConfig())
	csrf := p.login("admin@example.com", "hunter2")

	code, body := p.get("/users")
	if code != http.StatusOK || !strings.Contains(body, "support@example.com") {
		t.Fatalf("code = %d\n%s", code, body)
	}

	resp, body := p.post("/users/create", url.Values{
		"csrf": {csrf}, "email": {"ops@example.com"}, "password": {"letmein1"},
		"roles": {"support", "billing"},
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "ops@example.com added") {
		t.Fatalf("create: %d\n%s", resp.StatusCode, body)
	}

	created, err := p.store.ByEmail(context.Background(), "ops@example.com")
	if err != nil {
		t.Fatalf("the account was not created: %v", err)
	}
	if !created.Has("billing") {
		t.Errorf("account = %+v", created)
	}

	// Disabling and deleting somebody else's account works.
	resp, body = p.post("/users/toggle", url.Values{"csrf": {csrf}, "id": {itoa(created.ID)}})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "disabled") {
		t.Fatalf("toggle: %d\n%s", resp.StatusCode, body)
	}
	resp, body = p.post("/users/delete", url.Values{"csrf": {csrf}, "id": {itoa(created.ID)}})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "deleted") {
		t.Fatalf("delete: %d\n%s", resp.StatusCode, body)
	}
	if _, err := p.store.ByEmail(context.Background(), "ops@example.com"); err == nil {
		t.Error("the account survived")
	}
}

// Locking yourself out of the panel must not be one click away.
func TestCannotDisableOrDeleteYourself(t *testing.T) {
	p := newPanel(t)
	csrf := p.login("admin@example.com", "hunter2")

	me, err := p.store.ByEmail(context.Background(), "admin@example.com")
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/users/toggle", "/users/delete"} {
		resp, body := p.post(path, url.Values{"csrf": {csrf}, "id": {itoa(me.ID)}})
		if resp.StatusCode != http.StatusOK || !strings.Contains(body, "your own account") {
			t.Errorf("%s: %d\n%s", path, resp.StatusCode, body)
		}
	}
	if _, err := p.store.ByEmail(context.Background(), "admin@example.com"); err != nil {
		t.Errorf("the account is gone: %v", err)
	}
}

// A project page gets the layout, the roles and the signed in user.
func TestProjectPage(t *testing.T) {
	var seen string
	page := admin.Page{
		Title: "Orders",
		Path:  "/orders",
		Roles: []string{"support"},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := admin.UserFrom(r.Context())
			if !ok {
				http.Error(w, "no user", http.StatusInternalServerError)
				return
			}
			seen = user.Email
			_, _ = w.Write([]byte("the orders of " + user.Email))
		}),
	}

	p := newPanel(t, page)
	p.login("support@example.com", "hunter2")

	code, body := p.get("/orders")
	if code != http.StatusOK || !strings.Contains(body, "the orders of support@example.com") {
		t.Fatalf("code = %d\n%s", code, body)
	}
	if seen != "support@example.com" {
		t.Errorf("the page saw %q", seen)
	}
	// The menu shows the page to those who may open it.
	if _, body := p.get("/"); !strings.Contains(body, `href="/orders"`) {
		t.Errorf("the page is missing from the menu:\n%s", body)
	}
}

func TestProjectPageRespectsRoles(t *testing.T) {
	page := admin.Page{Title: "Billing", Path: "/billing", Roles: []string{"billing"},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })}

	p := newPanel(t, page)
	p.login("support@example.com", "hunter2")

	if code, _ := p.get("/billing"); code != http.StatusForbidden {
		t.Errorf("code = %d", code)
	}
	if _, body := p.get("/"); strings.Contains(body, `href="/billing"`) {
		t.Errorf("a page without rights is in the menu:\n%s", body)
	}
}

// An admin may open every page, so a new role does not need a migration.
func TestAdminSeesProjectPages(t *testing.T) {
	page := admin.Page{Title: "Billing", Path: "/billing", Roles: []string{"billing"},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })}

	p := newPanel(t, page)
	p.login("admin@example.com", "hunter2")

	if code, body := p.get("/billing"); code != http.StatusOK || !strings.Contains(body, "ok") {
		t.Errorf("code = %d\n%s", code, body)
	}
}

func TestAuditPage(t *testing.T) {
	p := newPanel(t)
	csrf := p.login("admin@example.com", "hunter2")

	if _, body := p.post("/settings/set", url.Values{
		"csrf": {csrf}, "key": {"app.maintenance"}, "value": {"true"},
	}); !strings.Contains(body, "saved") {
		t.Fatalf("set:\n%s", body)
	}

	code, body := p.get("/audit")
	if code != http.StatusOK {
		t.Fatalf("code = %d", code)
	}
	for _, want := range []string{adminx.ActionSettingSet, "app.maintenance", "false → true", "superadmin"} {
		if !strings.Contains(body, want) {
			t.Errorf("the log page lacks %q:\n%s", want, body)
		}
	}
}

// A session that has expired stops working, and the cookie stops being offered.
func TestExpiredSessionSendsBackToLogin(t *testing.T) {
	p := newPanel(t)
	p.login("admin@example.com", "hunter2")

	ctx := context.Background()
	if _, err := p.store.Sessions().DeleteExpired(ctx, time.Now().Add(2*time.Hour)); err != nil {
		t.Fatalf("DeleteExpired: %v", err)
	}
	if code, body := p.get("/"); code != http.StatusOK || !strings.Contains(body, "Sign in") {
		t.Fatalf("code = %d\n%s", code, body)
	}
}

// A page whose path would shadow the sign in must fail loudly at startup.
func TestRegistryRejectsBadPaths(t *testing.T) {
	for name, path := range map[string]string{
		"no slash": "orders",
		"reserved": "/login",
		"settings": "/settings",
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("want a panic")
				}
			}()
			var r admin.Registry
			r.Add(admin.Page{Title: "x", Path: path})
		})
	}
}

func itoa(id int64) string { return strconv.FormatInt(id, 10) }

// A project page renders inside the panel, carries the CSRF token of its forms and
// writes to the audit log.
func TestProjectPageAPI(t *testing.T) {
	page := admin.Page{Title: "Customers", Path: "/customers/", Roles: []string{"support"}, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			admin.Record(r, "customer.phone_revealed", r.PathValue("id"), "full phone shown")
			http.Redirect(w, r, "/customers/42?ok=shown", http.StatusSeeOther)
			return
		}
		admin.Render(w, r, "Customer 42", func(w io.Writer) error {
			_, err := io.WriteString(w, `<form method="post"><input type="hidden" name="`+admin.CSRFField+`" value="`+admin.CSRFToken(r)+`"><button>Reveal</button></form>`)
			return err
		})
	})}
	p := newPanel(t, page)
	csrf := p.login("support@example.com", "hunter2")

	code, body := p.get("/customers/42")
	if code != 200 || !strings.Contains(body, "<h1>Customer 42</h1>") || !strings.Contains(body, `class="on">Customers</a>`) ||
		!strings.Contains(body, `value="`+csrf+`"`) || !strings.Contains(body, "<button>Reveal</button>") {
		t.Fatalf("page: %d\n%s", code, body)
	}
	resp, body := p.post("/customers/42", url.Values{"csrf": {csrf}})
	if resp.StatusCode != 200 || !strings.Contains(body, "shown") {
		t.Errorf("action: %d\n%s", resp.StatusCode, body)
	}
	if actions := p.auditActions(); len(actions) == 0 || actions[0] != "customer.phone_revealed" {
		t.Errorf("audit: %v", actions)
	}
}

func TestRussianPanel(t *testing.T) {
	p := newPanelWith(t, admin.Config{Insecure: true, SessionTTL: time.Hour, Language: "ru"})
	if code, body := p.get("/login"); code != 200 || !strings.Contains(body, `lang="ru"`) || !strings.Contains(body, "Пароль") {
		t.Fatalf("login: %d\n%s", code, body)
	}
	resp, body := p.post("/login", url.Values{"email": {"admin@example.com"}, "password": {"wrong"}})
	if !strings.Contains(body, "Неверный логин или пароль.") {
		t.Errorf("error: %d\n%s", resp.StatusCode, body)
	}
	p.login("admin@example.com", "hunter2")
	if _, body := p.get("/users"); !strings.Contains(body, "Учётные записи") || !strings.Contains(body, "Новая учётная запись") {
		t.Errorf("users:\n%s", body)
	}
}

// Any of the three logins signs in through the one field, and the old field still works.
func TestLoginByAnyLogin(t *testing.T) {
	for _, login := range []string{"superadmin", "SuperAdmin", "+7 (701) 123-45-67", "87011234567", "admin@example.com"} {
		p := newPanel(t)
		resp, body := p.post("/login", url.Values{"login": {login}, "password": {"hunter2"}})
		if resp.StatusCode != http.StatusOK || !strings.Contains(body, "Overview") {
			t.Errorf("login %q: %d\n%s", login, resp.StatusCode, body)
		}
	}

	p := newPanel(t)
	resp, body := p.post("/login", url.Values{"email": {"admin@example.com"}, "password": {"hunter2"}})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "Overview") {
		t.Errorf("the old email field: %d\n%s", resp.StatusCode, body)
	}
	resp, body = p.post("/login", url.Values{"login": {"nobody"}, "password": {"hunter2"}})
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(body, "Wrong login or password") {
		t.Errorf("an unknown login: %d\n%s", resp.StatusCode, body)
	}
}

func TestCreateAccountWithOneLogin(t *testing.T) {
	p := newPanel(t)
	csrf := p.login("superadmin", "hunter2")

	resp, body := p.post("/users/create", url.Values{"csrf": {csrf}, "username": {"Cashier1"}, "password": {"letmein1"}})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "cashier1 added") {
		t.Fatalf("create by username: %d\n%s", resp.StatusCode, body)
	}
	resp, body = p.post("/users/create", url.Values{"csrf": {csrf}, "phone": {"8 701 222 33 44"}, "password": {"letmein1"}})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "&#43;77012223344 added") {
		t.Fatalf("create by phone: %d\n%s", resp.StatusCode, body)
	}
	// No login at all.
	resp, body = p.post("/users/create", url.Values{"csrf": {csrf}, "password": {"letmein1"}})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "needs an email, a phone or a username") {
		t.Fatalf("create without logins: %d\n%s", resp.StatusCode, body)
	}
	// Taken.
	_, body = p.post("/users/create", url.Values{"csrf": {csrf}, "username": {"cashier1"}, "password": {"letmein1"}})
	if !strings.Contains(body, "the login is taken") {
		t.Fatalf("a taken login:\n%s", body)
	}
}

func TestUpdateUserLogins(t *testing.T) {
	p := newPanel(t)
	csrf := p.login("admin@example.com", "hunter2")

	// Your own account may be edited.
	me, err := p.store.ByEmail(context.Background(), "admin@example.com")
	if err != nil {
		t.Fatal(err)
	}
	resp, body := p.post("/users/update", url.Values{
		"csrf": {csrf}, "id": {itoa(me.ID)}, "email": {"admin@example.com"}, "username": {"root"},
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "root updated") {
		t.Fatalf("update: %d\n%s", resp.StatusCode, body)
	}
	if got, err := p.store.ByLogin(context.Background(), "root"); err != nil || got.ID != me.ID || got.Phone != "" {
		t.Errorf("by login = %+v, %v", got, err)
	}

	// All three empty, and a login of somebody else.
	_, body = p.post("/users/update", url.Values{"csrf": {csrf}, "id": {itoa(me.ID)}})
	if !strings.Contains(body, "needs an email, a phone or a username") {
		t.Errorf("empty update:\n%s", body)
	}
	_, body = p.post("/users/update", url.Values{"csrf": {csrf}, "id": {itoa(me.ID)}, "email": {"support@example.com"}})
	if !strings.Contains(body, "the login is taken") {
		t.Errorf("taken update:\n%s", body)
	}

	// The audit shows the name of the account.
	if _, body := p.get("/audit"); !strings.Contains(body, "root") {
		t.Errorf("audit:\n%s", body)
	}
}

func TestUpdateUserNeedsAdmin(t *testing.T) {
	p := newPanel(t)
	csrf := p.login("support@example.com", "hunter2")
	resp, _ := p.post("/users/update", url.Values{"csrf": {csrf}, "id": {"1"}, "username": {"hacker"}})
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("status = %d", resp.StatusCode)
	}
}

func rolesConfig() admin.Config {
	return admin.Config{Insecure: true, SessionTTL: time.Hour, Roles: []admin.Role{
		{Name: "support", Description: "Answers customers"},
		{Name: "billing", Description: "Invoices and payments"},
	}}
}

func orders() admin.Page {
	return admin.Page{Title: "Orders", Path: "/orders", Roles: []string{"support", "reports"},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})}
}

func TestUsersFormHasRoleCheckboxes(t *testing.T) {
	p := newPanelWith(t, rolesConfig(), orders())
	p.login("admin@example.com", "hunter2")

	_, body := p.get("/users")
	for _, want := range []string{
		`type="checkbox" name="roles" value="admin"`, `value="support" checked`, `value="billing">`,
		"Answers customers", "Invoices and payments", "Everything, including accounts and settings",
		`value="reports"`, "Orders", "all pages", `name="roles_form"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("no %q in the page", want)
		}
	}
	if strings.Contains(body, "comma separated") || strings.Contains(body, `<input name="roles"`) {
		t.Error("the text field of roles is still there")
	}
	// admin is the first checkbox of the form.
	if strings.Index(body, `value="admin"`) > strings.Index(body, `value="billing"`) {
		t.Error("admin is not first")
	}
}

func TestCreateUserRejectsUnknownRole(t *testing.T) {
	p := newPanelWith(t, rolesConfig(), orders())
	csrf := p.login("admin@example.com", "hunter2")

	_, body := p.post("/users/create", url.Values{"csrf": {csrf}, "email": {"x@example.com"}, "password": {"letmein1"}, "roles": {"support", "root"}})
	if !strings.Contains(body, "unknown role") {
		t.Fatalf("no error:\n%s", body)
	}
	if _, err := p.store.ByEmail(context.Background(), "x@example.com"); err == nil {
		t.Error("the account was created")
	}

	// A role of a page is known without AddRole.
	_, body = p.post("/users/create", url.Values{"csrf": {csrf}, "email": {"y@example.com"}, "password": {"letmein1"}, "roles": {"reports"}})
	if !strings.Contains(body, "y@example.com added") {
		t.Fatalf("page role refused:\n%s", body)
	}
}

func TestUpdateUserChangesRoles(t *testing.T) {
	p := newPanelWith(t, rolesConfig())
	csrf := p.login("admin@example.com", "hunter2")
	ctx := context.Background()
	sup, _ := p.store.ByEmail(ctx, "support@example.com")

	_, body := p.post("/users/update", url.Values{
		"csrf": {csrf}, "id": {itoa(sup.ID)}, "email": {"support2@example.com"}, "roles_form": {"1"}, "roles": {"billing"},
	})
	if !strings.Contains(body, "support2@example.com updated") {
		t.Fatalf("update:\n%s", body)
	}
	got, err := p.store.ByID(ctx, sup.ID)
	if err != nil || got.Email != "support2@example.com" || len(got.Roles) != 1 || got.Roles[0] != "billing" {
		t.Fatalf("account = %+v, %v", got, err)
	}

	// The form is there and nothing is checked: the roles are taken away.
	p.post("/users/update", url.Values{"csrf": {csrf}, "id": {itoa(sup.ID)}, "email": {"support2@example.com"}, "roles_form": {"1"}})
	if got, _ := p.store.ByID(ctx, sup.ID); len(got.Roles) != 0 {
		t.Errorf("roles = %v", got.Roles)
	}
}

func TestUpdateUserUnknownRoleChangesNothing(t *testing.T) {
	p := newPanelWith(t, rolesConfig())
	csrf := p.login("admin@example.com", "hunter2")
	ctx := context.Background()
	sup, _ := p.store.ByEmail(ctx, "support@example.com")

	_, body := p.post("/users/update", url.Values{
		"csrf": {csrf}, "id": {itoa(sup.ID)}, "email": {"new@example.com"}, "roles_form": {"1"}, "roles": {"billing", "root"},
	})
	if !strings.Contains(body, "unknown role") {
		t.Fatalf("no error:\n%s", body)
	}
	got, _ := p.store.ByID(ctx, sup.ID)
	if got.Email != "support@example.com" || len(got.Roles) != 1 || got.Roles[0] != "support" {
		t.Errorf("the account changed: %+v", got)
	}
}

func TestCannotTakeAdminFromYourself(t *testing.T) {
	p := newPanelWith(t, rolesConfig())
	csrf := p.login("admin@example.com", "hunter2")
	ctx := context.Background()
	me, _ := p.store.ByEmail(ctx, "admin@example.com")

	_, body := p.post("/users/update", url.Values{
		"csrf": {csrf}, "id": {itoa(me.ID)}, "email": {"admin@example.com"}, "roles_form": {"1"}, "roles": {"support"},
	})
	if !strings.Contains(body, "cannot take the admin role") {
		t.Fatalf("no error:\n%s", body)
	}
	if got, _ := p.store.ByID(ctx, me.ID); !got.Has(adminx.RoleAdmin) {
		t.Error("admin was taken")
	}
}

func TestUnregisteredRoleOfAnAccountIsMarked(t *testing.T) {
	cfg := rolesConfig()
	cfg.Language = "ru"
	p := newPanelWith(t, cfg)
	p.login("admin@example.com", "hunter2")
	if _, err := p.store.Create(context.Background(), adminx.User{Email: "old@example.com", PasswordHash: testHash(), Roles: []string{"legacy"}}); err != nil {
		t.Fatal(err)
	}
	_, body := p.get("/users")
	if !strings.Contains(body, `value="legacy" checked`) || !strings.Contains(body, "неизвестная роль") {
		t.Errorf("legacy role is not marked:\n%s", body)
	}
	if !strings.Contains(body, "Всё, включая учётные записи и настройки") {
		t.Error("no russian text of admin")
	}
}
