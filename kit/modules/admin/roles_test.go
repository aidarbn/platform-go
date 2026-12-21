package admin_test

import (
	"testing"

	"github.com/aidarbn/platform-go/kit/modules/admin"
)

func TestAddRoleRejectsBadRoles(t *testing.T) {
	for name, role := range map[string]admin.Role{
		"empty":      {Name: ""},
		"admin":      {Name: "admin"},
		"comma":      {Name: "a,b"},
		"whitespace": {Name: "a b"},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("want a panic")
				}
			}()
			var r admin.Registry
			r.AddRole(role)
		})
	}
}

func TestAddRoleRejectsDuplicate(t *testing.T) {
	var r admin.Registry
	r.AddRole(admin.Role{Name: "operator"})
	defer func() {
		if recover() == nil {
			t.Fatal("want a panic")
		}
	}()
	r.AddRole(admin.Role{Name: "operator"})
}
