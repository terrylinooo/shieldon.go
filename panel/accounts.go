package panel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/terrylinooo/shieldon.go/access"
	"github.com/terrylinooo/shieldon.go/auth"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// The rules about an account (PHP Accounts).
const (
	// MinPassword and MaxPassword bound a password's length, in
	// characters: long enough for any passphrase, short enough to keep
	// hashing cheap.
	MinPassword = 12
	MaxPassword = 256
	// MaxName is the longest display name, in characters.
	MaxName = 100
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{1,63}$`)

// Account is one of the panel's own accounts, as an AccountStore keeps it.
// The panel's accounts are apart from the app's users and from the PHP
// package's (shieldon_users); SQLAccountStore keeps them in the table
// the Python and TypeScript ports' panels use.
//
// PasswordHash and TwoFactor hold secrets: they are read where they are
// checked and never leave the server.
type Account struct {
	// ID is the store's, from 1; 0 for an account not stored yet.
	ID int64
	// Username is unique, stored in lower case.
	Username string
	Name     string
	Role     enums.Role
	// Permissions are what the account holds, as access.Grant gave them
	// (in matrix order); Granted reads them back.
	Permissions []string
	// PasswordHash is the PHC string auth.PasswordHasher writes.
	PasswordHash string
	TwoFactor    TwoFactor
	// LastLoginAt is the zero time for an account that never signed in.
	LastLoginAt time.Time
	LastLoginIP string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// TwoFactor is an account's second factor as stored.
type TwoFactor struct {
	// Secret is the TOTP secret, sealed with a key derived from the
	// panel's Options.SecretKey (AES-256-GCM); "" for none. A secret the
	// panel cannot open (sealed under another key) signs in with neither
	// a code nor a recovery code until the admin command resets it.
	Secret string
	// ConfirmedAt is when the setup was confirmed with a code; the zero
	// time for a setup begun and not confirmed, or none.
	ConfirmedAt time.Time
	// RecoveryCodes are the hashes of the unused recovery codes
	// (auth.HashRecoveryCodes).
	RecoveryCodes []string
	// LastStep is the TOTP step used last (auth.VerifyTOTP), nil for none,
	// so that a code cannot be used twice.
	LastStep *int64
}

// Enabled reports whether two-factor authentication is on: set up and
// confirmed.
func (t TwoFactor) Enabled() bool { return !t.ConfirmedAt.IsZero() }

// Granted returns what the account may do: every permission for an Owner,
// the stored ones (without users:*) for the others.
func (a Account) Granted() access.Permissions {
	stored := access.Lenient(a.Permissions...)
	return access.Grant(a.Role, &stored)
}

// IsCustom reports whether the permissions differ from the role's preset.
func (a Account) IsCustom() bool { return !a.Granted().Equal(access.Grant(a.Role, nil)) }

// clone returns a copy that shares no slice or pointer with a.
func (a Account) clone() Account {
	a.Permissions = slices.Clone(a.Permissions)
	a.TwoFactor.RecoveryCodes = slices.Clone(a.TwoFactor.RecoveryCodes)
	if a.TwoFactor.LastStep != nil {
		step := *a.TwoFactor.LastStep
		a.TwoFactor.LastStep = &step
	}
	return a
}

// ErrUsernameTaken is returned by AccountStore.Insert for a username
// another account has (in any case).
var ErrUsernameTaken = errors.New("panel: the username is taken")

// ErrNoAccount is returned by an AccountStore's setters for an id no
// account has.
var ErrNoAccount = errors.New("panel: no such account")

// AccountStore keeps the panel's accounts: MemoryAccountStore,
// FileAccountStore and SQLAccountStore, or any store of the app's own.
// Usernames are compared in lower case. It must be safe for
// concurrent use.
type AccountStore interface {
	// Insert stores a new account under the next id and returns it.
	// account.ID is ignored. A username taken is ErrUsernameTaken.
	Insert(ctx context.Context, account Account) (int64, error)
	// Find returns the account with id, and false when there is none.
	Find(ctx context.Context, id int64) (Account, bool, error)
	// FindByUsername returns the account named username, in any case.
	FindByUsername(ctx context.Context, username string) (Account, bool, error)
	// All returns every account, by username.
	All(ctx context.Context) ([]Account, error)
	// SetPassword replaces the account's password hash.
	SetPassword(ctx context.Context, id int64, hash string, at time.Time) error
	// SetTwoFactor replaces the account's second factor.
	SetTwoFactor(ctx context.Context, id int64, twoFactor TwoFactor, at time.Time) error
	// UseTOTPStep records step as the TOTP step the account used last,
	// unless a step at or after it is recorded already: false then, the
	// code was used before. The check and the write are one atomic
	// change, so that two requests at once cannot both use one code.
	UseTOTPStep(ctx context.Context, id int64, step int64) (bool, error)
	// SwapRecoveryCodes replaces the account's recovery code hashes with
	// next if they are still current, atomically; false when they changed
	// in between (a code used up by another request).
	SwapRecoveryCodes(ctx context.Context, id int64, current, next []string) (bool, error)
	// RecordLogin keeps when and from where the account signed in last.
	RecordLogin(ctx context.Context, id int64, at time.Time, ip string) error
}

// AccountError is a change to an account that the rules refuse (PHP
// AccountException): a username taken, a password too short. Field names
// the input at fault.
type AccountError struct {
	Field   string
	Message string
}

func (e *AccountError) Error() string { return e.Message }

// Accounts holds the rules about the panel's accounts, which the panel
// and the admin command share (PHP Accounts): a username is unique and
// plain, a password has MinPassword to MaxPassword characters and is kept
// only as a PBKDF2 hash.
type Accounts struct {
	store  AccountStore
	hasher PasswordHasher
	clock  contracts.Clock
	// dummy is a hash made once by hasher at its current count, which an
	// unknown username is checked against (see Attempt).
	dummy     string
	dummyOnce sync.Once
}

// PasswordHasher hashes and checks passwords: auth.PasswordHasher, whose
// PBKDF2-SHA256 hashes the three ports of the panel share.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(password, encoded string) bool
	NeedsRehash(encoded string) bool
}

// NewAccounts returns the rules over store, hashing with hasher (nil:
// auth.PasswordHasher at its default count) and timing changes with
// clock.
func NewAccounts(store AccountStore, hasher PasswordHasher, clock contracts.Clock) *Accounts {
	if hasher == nil {
		hasher = auth.PasswordHasher{}
	}
	return &Accounts{store: store, hasher: hasher, clock: clock}
}

// Find returns the account with id.
func (a *Accounts) Find(ctx context.Context, id int64) (Account, bool, error) {
	return a.store.Find(ctx, id)
}

// FindByUsername returns the account named username (trimmed, in any
// case).
func (a *Accounts) FindByUsername(ctx context.Context, username string) (Account, bool, error) {
	return a.store.FindByUsername(ctx, phpstr.Trim(username))
}

// All returns every account, by username.
func (a *Accounts) All(ctx context.Context) ([]Account, error) { return a.store.All(ctx) }

// HasOwner reports whether an Owner exists.
func (a *Accounts) HasOwner(ctx context.Context) (bool, error) {
	all, err := a.store.All(ctx)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(all, func(account Account) bool { return account.Role == enums.RoleOwner }), nil
}

// Create stores a new account of role with the role's preset
// permissions. A username that does not fit or is taken, a name too long
// or a password out of bounds is an *AccountError.
func (a *Accounts) Create(ctx context.Context, username, name, password string, role enums.Role) (Account, error) {
	username = phpstr.Trim(username)
	if !usernamePattern.MatchString(username) {
		return Account{}, &AccountError{Field: "username", Message: "A username has 2 to 64 letters, digits, dots, dashes, underscores or @, and starts with a letter or a digit."}
	}
	name, err := displayName(name, username)
	if err != nil {
		return Account{}, err
	}
	if err := CheckPassword(password); err != nil {
		return Account{}, err
	}
	_, found, err := a.store.FindByUsername(ctx, username)
	if err != nil {
		return Account{}, err
	}
	if found {
		return Account{}, taken()
	}
	hash, err := a.hasher.Hash(password)
	if err != nil {
		return Account{}, err
	}
	now := a.now()
	id, err := a.store.Insert(ctx, Account{
		Username:     phpstr.Lower(username),
		Name:         name,
		Role:         role,
		Permissions:  access.Grant(role, nil).List(),
		PasswordHash: hash,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if errors.Is(err, ErrUsernameTaken) {
		return Account{}, taken()
	}
	if err != nil {
		return Account{}, err
	}
	account, found, err := a.store.Find(ctx, id)
	if err == nil && !found {
		err = &AccountError{Field: "username", Message: "The account could not be read back."}
	}
	return account, err
}

func taken() error { return &AccountError{Field: "username", Message: "This username is taken."} }

// SetPassword gives account a new password. A password out of bounds is
// an *AccountError. Every session of the account ends with it, as each
// keeps a fingerprint of the old hash (Fingerprint).
func (a *Accounts) SetPassword(ctx context.Context, account Account, password string) error {
	if err := CheckPassword(password); err != nil {
		return err
	}
	hash, err := a.hasher.Hash(password)
	if err != nil {
		return err
	}
	return a.store.SetPassword(ctx, account.ID, hash, a.now())
}

// Attempt returns the account username names (trimmed, in any case) if
// password is its password, and false otherwise. An unknown username
// costs one hash check too, against a hash of the hasher's own made once
// at its current count (never a stored account's, which may still be at
// an older, faster count), so the time taken does not say whether it
// exists. A hash below the hasher's
// current count is replaced by a new one (which ends the account's other
// sessions, as their fingerprint is of the old hash).
func (a *Accounts) Attempt(ctx context.Context, username, password string) (Account, bool, error) {
	account, found, err := a.FindByUsername(ctx, username)
	if err != nil {
		return Account{}, false, err
	}
	if !found {
		a.hasher.Verify(password, a.dummyHash())
		return Account{}, false, nil
	}
	if !a.PasswordMatches(account, password) {
		return Account{}, false, nil
	}
	if !a.hasher.NeedsRehash(account.PasswordHash) {
		return account, true, nil
	}
	hash, err := a.hasher.Hash(password)
	if err == nil {
		err = a.store.SetPassword(ctx, account.ID, hash, a.now())
	}
	if err != nil {
		return Account{}, false, err
	}
	account.PasswordHash = hash
	return account, true, nil
}

// dummyHash returns the hash an unknown username is checked against. A
// hasher that fails to make one leaves it empty: the check then costs
// nothing, which only a broken random source can cause.
func (a *Accounts) dummyHash() string {
	a.dummyOnce.Do(func() { a.dummy, _ = a.hasher.Hash("shieldon panel: no such account") })
	return a.dummy
}

// PasswordMatches reports whether password is account's, in constant
// time.
func (a *Accounts) PasswordMatches(account Account, password string) bool {
	return account.PasswordHash != "" && a.hasher.Verify(password, account.PasswordHash)
}

// ResetTwoFactor turns account's two-factor authentication off: it signs
// in with its password and may set it up again.
func (a *Accounts) ResetTwoFactor(ctx context.Context, account Account) error {
	return a.store.SetTwoFactor(ctx, account.ID, TwoFactor{}, a.now())
}

// Fingerprint returns a fingerprint of account's password hash: a session
// keeps it, and ends when the password changes.
func Fingerprint(account Account) string {
	sum := sha256.Sum256([]byte(account.PasswordHash))
	return hex.EncodeToString(sum[:])
}

// CheckPassword returns an *AccountError for a password shorter than
// MinPassword or longer than MaxPassword characters.
func CheckPassword(password string) error {
	switch n := utf8.RuneCountInString(password); {
	case n < MinPassword:
		return &AccountError{Field: "password", Message: fmt.Sprintf("A password has at least %d characters.", MinPassword)}
	case n > MaxPassword:
		return &AccountError{Field: "password", Message: fmt.Sprintf("A password has at most %d characters.", MaxPassword)}
	}
	return nil
}

func displayName(name, username string) (string, error) {
	name = phpstr.Trim(name)
	if utf8.RuneCountInString(name) > MaxName {
		return "", &AccountError{Field: "name", Message: fmt.Sprintf("A name has at most %d characters.", MaxName)}
	}
	if name == "" {
		return username, nil
	}
	return name, nil
}

func (a *Accounts) now() time.Time { return a.clock.Now().UTC().Truncate(time.Second) }
