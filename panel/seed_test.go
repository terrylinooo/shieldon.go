package panel

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/access"
	"github.com/terrylinooo/shieldon.go/auth"
	"github.com/terrylinooo/shieldon.go/enums"
)

// contractDir is the port's copy of the PHP repository's contracts/panel.
const contractDir = "../contracts/panel"

// contractSeed is what this stage loads of contracts/panel/seed.json: the
// frozen instant, the client, the accounts and the two-factor policy.
type contractSeed struct {
	Now    time.Time `json:"now"`
	Client struct {
		IP        string `json:"ip"`
		UserAgent string `json:"user_agent"`
	} `json:"client"`
	Users           []seedUser   `json:"users"`
	TwoFactorPolicy []enums.Role `json:"two_factor_policy"`
}

// seedUser is one of the seed's accounts.
type seedUser struct {
	ID          int64     `json:"id"`
	Username    string    `json:"username"`
	Name        string    `json:"name"`
	Role        string    `json:"role"`
	Permissions *[]string `json:"permissions"`
	Password    string    `json:"password"`
	TwoFactor   *struct {
		Secret        string     `json:"secret"`
		ConfirmedAt   *time.Time `json:"confirmed_at"`
		RecoveryCodes []string   `json:"recovery_codes"`
	} `json:"two_factor"`
	LastLoginAt *time.Time `json:"last_login_at"`
	LastLoginIP *string    `json:"last_login_ip"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func readJSON(t testing.TB, path string, into any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func readSeed(t testing.TB) contractSeed {
	t.Helper()
	var seed contractSeed
	readJSON(t, filepath.Join(contractDir, "seed.json"), &seed)
	return seed
}

// seeded returns a panel over freshly loaded seed accounts and policy, at
// the seed's now (README "Replaying the cases": each section into the
// port's own stores, as it stores such a record: the passwords hashed,
// the TOTP secrets sealed, the recovery codes hashed).
func seeded(t testing.TB, seed contractSeed, changes ...func(*Options)) *fixture {
	t.Helper()
	return seededOn(t, seed, memoryStores, changes...)
}

// seededOn is seeded over the stores stores gives.
func seededOn(t testing.TB, seed contractSeed, stores storesFunc, changes ...func(*Options)) *fixture {
	t.Helper()
	changes = append([]func(*Options){func(o *Options) { o.TwoFactorPolicy = NewMemoryTwoFactorPolicy(seed.TwoFactorPolicy...) }}, changes...)
	f := newFixtureOn(t, stores, changes...)
	f.clock.Set(seed.Now)
	ctx := context.Background()
	for _, u := range seed.Users {
		role, _ := enums.ParseRole(u.Role)
		permissions := access.Grant(role, nil).List()
		if u.Permissions != nil {
			permissions = *u.Permissions
		}
		hash, _ := testHasher.Hash(u.Password)
		a := Account{
			Username: u.Username, Name: u.Name, Role: role, Permissions: permissions, PasswordHash: hash,
			CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
		}
		if u.TwoFactor != nil {
			a.TwoFactor = TwoFactor{Secret: f.panel.box.seal(u.TwoFactor.Secret), RecoveryCodes: auth.HashRecoveryCodes(u.TwoFactor.RecoveryCodes)}
			if u.TwoFactor.ConfirmedAt != nil {
				a.TwoFactor.ConfirmedAt = *u.TwoFactor.ConfirmedAt
			}
		}
		if u.LastLoginAt != nil {
			a.LastLoginAt = *u.LastLoginAt
		}
		if u.LastLoginIP != nil {
			a.LastLoginIP = *u.LastLoginIP
		}
		if id, err := f.accounts.Insert(ctx, a); err != nil || id != u.ID {
			t.Fatalf("seed %s: %d, %v", u.Username, id, err)
		}
	}
	return f
}
