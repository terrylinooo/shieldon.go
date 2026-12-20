// Package access holds the permission matrix of the admin panel and its API
// keys (src/Core/Access in PHP), and the presets of the roles.
package access

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/terrylinooo/shieldon.go/enums"
)

// ErrInvalidPermission is wrapped by the error Of returns for a string that
// is not a permission of the matrix.
var ErrInvalidPermission = errors.New("access: not a permission")

type permissionError struct{ permission string }

func (e *permissionError) Error() string {
	return fmt.Sprintf(`"%s" is not a permission; use "resource:action", such as "rules:view".`, e.permission)
}

func (e *permissionError) Unwrap() error { return ErrInvalidPermission }

// Permissions is a set of "resource:action" permissions (rules:create,
// edge:sync), each one of the matrix enums.AccessResource.Actions defines.
// It is kept in matrix order, without duplicates, so two equal sets compare
// and serialise alike. The zero value is the empty set.
type Permissions struct {
	list []string
}

// Matrix returns every permission of the matrix, in its order.
func Matrix() []string {
	var all []string
	for _, resource := range enums.AccessResources() {
		for _, action := range resource.Actions() {
			all = append(all, resource.Permission(action))
		}
	}
	return all
}

// All returns the set of every permission.
func All() Permissions { return Permissions{list: Matrix()} }

// None returns the empty set.
func None() Permissions { return Permissions{} }

// Of returns the set of the given permissions. A string that is not a
// permission of the matrix is an error wrapping ErrInvalidPermission.
func Of(permissions ...string) (Permissions, error) {
	wanted := map[string]bool{}
	for _, p := range permissions {
		if !IsValid(p) {
			return Permissions{}, &permissionError{permission: p}
		}
		wanted[p] = true
	}
	var list []string
	for _, p := range Matrix() {
		if wanted[p] {
			list = append(list, p)
		}
	}
	return Permissions{list: list}, nil
}

// Lenient is like Of, but drops what is not a permission (a stored set
// written by an older version, say) instead of refusing it.
func Lenient(permissions ...string) Permissions {
	valid := slices.DeleteFunc(slices.Clone(permissions), func(p string) bool { return !IsValid(p) })
	set, _ := Of(valid...)
	return set
}

// LenientValues is Lenient for decoded values (a JSON list): entries that
// are not strings are dropped too.
func LenientValues(values []any) Permissions {
	var strs []string
	for _, v := range values {
		if s, ok := v.(string); ok {
			strs = append(strs, s)
		}
	}
	return Lenient(strs...)
}

// IsValid reports whether permission is one of the matrix.
func IsValid(permission string) bool { return slices.Contains(Matrix(), permission) }

// Allows reports whether the set holds the permission of action on
// resource.
func (p Permissions) Allows(resource enums.AccessResource, action enums.AccessAction) bool {
	return p.Has(resource.Permission(action))
}

// Has reports whether the set holds permission.
func (p Permissions) Has(permission string) bool { return slices.Contains(p.list, permission) }

// Contains reports whether every permission of other is in this set.
func (p Permissions) Contains(other Permissions) bool {
	for _, permission := range other.list {
		if !p.Has(permission) {
			return false
		}
	}
	return true
}

// Without returns this set without any permission on resources.
func (p Permissions) Without(resources ...enums.AccessResource) Permissions {
	list := slices.DeleteFunc(slices.Clone(p.list), func(permission string) bool {
		for _, r := range resources {
			if strings.HasPrefix(permission, string(r)+":") {
				return true
			}
		}
		return false
	})
	return Permissions{list: list}
}

// Intersect returns the permissions both sets hold.
func (p Permissions) Intersect(other Permissions) Permissions {
	list := slices.DeleteFunc(slices.Clone(p.list), func(permission string) bool { return !other.Has(permission) })
	return Permissions{list: list}
}

// Equal reports whether the two sets hold the same permissions.
func (p Permissions) Equal(other Permissions) bool { return slices.Equal(p.list, other.list) }

// List returns the permissions in matrix order (never nil).
func (p Permissions) List() []string {
	if p.list == nil {
		return []string{}
	}
	return slices.Clone(p.list)
}
