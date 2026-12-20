package access

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/enums"
)

func mustOf(t *testing.T, permissions ...string) Permissions {
	t.Helper()
	p, err := Of(permissions...)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestListsEveryResourceAndActionOfTheMatrixInOrder(t *testing.T) {
	want := []string{
		"dashboard:view",
		"rules:view", "rules:create", "rules:update", "rules:delete",
		"logs:view", "logs:export",
		"edge:view", "edge:create", "edge:update", "edge:delete", "edge:sync", "edge:test",
		"edge_credentials:view", "edge_credentials:update",
		"settings:view", "settings:update",
		"components:view", "components:create", "components:update", "components:delete",
		"users:view", "users:create", "users:update", "users:delete",
		"api_keys:view", "api_keys:create", "api_keys:update", "api_keys:delete",
		"audit:view",
		"approvals:view", "approvals:update",
		"system:view",
	}
	if got := Matrix(); !slices.Equal(got, want) {
		t.Errorf("Matrix() = %q", got)
	}
	if !slices.Equal(All().List(), Matrix()) {
		t.Error("All() is not the matrix")
	}
	if got := None().List(); got == nil || len(got) != 0 {
		t.Errorf("None().List() = %#v", got)
	}
}

func TestKeepsASetInMatrixOrderWithoutDuplicates(t *testing.T) {
	set := mustOf(t, "logs:view", "rules:create", "logs:view", "dashboard:view")
	if got := set.List(); !slices.Equal(got, []string{"dashboard:view", "rules:create", "logs:view"}) {
		t.Errorf("List() = %q", got)
	}
	if !set.Has("logs:view") || set.Has("logs:export") {
		t.Error("unexpected Has")
	}
	if !set.Allows(enums.AccessResourceRules, enums.AccessActionCreate) || set.Allows(enums.AccessResourceRules, enums.AccessActionDelete) {
		t.Error("unexpected Allows")
	}
	if !set.Equal(mustOf(t, "dashboard:view", "logs:view", "rules:create")) || set.Equal(None()) {
		t.Error("unexpected Equal")
	}
	// List returns a copy.
	set.List()[0] = "changed"
	if set.List()[0] != "dashboard:view" {
		t.Error("List() exposed the set")
	}
}

func TestRefusesWhatIsNotAPermissionOrDropsItWhenLenient(t *testing.T) {
	for _, bad := range []string{"rules:sync", "dashboard", "nothing:view", "RULES:VIEW"} {
		_, err := Of("rules:view", bad)
		if !errors.Is(err, ErrInvalidPermission) || !strings.Contains(err.Error(), "is not a permission") {
			t.Errorf("Of(%q) err = %v", bad, err)
		}
		if got := Lenient("rules:view", bad).List(); !slices.Equal(got, []string{"rules:view"}) {
			t.Errorf("Lenient(%q) = %q", bad, got)
		}
	}
	_, err := Of("rules:sync")
	if got, want := err.Error(), `"rules:sync" is not a permission; use "resource:action", such as "rules:view".`; got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
	// PHP's other bad values, 42 and null, are not strings: decoded values
	// go through LenientValues.
	for _, bad := range []any{42, nil, "rules:sync"} {
		if got := LenientValues([]any{"rules:view", bad}).List(); !slices.Equal(got, []string{"rules:view"}) {
			t.Errorf("LenientValues(%v) = %q", bad, got)
		}
	}
}

func TestComparesNarrowsAndIntersectsSets(t *testing.T) {
	operator := Preset(enums.RoleOperator)
	viewer := Preset(enums.RoleViewer)
	if !operator.Contains(viewer.Without(enums.AccessResourceRules, enums.AccessResourceEdge)) {
		t.Error("operator should contain the narrowed viewer")
	}
	if viewer.Contains(operator) {
		t.Error("viewer should not contain operator")
	}
	want := []string{"dashboard:view", "rules:view", "logs:view", "edge:view", "edge_credentials:view", "settings:view", "components:view", "approvals:view"}
	if got := operator.Intersect(viewer).List(); !slices.Equal(got, want) {
		t.Errorf("Intersect = %q", got)
	}
	if All().Without(enums.AccessResourceUsers, enums.AccessResourceAudit).Has("users:view") {
		t.Error("Without(users, audit) kept users:view")
	}
	if !All().Without(enums.AccessResourceUsers).Has("audit:view") {
		t.Error("Without(users) dropped audit:view")
	}
}

func TestPresetsTheRolesAndKeepsUsersToOwners(t *testing.T) {
	if !Preset(enums.RoleOwner).Equal(All()) {
		t.Error("owner preset is not every permission")
	}
	if !slices.Equal(Preset(enums.RoleAdmin).List(), All().Without(enums.AccessResourceUsers).List()) {
		t.Error("admin preset")
	}
	if got, want := Preset(enums.RoleOperator).List(), []string{
		"dashboard:view",
		"rules:view", "rules:create", "rules:update", "rules:delete",
		"logs:view", "logs:export",
		"edge:view", "edge:create", "edge:update", "edge:delete", "edge:sync", "edge:test",
		"edge_credentials:view", "settings:view", "components:view",
		"api_keys:view", "api_keys:create", "api_keys:delete",
		"approvals:view", "approvals:update",
	}; !slices.Equal(got, want) {
		t.Errorf("operator preset = %q", got)
	}
	if got, want := Preset(enums.RoleViewer).List(), []string{
		"dashboard:view", "rules:view", "logs:view", "edge:view", "edge_credentials:view", "settings:view", "components:view", "approvals:view",
	}; !slices.Equal(got, want) {
		t.Errorf("viewer preset = %q", got)
	}
	none := None()
	all := All()
	if !Grant(enums.RoleOwner, &none).Equal(All()) {
		t.Error("an owner is granted everything")
	}
	if !Grant(enums.RoleViewer, nil).Equal(Preset(enums.RoleViewer)) {
		t.Error("a nil choice grants the preset")
	}
	if Grant(enums.RoleAdmin, &all).Has("users:create") {
		t.Error("an admin was granted users:create")
	}
	chosen := mustOf(t, "users:view", "logs:view")
	if got := Grant(enums.RoleOperator, &chosen).List(); !slices.Equal(got, []string{"logs:view"}) {
		t.Errorf("operator grant = %q", got)
	}
	for _, role := range enums.Roles() {
		if Preset(role).Has("users:view") != (role == enums.RoleOwner) {
			t.Errorf("%s preset users:view", role)
		}
	}
	if got := Preset(enums.Role("guest")).List(); len(got) != 0 {
		t.Errorf("unknown role preset = %q", got)
	}
}
