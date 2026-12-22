package admin

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aidarbn/platform-go/kit/adminx"
	"github.com/aidarbn/platform-go/kit/settingsx"
)

// reserved are the paths of the panel itself: a project page must not shadow the sign
// in or the settings.
var reserved = []string{"/login", "/logout", "/settings", "/users", "/audit"}

// server is the HTTP layer of the panel. It is separate from the module so that the
// panel can be tested over real HTTP without a database.
type server struct {
	cfg      Config
	service  string
	log      *slog.Logger
	auth     *adminx.Auth
	users    adminx.UserRepo
	audit    adminx.AuditRepo
	settings *settingsx.Store
	pages    []Page
	roles    roleCatalog
	tmpl     map[string]*template.Template
	login    *template.Template
	brand    string // the name in the menu when the theme brands it
}

// NewServer builds the panel handler. Everything it needs is passed in, so tests run it
// on in memory storage.
func NewServer(cfg Config, service string, auth *adminx.Auth, users adminx.UserRepo, aud adminx.AuditRepo, settings *settingsx.Store, pages []Page, log *slog.Logger) http.Handler {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	if err := cfg.Theme.Validate(); err != nil {
		panic(err.Error())
	}
	s := &server{
		cfg: cfg, service: service, log: log,
		auth: auth, users: users, audit: aud, settings: settings, pages: pages,
		tmpl: make(map[string]*template.Template, len(contentTemplates)),
	}
	s.roles = newRoleCatalog(cfg.Roles, pages, s.t("Everything, including accounts and settings"))
	if cfg.Theme.branded() {
		s.brand = cmp.Or(cfg.Theme.Brand, service)
	}
	css := cfg.Theme.stylesheet()
	funcs := template.FuncMap{"t": s.t, "icon": Icon, "lang": func() string { return s.language() }, "themeCSS": func() template.CSS { return css }}
	for name, content := range contentTemplates {
		s.tmpl[name] = template.Must(template.New(name).Funcs(funcs).Parse(
			pageSrc + auditTableTmpl + roleBoxesTmpl + `{{define "content"}}` + content + `{{end}}`))
	}
	s.login = template.Must(template.New("login").Funcs(funcs).Parse(pageSrc))
	return s.routes()
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /login", s.showLogin)
	mux.HandleFunc("POST /login", s.doLogin)
	mux.Handle("POST /logout", s.guard(nil, http.HandlerFunc(s.doLogout)))

	mux.Handle("GET /{$}", s.guard(nil, http.HandlerFunc(s.showIndex)))
	mux.Handle("GET /settings", s.guard([]string{adminx.RoleAdmin}, http.HandlerFunc(s.showSettings)))
	mux.Handle("POST /settings/set", s.guard([]string{adminx.RoleAdmin}, http.HandlerFunc(s.setSetting)))
	mux.Handle("POST /settings/reset", s.guard([]string{adminx.RoleAdmin}, http.HandlerFunc(s.resetSetting)))
	managers := s.roles.managers()
	mux.Handle("GET /users", s.guard(managers, http.HandlerFunc(s.showUsers)))
	mux.Handle("POST /users/create", s.guard(managers, http.HandlerFunc(s.createUser)))
	mux.Handle("POST /users/update", s.guard(managers, http.HandlerFunc(s.updateUser)))
	mux.Handle("POST /users/toggle", s.guard(managers, http.HandlerFunc(s.toggleUser)))
	mux.Handle("POST /users/delete", s.guard(managers, http.HandlerFunc(s.deleteUser)))
	mux.Handle("GET /audit", s.guard([]string{adminx.RoleAdmin}, http.HandlerFunc(s.showAudit)))

	for _, p := range s.pages {
		mux.Handle(p.Path, s.guard(p.Roles, p.Handler))
	}
	return mux
}

// userKey carries the signed in user through the request context.
type userKey struct{}

// UserFrom returns the signed in user of the request: project pages use it to know who
// is acting and what they may do.
func UserFrom(ctx context.Context) (adminx.User, bool) {
	u, ok := ctx.Value(userKey{}).(adminx.User)
	return u, ok
}

// guard demands a session, checks the roles and protects the forms from cross site
// requests. Everything but the sign in goes through it.
func (s *server) guard(roles []string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := sessionToken(r)
		user, _, err := s.auth.Session(r.Context(), token)
		if err != nil {
			s.denySession(w, r, err)
			return
		}

		// Double submit: the form carries the hash of the token, which a foreign site
		// cannot read out of the cookie.
		if r.Method == http.MethodPost && r.FormValue("csrf") != adminx.SessionID(token) {
			http.Error(w, s.t("the form has expired, open the page again"), http.StatusForbidden)
			return
		}

		if !user.HasAny(roles) {
			w.WriteHeader(http.StatusForbidden)
			s.render(w, r, user, "forbidden", s.t("Not enough rights"), nil)
			return
		}
		ctx := context.WithValue(r.Context(), userKey{}, user)
		next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, serverKey{}, s)))
	})
}

func (s *server) denySession(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, adminx.ErrNoSession), errors.Is(err, adminx.ErrSessionExpired),
		errors.Is(err, adminx.ErrUserDisabled), errors.Is(err, adminx.ErrNoUser):
		if r.Method != http.MethodGet {
			http.Error(w, "sign in again", http.StatusUnauthorized)
			return
		}
		s.clearCookie(w)
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
	default:
		s.fail(w, r, err)
	}
}

func (s *server) showLogin(w http.ResponseWriter, r *http.Request) {
	// An already signed in browser has nothing to do on the sign in page.
	if _, _, err := s.auth.Session(r.Context(), sessionToken(r)); err == nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.renderLogin(w, r, r.URL.Query().Get("next"), "")
}

func (s *server) doLogin(w http.ResponseWriter, r *http.Request) {
	next := r.FormValue("next")
	login := r.FormValue("login")
	if login == "" {
		login = r.FormValue("email")
	}
	token, err := s.auth.Login(r.Context(),
		login, r.FormValue("password"), clientIP(r), r.UserAgent())

	if err != nil {
		s.log.Info("failed sign in attempt", "login", strings.ToLower(strings.TrimSpace(login)), "ip", clientIP(r), "err", err)
		w.WriteHeader(http.StatusUnauthorized)
		s.renderLogin(w, r, next, loginError(err))
		return
	}

	user, _, err := s.auth.Session(r.Context(), token)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.record(r, user, adminx.ActionLogin, user.Name(), "")

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  time.Now().Add(s.sessionTTL()),
		HttpOnly: true,
		Secure:   !s.cfg.Insecure,
		SameSite: http.SameSiteStrictMode,
	})
	http.Redirect(w, r, safeNext(next), http.StatusSeeOther)
}

// loginError keeps the reason vague where it would reveal whether an account exists,
// and precise where it helps the person signing in.
func loginError(err error) string {
	switch {
	case errors.Is(err, adminx.ErrUserDisabled):
		return "The account is disabled."
	default:
		return "Wrong login or password."
	}
}

func (s *server) doLogout(w http.ResponseWriter, r *http.Request) {
	user, _ := UserFrom(r.Context())
	if err := s.auth.Logout(r.Context(), sessionToken(r)); err != nil {
		s.fail(w, r, err)
		return
	}
	s.record(r, user, adminx.ActionLogout, user.Name(), "")
	s.clearCookie(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *server) showIndex(w http.ResponseWriter, r *http.Request) {
	user, _ := UserFrom(r.Context())

	data := map[string]any{"HasSettings": s.settings != nil}
	data["Blocks"] = s.overviewBlocks(r, user)
	if s.settings != nil {
		data["Settings"] = len(s.settings.Values())
		data["Overrides"] = s.settings.Overrides()
	}
	if users, err := s.users.List(r.Context()); err == nil {
		data["Users"] = len(users)
	}
	if user.Has(adminx.RoleAdmin) {
		entries, err := s.audit.List(r.Context(), 10, 0)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		data["Audit"] = entries
	}
	s.render(w, r, user, "index", s.t("Overview"), data)
}

type settingsGroupView struct {
	Name        string
	Description string
	Values      []settingsx.Value
}

func (s *server) showSettings(w http.ResponseWriter, r *http.Request) {
	user, _ := UserFrom(r.Context())
	if s.settings == nil {
		s.render(w, r, user, "settings", s.t("Business settings"), map[string]any{})
		return
	}

	var groups []settingsGroupView
	for _, v := range s.settings.Values() {
		if n := len(groups); n > 0 && groups[n-1].Name == v.Group {
			groups[n-1].Values = append(groups[n-1].Values, v)
			continue
		}
		groups = append(groups, settingsGroupView{Name: v.Group, Description: v.GroupDescription, Values: []settingsx.Value{v}})
	}
	s.render(w, r, user, "settings", s.t("Business settings"), map[string]any{"Groups": groups})
}

func (s *server) setSetting(w http.ResponseWriter, r *http.Request) {
	user, _ := UserFrom(r.Context())
	if s.settings == nil {
		http.Error(w, "the settings module is off", http.StatusNotFound)
		return
	}

	key, value := r.FormValue("key"), strings.TrimSpace(r.FormValue("value"))
	before := ""
	if def, ok := s.settings.Schema().Definition(key); ok {
		before = s.settings.Raw(def.Key)
	}

	if err := s.settings.Set(r.Context(), key, value, user.Name()); err != nil {
		s.back(w, r, "settings", "", err.Error())
		return
	}
	s.record(r, user, adminx.ActionSettingSet, key, fmt.Sprintf("%s → %s", before, value))
	s.back(w, r, "settings", fmt.Sprintf(s.t("%s saved"), key), "")
}

func (s *server) resetSetting(w http.ResponseWriter, r *http.Request) {
	user, _ := UserFrom(r.Context())
	if s.settings == nil {
		http.Error(w, "the settings module is off", http.StatusNotFound)
		return
	}

	key := r.FormValue("key")
	if err := s.settings.Reset(r.Context(), key, user.Name()); err != nil {
		s.back(w, r, "settings", "", err.Error())
		return
	}
	s.record(r, user, adminx.ActionSettingReset, key, "")
	s.back(w, r, "settings", fmt.Sprintf(s.t("%s back to the default"), key), "")
}

func (s *server) showUsers(w http.ResponseWriter, r *http.Request) {
	user, _ := UserFrom(r.Context())
	users, err := s.users.List(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	full := user.Has(adminx.RoleAdmin)
	role := strings.TrimSpace(r.URL.Query().Get("role"))
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	now := time.Now()

	rows := make([]userRow, 0, len(users))
	for _, u := range users {
		if role != "" && !slices.Contains(u.Roles, role) {
			continue
		}
		if q != "" && !userMatches(u, q) {
			continue
		}
		rows = append(rows, userRow{
			User: u, Choices: s.roleChoices(u.Roles, full), ReadOnly: !full && u.Has(adminx.RoleAdmin),
			Person:   Person{Name: u.Name(), Sub: secondLogin(u)}.HTML(),
			LastSeen: humanTime(now, u.LastLoginAt, s.language()),
		})
	}

	tabs := []Tab{{Title: s.t("All"), Href: usersHref("", q), Count: len(users), Active: role == ""}}
	for _, ri := range s.roles.roles {
		n := 0
		for _, u := range users {
			if slices.Contains(u.Roles, ri.Name) {
				n++
			}
		}
		tabs = append(tabs, Tab{Title: ri.Name, Href: usersHref(ri.Name, q), Count: n, Active: role == ri.Name})
	}

	header := Header{
		Title:    s.t("Accounts"),
		Subtitle: s.t("Who can sign in and what they can open"),
		Actions:  []Button{{Text: s.t("+ Add an account"), Href: "#add"}},
	}
	s.render(w, r, user, "users", s.t("Accounts"), map[string]any{
		"Header": header.headerHTML(),
		"Users":  rows, "NewChoices": s.roleChoices(nil, full), "Catalog": s.roles.roles,
		"Tabs": tabs, "Q": q, "Role": role, "Total": len(users),
		"SearchPlaceholder": s.t("Email, phone, username"),
	})
}

// usersHref is the address of the account list for a role tab, keeping the search.
func usersHref(role, q string) string {
	v := url.Values{}
	if role != "" {
		v.Set("role", role)
	}
	if q != "" {
		v.Set("q", q)
	}
	if len(v) == 0 {
		return "/users"
	}
	return "/users?" + v.Encode()
}

// userMatches reports whether the email, phone or username of the account contains q.
func userMatches(u adminx.User, q string) bool {
	q = strings.ToLower(q)
	for _, f := range []string{u.Email, u.Phone, u.Username} {
		if f != "" && strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}

// secondLogin is a login of the account other than the one shown as its name.
func secondLogin(u adminx.User) string {
	name := u.Name()
	for _, f := range []string{u.Email, u.Phone, u.Username} {
		if f != "" && f != name {
			return f
		}
	}
	return ""
}

var ruMonths = [...]string{"янв", "фев", "мар", "апр", "мая", "июн", "июл", "авг", "сен", "окт", "ноя", "дек"}

// humanTime writes a last sign in the way a person says it: "today, 14:02", "yesterday,
// 18:20", "12 Dec", "12 Dec 2025" for another year; a zero time is "not signed in yet".
func humanTime(now, t time.Time, lang string) string {
	ru := lang == "ru"
	if t.IsZero() {
		if ru {
			return "ещё не входил"
		}
		return "never signed in"
	}
	t = t.In(now.Location())
	clock := t.Format("15:04")
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case day.Equal(today):
		if ru {
			return "сегодня, " + clock
		}
		return "today, " + clock
	case day.Equal(today.AddDate(0, 0, -1)):
		if ru {
			return "вчера, " + clock
		}
		return "yesterday, " + clock
	}
	month := t.Format("Jan")
	if ru {
		month = ruMonths[t.Month()-1]
	}
	if t.Year() != now.Year() {
		return fmt.Sprintf("%d %s %d", t.Day(), month, t.Year())
	}
	return fmt.Sprintf("%d %s", t.Day(), month)
}

// userRow is an account in the list with the role checkboxes of its form.
type userRow struct {
	adminx.User
	Choices  []roleChoice
	ReadOnly bool          // an admin account seen without admin: no forms
	Person   template.HTML // avatar, name and the second login
	LastSeen string
}

// roleChoice is a role checkbox: what the role is for, the pages it opens and whether
// the account has it.
type roleChoice struct {
	Name, Description string
	Pages             []string
	Checked, Unknown  bool
}

// roleChoices lists every role an account may have, with the ones it has checked. A role
// the account has but the project no longer knows stays on the list, marked unknown.
// Without withAdmin the admin box is left out: that account may not give the role.
func (s *server) roleChoices(have []string, withAdmin bool) []roleChoice {
	out := make([]roleChoice, 0, len(s.roles.roles))
	for _, r := range s.roles.roles {
		if r.Builtin && !withAdmin {
			continue
		}
		out = append(out, roleChoice{Name: r.Name, Description: r.Description, Pages: s.rolePages(r), Checked: slices.Contains(have, r.Name)})
	}
	for _, name := range have {
		if !s.roles.Known(name) {
			out = append(out, roleChoice{Name: name, Checked: true, Unknown: true})
		}
	}
	return out
}

// rolePages are the page titles a role opens; admin opens them all.
func (s *server) rolePages(r RoleInfo) []string {
	if !r.Builtin {
		return r.Pages
	}
	return []string{s.t("all pages")}
}

// formRoles reads the checked roles and refuses the ones the project does not know.
func (s *server) formRoles(r *http.Request) ([]string, error) {
	var roles []string
	for _, name := range r.Form["roles"] {
		if name = strings.TrimSpace(name); name != "" && !slices.Contains(roles, name) {
			roles = append(roles, name)
		}
	}
	for _, name := range roles {
		if !s.roles.Known(name) {
			return nil, fmt.Errorf(s.t("unknown role %q"), name)
		}
	}
	return roles, nil
}

func (s *server) createUser(w http.ResponseWriter, r *http.Request) {
	actor, _ := UserFrom(r.Context())

	_ = r.ParseForm()
	roles, err := s.formRoles(r)
	if err != nil {
		s.back(w, r, "users", "", err.Error())
		return
	}
	if !actor.Has(adminx.RoleAdmin) && slices.Contains(roles, adminx.RoleAdmin) {
		s.back(w, r, "users", "", s.t(errNoAdminGrant))
		return
	}
	created, err := s.auth.CreateAccount(r.Context(), adminx.NewAccount{
		Email: r.FormValue("email"), Phone: r.FormValue("phone"), Username: r.FormValue("username"),
		Password: r.FormValue("password"), Roles: roles,
	})
	if err != nil {
		s.back(w, r, "users", "", err.Error())
		return
	}
	s.record(r, actor, adminx.ActionUserCreate, created.Name(), strings.Join(roles, ", "))
	s.back(w, r, "users", fmt.Sprintf(s.t("%s added"), created.Name()), "")
}

func (s *server) updateUser(w http.ResponseWriter, r *http.Request) {
	actor, _ := UserFrom(r.Context())
	target, err := s.formUser(r)
	if err != nil {
		s.back(w, r, "users", "", err.Error())
		return
	}
	if s.touchesAdmin(actor, target) {
		s.back(w, r, "users", "", s.t(errAdminAccount))
		return
	}
	// The form of the page always sends roles_form: with no box checked there is no
	// roles field at all. A request without it (an old client) leaves the roles alone.
	roles, details := target.Roles, "logins"
	if r.FormValue("roles_form") != "" {
		if roles, err = s.formRoles(r); err != nil {
			s.back(w, r, "users", "", err.Error())
			return
		}
		// Taking admin from yourself would drop you out of this page.
		if target.ID == actor.ID && slices.Contains(target.Roles, adminx.RoleAdmin) && !slices.Contains(roles, adminx.RoleAdmin) {
			s.back(w, r, "users", "", s.t("you cannot take the admin role from your own account"))
			return
		}
		if !actor.Has(adminx.RoleAdmin) && slices.Contains(roles, adminx.RoleAdmin) {
			s.back(w, r, "users", "", s.t(errNoAdminGrant))
			return
		}
		// Taking the right to this page from yourself would drop you out of it too.
		managers := s.roles.managers()
		if target.ID == actor.ID && actor.HasAny(managers) && !(adminx.User{Roles: roles}).HasAny(managers) {
			s.back(w, r, "users", "", s.t("you cannot take the right to manage accounts from your own account"))
			return
		}
		details = "logins; roles: " + strings.Join(roles, ", ")
	}
	if err := s.auth.UpdateAccount(r.Context(), target.ID, r.FormValue("email"), r.FormValue("phone"), r.FormValue("username"), roles); err != nil {
		s.back(w, r, "users", "", err.Error())
		return
	}
	updated, err := s.users.ByID(r.Context(), target.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.record(r, actor, adminx.ActionUserUpdate, updated.Name(), details)
	s.back(w, r, "users", fmt.Sprintf(s.t("%s updated"), updated.Name()), "")
}

func (s *server) toggleUser(w http.ResponseWriter, r *http.Request) {
	actor, _ := UserFrom(r.Context())
	target, err := s.formUser(r)
	if err != nil {
		s.back(w, r, "users", "", err.Error())
		return
	}

	if s.touchesAdmin(actor, target) {
		s.back(w, r, "users", "", s.t(errAdminAccount))
		return
	}

	// Disabling your own account would lock you out of the panel.
	if target.ID == actor.ID {
		s.back(w, r, "users", "", s.t("you cannot disable your own account"))
		return
	}

	target.Disabled = !target.Disabled
	if err := s.users.Update(r.Context(), target); err != nil {
		s.back(w, r, "users", "", err.Error())
		return
	}
	state, message := "enabled", s.t("%s enabled")
	if target.Disabled {
		state, message = "disabled", s.t("%s disabled")
	}
	s.record(r, actor, adminx.ActionUserUpdate, target.Name(), state)
	s.back(w, r, "users", fmt.Sprintf(message, target.Name()), "")
}

func (s *server) deleteUser(w http.ResponseWriter, r *http.Request) {
	actor, _ := UserFrom(r.Context())
	target, err := s.formUser(r)
	if err != nil {
		s.back(w, r, "users", "", err.Error())
		return
	}
	if s.touchesAdmin(actor, target) {
		s.back(w, r, "users", "", s.t(errAdminAccount))
		return
	}
	if target.ID == actor.ID {
		s.back(w, r, "users", "", s.t("you cannot delete your own account"))
		return
	}
	if err := s.users.Delete(r.Context(), target.ID); err != nil {
		s.back(w, r, "users", "", err.Error())
		return
	}
	s.record(r, actor, adminx.ActionUserDelete, target.Name(), "")
	s.back(w, r, "users", fmt.Sprintf(s.t("%s deleted"), target.Name()), "")
}

const (
	errNoAdminGrant = "only an admin can give the admin role"
	errAdminAccount = "only an admin can change an admin account"
)

// touchesAdmin reports whether an actor without admin goes for an admin account.
func (s *server) touchesAdmin(actor, target adminx.User) bool {
	return !actor.Has(adminx.RoleAdmin) && target.Has(adminx.RoleAdmin)
}

func (s *server) formUser(r *http.Request) (adminx.User, error) {
	id, err := strconv.ParseInt(r.FormValue("id"), 10, 64)
	if err != nil {
		return adminx.User{}, errors.New("bad account id")
	}
	return s.users.ByID(r.Context(), id)
}

func (s *server) showAudit(w http.ResponseWriter, r *http.Request) {
	user, _ := UserFrom(r.Context())

	const perPage = 50
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	entries, err := s.audit.List(r.Context(), perPage, before)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	data := map[string]any{"Entries": entries}
	if len(entries) == perPage {
		data["Next"] = entries[len(entries)-1].ID
	}
	s.render(w, r, user, "audit", s.t("Audit log"), data)
}

// record writes to the audit log. A failure here must not break the action that has
// already happened, so it is logged rather than returned.
func (s *server) record(r *http.Request, user adminx.User, action, target, details string) {
	err := s.audit.Add(r.Context(), adminx.AuditEntry{
		At: time.Now(), Actor: user.Name(), Action: action,
		Target: target, Details: details, IP: clientIP(r),
	})
	if err != nil {
		s.log.Error("failed to write to the audit log", "action", action, "err", err)
	}
}

type pageData struct {
	Service  string
	Logo     string // the text of the logo plate
	Initials string // the avatar of the account
	Brand    string // the name of a branded menu, empty for the plain service name
	Caption  string
	Title    string
	User     adminx.User
	Nav      []navItem
	CSRF     string
	Message  string
	Error    string
	Data     map[string]any
}

type navItem struct {
	Title  string
	Path   string
	Active bool
	Sep    bool          // a separator goes before the item
	Group  string        // a group heading goes before the item
	Icon   template.HTML // the icon of the item
	Count  int           // the badge; zero means none
}

func (s *server) render(w http.ResponseWriter, r *http.Request, user adminx.User, name, title string, data map[string]any) {
	tmpl, ok := s.tmpl[name]
	if !ok {
		s.fail(w, r, fmt.Errorf("admin: no page %q", name))
		return
	}
	if data == nil {
		data = map[string]any{}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	err := tmpl.ExecuteTemplate(w, "layout", pageData{
		Service:  s.service,
		Logo:     s.logo(),
		Initials: initials(user.Name()),
		Brand:    s.brand,
		Caption:  s.cfg.Theme.Caption,
		Title:    title,
		User:     user,
		Nav:      s.nav(r, user),
		CSRF:     adminx.SessionID(sessionToken(r)),
		Message:  r.URL.Query().Get("ok"),
		Error:    r.URL.Query().Get("error"),
		Data:     data,
	})
	if err != nil {
		s.log.Error("failed to render a page", "page", name, "err", err)
	}
}

func (s *server) renderLogin(w http.ResponseWriter, r *http.Request, next, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	err := s.login.ExecuteTemplate(w, "login", loginData{
		Service: s.service,
		Logo:    s.logo(),
		Brand:   s.brand,
		Caption: s.cfg.Theme.Caption,
		Error:   s.t(message),
		Next:    next,
	})
	if err != nil {
		s.log.Error("failed to render the sign in page", "err", err)
	}
}

// loginData is what the sign in page needs: there is no session and no menu yet.
type loginData struct {
	Service string
	Logo    string
	Brand   string
	Caption string
	Error   string
	Next    string
}

// nav is the menu: the pages of the panel plus the project pages this account may open.
//
// Order: the overview, project pages without a group, project groups in the order of
// first use, then the "System" group (project pages that name it, then the panel's own
// pages). With PagesFirst the project pages go on top and the overview and the system
// group below a separator.
func (s *server) nav(r *http.Request, user adminx.User) []navItem {
	system := s.t("System")
	item := func(title, path, icon string) navItem {
		return navItem{Title: title, Path: path, Icon: Icon(icon)}
	}

	overview := item(s.t("Overview"), "/", "home")

	var own []navItem
	if user.Has(adminx.RoleAdmin) {
		own = append(own,
			item(s.t("Settings"), "/settings", "gear"),
			item(s.t("Accounts"), "/users", "users"),
			item(s.t("Audit"), "/audit", "list"),
		)
	} else if user.HasAny(s.roles.managers()) {
		own = append(own, item(s.t("Accounts"), "/users", "users"))
	}

	var plain, sys []navItem
	var groups []string
	byGroup := map[string][]navItem{}
	for _, p := range s.pages {
		if !user.HasAny(p.Roles) {
			continue
		}
		it := item(p.Title, p.Path, p.Icon)
		if p.Count != nil {
			if n := p.Count.Count(r); n > 0 {
				it.Count = n
			}
		}
		switch g := p.Group; {
		case g == "":
			plain = append(plain, it)
		case g == system || g == "System":
			sys = append(sys, it)
		default:
			if _, seen := byGroup[g]; !seen {
				groups = append(groups, g)
			}
			byGroup[g] = append(byGroup[g], it)
		}
	}

	project := plain
	for _, g := range groups {
		its := byGroup[g]
		its[0].Group = g
		project = append(project, its...)
	}
	tail := append(sys, own...)
	if len(tail) > 0 {
		tail[0].Group = system
	}

	var items []navItem
	if s.cfg.Theme.PagesFirst && len(project) > 0 {
		overview.Sep = true
		items = append(project, overview)
	} else {
		items = append([]navItem{overview}, project...)
	}
	items = append(items, tail...)

	for i := range items {
		items[i].Active = items[i].Path == r.URL.Path || (strings.HasSuffix(items[i].Path, "/") && items[i].Path != "/" && strings.HasPrefix(r.URL.Path, items[i].Path))
	}
	return items
}

// back returns to a page with a banner. Redirecting after a form means a refresh does
// not repeat the action.
func (s *server) back(w http.ResponseWriter, r *http.Request, page, ok, failure string) {
	q := url.Values{}
	if ok != "" {
		q.Set("ok", ok)
	}
	if failure != "" {
		q.Set("error", failure)
	}
	target := "/" + page
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *server) fail(w http.ResponseWriter, _ *http.Request, err error) {
	s.log.Error("the admin panel could not serve a request", "err", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

func (s *server) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: !s.cfg.Insecure, SameSite: http.SameSiteStrictMode,
	})
}

func (s *server) sessionTTL() time.Duration {
	if s.cfg.SessionTTL > 0 {
		return s.cfg.SessionTTL
	}
	return adminx.DefaultSessionTTL
}

func sessionToken(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// safeNext keeps a redirect inside the panel: an open redirect would hand the sign in
// page to somebody else's site.
func safeNext(next string) string {
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		return "/"
	}
	return next
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// validatePagePath is called when a project registers a page: a page that shadows the
// sign in would lock everyone out, and that must fail loudly at startup.
func validatePagePath(path string) error {
	if !strings.HasPrefix(path, "/") {
		return fmt.Errorf("admin: page path %q must start with /", path)
	}
	if slices.Contains(reserved, strings.TrimSuffix(path, "/")) {
		return fmt.Errorf("admin: page path %q is used by the panel itself", path)
	}
	return nil
}

// serverKey carries the panel through the request context of project pages.
type serverKey struct{}

// CSRFField is the form field every POST form of the panel carries.
const CSRFField = "csrf"

// CSRFToken returns the value of the CSRF field for a form on a project page.
func CSRFToken(r *http.Request) string { return adminx.SessionID(sessionToken(r)) }

// Render draws a project page inside the panel: the menu, the account, the banners of
// ?ok= and ?error=, and the body the project renders.
func Render(w http.ResponseWriter, r *http.Request, title string, body func(w io.Writer) error) {
	s, ok := r.Context().Value(serverKey{}).(*server)
	user, _ := UserFrom(r.Context())
	if !ok {
		http.Error(w, "admin: Render is for pages registered with AddPage", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := body(&buf); err != nil {
		s.fail(w, r, fmt.Errorf("admin: page %s: %w", r.URL.Path, err))
		return
	}
	// #nosec G203 -- the body is rendered by the project's own templates, which escape it.
	s.render(w, r, user, "project", title, map[string]any{"Body": template.HTML(buf.String())})
}

// Record writes an action of a project page to the audit log: who, what, on what, and
// what changed, the way the panel records its own actions.
func Record(r *http.Request, action, target, details string) {
	s, ok := r.Context().Value(serverKey{}).(*server)
	if !ok {
		return
	}
	user, _ := UserFrom(r.Context())
	s.record(r, user, action, target, details)
}

// logo is the text of the logo plate in the menu and on the sign in card.
func (s *server) logo() string {
	return logoText(s.cfg.Theme.Logo, cmp.Or(s.brand, s.service))
}

// overviewBlocks draws the blocks of the project for this account. A block that fails
// shows an error banner in its place, so one bad block does not take the page down.
func (s *server) overviewBlocks(r *http.Request, user adminx.User) []template.HTML {
	var out []template.HTML
	for _, b := range s.cfg.Overview {
		if !user.HasAny(b.Roles) {
			continue
		}
		html, err := b.Render(r)
		if err != nil {
			s.log.Error("failed to render an overview block", "err", err)
			html = template.HTML(`<div class="banner error">` + template.HTMLEscapeString(s.t("The block failed to load")) + `</div>`)
		}
		out = append(out, html)
	}
	return out
}
