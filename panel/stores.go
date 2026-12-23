package panel

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/terrylinooo/shieldon.go/branding"
	"github.com/terrylinooo/shieldon.go/enums"
)

// TwoFactorPolicy keeps the roles an Owner requires two-factor
// authentication of (PHP TwoFactorPolicy). An account of such a role
// without it is sent to the setup right after its password, and can do
// nothing else until it is on.
type TwoFactorPolicy interface {
	// Roles returns the roles required to use it, in enums.Roles order.
	Roles(ctx context.Context) ([]enums.Role, error)
	// SetRoles replaces them.
	SetRoles(ctx context.Context, roles []enums.Role, at time.Time) error
}

// MemoryTwoFactorPolicy keeps the policy in memory. Safe for concurrent
// use.
type MemoryTwoFactorPolicy struct {
	mu    sync.Mutex
	roles []enums.Role
}

// NewMemoryTwoFactorPolicy returns a policy that requires it of roles.
func NewMemoryTwoFactorPolicy(roles ...enums.Role) *MemoryTwoFactorPolicy {
	p := &MemoryTwoFactorPolicy{}
	p.roles = ordered(roles)
	return p
}

var _ TwoFactorPolicy = (*MemoryTwoFactorPolicy)(nil)

// Roles implements TwoFactorPolicy.
func (p *MemoryTwoFactorPolicy) Roles(context.Context) ([]enums.Role, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.roles), nil
}

// SetRoles implements TwoFactorPolicy.
func (p *MemoryTwoFactorPolicy) SetRoles(_ context.Context, roles []enums.Role, _ time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.roles = ordered(roles)
	return nil
}

// ordered returns the known roles among roles, once each, in enums.Roles
// order.
func ordered(roles []enums.Role) []enums.Role {
	out := []enums.Role{}
	for _, role := range enums.Roles() {
		if slices.Contains(roles, role) {
			out = append(out, role)
		}
	}
	return out
}

// LogoStore holds the logo uploaded on the Settings screen. The upload
// and its removal come with the settings API; until then the panel only
// reads the store, and without one (Options.Logo nil) it shows
// Shieldon's own logo and GET /logo answers 404.
type LogoStore interface {
	// Logo returns the uploaded logo, and false when there is none.
	Logo(ctx context.Context) (branding.Logo, bool, error)
}

// noLogo is the store of a panel without Options.Logo.
type noLogo struct{}

func (noLogo) Logo(context.Context) (branding.Logo, bool, error) { return branding.Logo{}, false, nil }
