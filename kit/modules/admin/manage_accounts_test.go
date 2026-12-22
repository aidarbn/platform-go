package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aidarbn/platform-go/kit/adminx"
	"github.com/aidarbn/platform-go/kit/modules/admin"
)

func distributorConfig() admin.Config {
	return admin.Config{Insecure: true, SessionTTL: time.Hour, Roles: []admin.Role{
		{Name: "distributor", Description: "Runs the business", ManageAccounts: true},
		{Name: "support", Description: "Answers customers"},
	}}
}

// distributorPanel is a panel with a signed in distributor account.
func distributorPanel(t *testing.T) (*panel, string, adminx.User) {
	t.Helper()
	p := newPanelWith(t, distributorConfig(), orders())
	me, err := p.store.Create(context.Background(), adminx.User{Email: "dist@example.com", PasswordHash: testHash(), Roles: []string{"distributor"}})
	if err != nil {
		t.Fatal(err)
	}
	return p, p.login("dist@example.com", "hunter2"), me
}

func TestManagerSeesAccountsButNotSettingsOrAudit(t *testing.T) {
	p, _, _ := distributorPanel(t)

	code, body := p.get("/users")
	if code != http.StatusOK {
		t.Fatalf("/users = %d", code)
	}
	if !strings.Contains(body, `href="/users"`) {
		t.Errorf("no Accounts in the menu:\n%s", body)
	}
	if strings.Contains(body, `href="/settings"`) || strings.Contains(body, `href="/audit"`) {
		t.Error("settings or audit in the menu")
	}
	if strings.Contains(body, `name="roles" value="admin"`) {
		t.Error("the admin checkbox is shown")
	}
	for _, path := range []string{"/settings", "/audit"} {
		if code, _ := p.get(path); code != http.StatusForbidden {
			t.Errorf("%s = %d", path, code)
		}
	}
}

func TestRoleWithoutManageAccountsHasNoUsers(t *testing.T) {
	p := newPanelWith(t, distributorConfig())
	p.login("support@example.com", "hunter2")
	if code, _ := p.get("/users"); code != http.StatusForbidden {
		t.Errorf("/users = %d", code)
	}
}

func TestManagerCannotGiveAdmin(t *testing.T) {
	p, csrf, me := distributorPanel(t)
	ctx := context.Background()

	_, body := p.post("/users/create", url.Values{"csrf": {csrf}, "email": {"new@example.com"}, "password": {"letmein1"}, "roles": {"admin"}})
	if !strings.Contains(body, "only an admin can give the admin role") {
		t.Errorf("no error:\n%s", body)
	}
	if _, err := p.store.ByEmail(ctx, "new@example.com"); err == nil {
		t.Error("the account was created")
	}

	// Giving admin to yourself.
	p.post("/users/update", url.Values{"csrf": {csrf}, "id": {itoa(me.ID)}, "email": {"dist@example.com"}, "roles_form": {"1"}, "roles": {"distributor", "admin"}})
	if got, _ := p.store.ByID(ctx, me.ID); got.Has(adminx.RoleAdmin) {
		t.Error("the manager gave itself admin")
	}
}

func TestManagerManagesOrdinaryAccounts(t *testing.T) {
	p, csrf, _ := distributorPanel(t)
	ctx := context.Background()

	if _, body := p.post("/users/create", url.Values{"csrf": {csrf}, "email": {"new@example.com"}, "password": {"letmein1"}, "roles": {"distributor", "support"}}); !strings.Contains(body, "new@example.com") {
		t.Fatalf("not created:\n%s", body)
	}
	created, err := p.store.ByEmail(ctx, "new@example.com")
	if err != nil {
		t.Fatal(err)
	}

	p.post("/users/update", url.Values{"csrf": {csrf}, "id": {itoa(created.ID)}, "email": {"new2@example.com"}, "roles_form": {"1"}, "roles": {"support"}})
	if got, _ := p.store.ByID(ctx, created.ID); got.Email != "new2@example.com" || len(got.Roles) != 1 {
		t.Errorf("not updated: %+v", got)
	}
	p.post("/users/toggle", url.Values{"csrf": {csrf}, "id": {itoa(created.ID)}})
	if got, _ := p.store.ByID(ctx, created.ID); !got.Disabled {
		t.Error("not disabled")
	}
	p.post("/users/delete", url.Values{"csrf": {csrf}, "id": {itoa(created.ID)}})
	if _, err := p.store.ByID(ctx, created.ID); err == nil {
		t.Error("not deleted")
	}
}

func TestManagerCannotTouchAdminAccount(t *testing.T) {
	p, csrf, _ := distributorPanel(t)
	ctx := context.Background()
	root, _ := p.store.ByEmail(ctx, "admin@example.com")

	// The admin row is read only: no edit form (its email input) is rendered.
	_, page := p.get("/users")
	if strings.Contains(page, `value="admin@example.com"`) || !strings.Contains(page, `value="dist@example.com"`) {
		t.Error("the admin row has an edit form or the others have none")
	}

	_, body := p.post("/users/update", url.Values{"csrf": {csrf}, "id": {itoa(root.ID)}, "email": {"hacked@example.com"}, "roles_form": {"1"}, "roles": {"support"}})
	if !strings.Contains(body, "only an admin can change an admin account") {
		t.Errorf("no error:\n%s", body)
	}
	p.post("/users/toggle", url.Values{"csrf": {csrf}, "id": {itoa(root.ID)}})
	p.post("/users/delete", url.Values{"csrf": {csrf}, "id": {itoa(root.ID)}})

	got, err := p.store.ByID(ctx, root.ID)
	if err != nil {
		t.Fatalf("the admin was deleted: %v", err)
	}
	if got.Email != "admin@example.com" || got.Disabled || !got.Has(adminx.RoleAdmin) {
		t.Errorf("the admin changed: %+v", got)
	}
}

func TestManagerCannotTakeTheRightFromItself(t *testing.T) {
	p, csrf, me := distributorPanel(t)

	_, body := p.post("/users/update", url.Values{"csrf": {csrf}, "id": {itoa(me.ID)}, "email": {"dist@example.com"}, "roles_form": {"1"}, "roles": {"support"}})
	if !strings.Contains(body, "cannot take the right to manage accounts") {
		t.Errorf("no error:\n%s", body)
	}
	if got, _ := p.store.ByID(context.Background(), me.ID); len(got.Roles) != 1 || got.Roles[0] != "distributor" {
		t.Errorf("roles = %v", got.Roles)
	}
}

func TestAdminStillDoesEverything(t *testing.T) {
	p := newPanelWith(t, distributorConfig())
	csrf := p.login("admin@example.com", "hunter2")
	ctx := context.Background()

	_, body := p.get("/users")
	if !strings.Contains(body, `name="roles" value="admin"`) {
		t.Error("no admin checkbox for admin")
	}
	p.post("/users/create", url.Values{"csrf": {csrf}, "email": {"a2@example.com"}, "password": {"letmein1"}, "roles": {"admin"}})
	a2, err := p.store.ByEmail(ctx, "a2@example.com")
	if err != nil || !a2.Has(adminx.RoleAdmin) {
		t.Fatalf("admin account not created: %v", err)
	}
	p.post("/users/toggle", url.Values{"csrf": {csrf}, "id": {itoa(a2.ID)}})
	if got, _ := p.store.ByID(ctx, a2.ID); !got.Disabled {
		t.Error("admin could not disable an admin account")
	}
}

func TestCatalogListsManageAccounts(t *testing.T) {
	p := newPanelWith(t, distributorConfig())
	p.login("admin@example.com", "hunter2")
	if _, body := p.get("/users"); !strings.Contains(body, "Accounts</td>") && !strings.Contains(body, ">Accounts<") {
		t.Errorf("no Accounts among the pages of the role:\n%s", body)
	}
}

func TestUsersTabsAndSearch(t *testing.T) {
	p, csrf, _ := distributorPanel(t)
	p.post("/users/create", url.Values{"csrf": {csrf}, "email": {"sup@example.com"}, "phone": {"+77015551240"}, "password": {"letmein1"}, "roles": {"support"}})

	_, all := p.get("/users")
	for _, want := range []string{"dist@example.com", "sup@example.com", `class="tabs"`, `<i>2</i>`, `<i>1</i>`, "never signed in"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q on /users:\n%s", want, all)
		}
	}

	_, byRole := p.get("/users?role=support")
	if !strings.Contains(byRole, "sup@example.com") || strings.Contains(byRole, "<b>dist@example.com</b>") {
		t.Errorf("?role=support:\n%s", byRole)
	}

	_, found := p.get("/users?q=5551240")
	if !strings.Contains(found, "sup@example.com") || strings.Contains(found, "<b>dist@example.com</b>") {
		t.Errorf("?q= by phone:\n%s", found)
	}

	_, none := p.get("/users?q=nobody-here")
	if strings.Contains(none, "<b>sup@example.com</b>") || !strings.Contains(none, "No accounts found.") {
		t.Errorf("?q= without a match:\n%s", none)
	}
}
