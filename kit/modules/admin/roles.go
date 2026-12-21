package admin

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/aidarbn/platform-go/kit/adminx"
)

// Role describes a role of the project for the accounts form: its name and what it is
// for. The pages it opens come from the pages' Roles.
type Role struct {
	Name        string
	Description string
}

func (r Role) validate() error {
	switch {
	case r.Name == "":
		return errors.New("admin: a role needs a name")
	case r.Name == adminx.RoleAdmin:
		return errors.New("admin: the role admin is built in")
	case strings.ContainsAny(r.Name, ", \t\r\n"):
		return fmt.Errorf("admin: the role name %q must not contain commas or spaces", r.Name)
	}
	return nil
}

// RoleInfo is a role in the catalogue: what it is for and which pages it opens.
type RoleInfo struct {
	Name        string
	Description string
	Builtin     bool     // admin
	Described   bool     // registered with AddRole (or built in)
	Pages       []string // titles of the pages that list the role
}

// roleCatalog is the list of roles an account may have: admin first, then the roles
// registered with AddRole, then those only mentioned in Page.Roles.
type roleCatalog struct {
	roles []RoleInfo
}

func newRoleCatalog(registered []Role, pages []Page, adminDescription string) roleCatalog {
	c := roleCatalog{roles: []RoleInfo{{Name: adminx.RoleAdmin, Description: adminDescription, Builtin: true, Described: true}}}
	for _, r := range registered {
		c.roles = append(c.roles, RoleInfo{Name: r.Name, Description: r.Description, Described: true})
	}
	for _, p := range pages {
		for _, name := range p.Roles {
			if name == adminx.RoleAdmin {
				continue
			}
			i := slices.IndexFunc(c.roles, func(r RoleInfo) bool { return r.Name == name })
			if i < 0 {
				c.roles = append(c.roles, RoleInfo{Name: name})
				i = len(c.roles) - 1
			}
			if !slices.Contains(c.roles[i].Pages, p.Title) {
				c.roles[i].Pages = append(c.roles[i].Pages, p.Title)
			}
		}
	}
	return c
}

// Known reports whether the role may be given to an account.
func (c roleCatalog) Known(name string) bool {
	return slices.ContainsFunc(c.roles, func(r RoleInfo) bool { return r.Name == name })
}

// Check returns an error naming the first unknown role.
func (c roleCatalog) Check(names []string) error {
	for _, n := range names {
		if !c.Known(n) {
			return fmt.Errorf("unknown role %q", n)
		}
	}
	return nil
}
