package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/terrylinooo/shieldon.go/branding"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/atomicfile"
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

// roleList returns the roles of names that this version knows, once
// each, in enums.Roles order.
func roleList(names []string) []enums.Role {
	roles := make([]enums.Role, 0, len(names))
	for _, name := range names {
		if role, ok := enums.ParseRole(name); ok {
			roles = append(roles, role)
		}
	}
	return ordered(roles)
}

// roleJSON is roles as the stores keep them: a JSON list of their values,
// once each, in enums.Roles order.
func roleJSON(roles []enums.Role) string {
	names := []string{}
	for _, role := range ordered(roles) {
		names = append(names, string(role))
	}
	return list(names)
}

// ErrPolicyFile is wrapped by the error a FileTwoFactorPolicy returns
// when its file cannot be read as a policy file.
var ErrPolicyFile = errors.New("panel: unreadable two-factor policy file")

// FileTwoFactorPolicy keeps the two-factor policy in a JSON file
// ({"roles": ["admin"]}), written at once (a temporary file renamed over
// it), mode 0600, beside a FileAccountStore's file. A missing file is no
// role; a role this version does not know is left out. Safe for
// concurrent use within a process.
type FileTwoFactorPolicy struct {
	mu   sync.Mutex
	path string
}

// NewFileTwoFactorPolicy returns a policy over the file at path, created
// with its directory when the policy is first set.
func NewFileTwoFactorPolicy(path string) *FileTwoFactorPolicy {
	return &FileTwoFactorPolicy{path: path}
}

var _ TwoFactorPolicy = (*FileTwoFactorPolicy)(nil)

type policyFile struct {
	Roles     []string `json:"roles"`
	UpdatedAt int64    `json:"updated_at"`
}

// Roles implements TwoFactorPolicy.
func (p *FileTwoFactorPolicy) Roles(context.Context) ([]enums.Role, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	data, err := os.ReadFile(p.path)
	if errors.Is(err, fs.ErrNotExist) {
		return []enums.Role{}, nil
	}
	if err != nil {
		return nil, err
	}
	var file policyFile
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("%w %s: %v", ErrPolicyFile, p.path, err)
	}
	return roleList(file.Roles), nil
}

// SetRoles implements TwoFactorPolicy.
func (p *FileTwoFactorPolicy) SetRoles(_ context.Context, roles []enums.Role, at time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	data := fmt.Sprintf("{\n  \"roles\": %s,\n  \"updated_at\": %d\n}\n", roleJSON(roles), at.Unix())
	dir := filepath.Dir(p.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return atomicfile.Write(dir, ".two-factor-policy-*", p.path, []byte(data), 0o600)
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
