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
	"strings"
	"sync"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/atomicfile"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// accountSet is the accounts of a store and the next id to give, which
// both stores below work on: the memory store keeps one, the file store
// reads one from its file for each call and writes it back after a change.
type accountSet struct {
	next     int64
	accounts []Account // by id
}

func (s *accountSet) insert(account Account) (int64, error) {
	if _, found := s.byUsername(account.Username); found {
		return 0, ErrUsernameTaken
	}
	s.next = max(s.next, 1)
	account = account.clone()
	account.ID = s.next
	account.Username = phpstr.Lower(account.Username)
	s.accounts = append(s.accounts, account)
	s.next++
	return account.ID, nil
}

func (s *accountSet) index(id int64) int {
	return slices.IndexFunc(s.accounts, func(a Account) bool { return a.ID == id })
}

func (s *accountSet) find(id int64) (Account, bool) {
	if i := s.index(id); i >= 0 {
		return s.accounts[i].clone(), true
	}
	return Account{}, false
}

func (s *accountSet) byUsername(username string) (Account, bool) {
	username = phpstr.Lower(username)
	for _, a := range s.accounts {
		if a.Username == username {
			return a.clone(), true
		}
	}
	return Account{}, false
}

func (s *accountSet) all() []Account {
	out := make([]Account, len(s.accounts))
	for i, a := range s.accounts {
		out[i] = a.clone()
	}
	slices.SortFunc(out, func(a, b Account) int { return strings.Compare(a.Username, b.Username) })
	return out
}

// update changes the account with id, and is ErrNoAccount without one.
func (s *accountSet) update(id int64, change func(*Account)) error {
	i := s.index(id)
	if i < 0 {
		return ErrNoAccount
	}
	change(&s.accounts[i])
	return nil
}

func setPassword(hash string, at time.Time) func(*Account) {
	return func(a *Account) { a.PasswordHash, a.UpdatedAt = hash, at }
}

func setTwoFactor(twoFactor TwoFactor, at time.Time) func(*Account) {
	twoFactor = Account{TwoFactor: twoFactor}.clone().TwoFactor
	return func(a *Account) { a.TwoFactor, a.UpdatedAt = twoFactor, at }
}

func recordLogin(at time.Time, ip string) func(*Account) {
	return func(a *Account) { a.LastLoginAt, a.LastLoginIP = at, ip }
}

// useStep records step unless one at or after it is; used reports
// whether it was.
func useStep(step int64, used *bool) func(*Account) {
	return func(a *Account) {
		if *used = a.TwoFactor.LastStep == nil || *a.TwoFactor.LastStep < step; *used {
			a.TwoFactor.LastStep = &step
		}
	}
}

// swapCodes replaces the recovery codes when they are current; swapped
// reports whether they were.
func swapCodes(current, next []string, swapped *bool) func(*Account) {
	next = slices.Clone(next)
	return func(a *Account) {
		if *swapped = slices.Equal(a.TwoFactor.RecoveryCodes, current); *swapped {
			a.TwoFactor.RecoveryCodes = next
		}
	}
}

// MemoryAccountStore keeps the accounts in memory, for tests and for a
// panel whose accounts need not outlive the process. Safe for concurrent
// use.
type MemoryAccountStore struct {
	mu  sync.Mutex
	set accountSet
}

// NewMemoryAccountStore returns an empty store.
func NewMemoryAccountStore() *MemoryAccountStore { return &MemoryAccountStore{} }

var _ AccountStore = (*MemoryAccountStore)(nil)

// Insert implements AccountStore.
func (m *MemoryAccountStore) Insert(_ context.Context, account Account) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.set.insert(account)
}

// Find implements AccountStore.
func (m *MemoryAccountStore) Find(_ context.Context, id int64) (Account, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, found := m.set.find(id)
	return a, found, nil
}

// FindByUsername implements AccountStore.
func (m *MemoryAccountStore) FindByUsername(_ context.Context, username string) (Account, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, found := m.set.byUsername(username)
	return a, found, nil
}

// All implements AccountStore.
func (m *MemoryAccountStore) All(context.Context) ([]Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.set.all(), nil
}

// SetPassword implements AccountStore.
func (m *MemoryAccountStore) SetPassword(_ context.Context, id int64, hash string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.set.update(id, setPassword(hash, at))
}

// SetTwoFactor implements AccountStore.
func (m *MemoryAccountStore) SetTwoFactor(_ context.Context, id int64, twoFactor TwoFactor, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.set.update(id, setTwoFactor(twoFactor, at))
}

// UseTOTPStep implements AccountStore.
func (m *MemoryAccountStore) UseTOTPStep(_ context.Context, id int64, step int64) (used bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	err = m.set.update(id, useStep(step, &used))
	return used, err
}

// SwapRecoveryCodes implements AccountStore.
func (m *MemoryAccountStore) SwapRecoveryCodes(_ context.Context, id int64, current, next []string) (swapped bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	err = m.set.update(id, swapCodes(current, next, &swapped))
	return swapped, err
}

// RecordLogin implements AccountStore.
func (m *MemoryAccountStore) RecordLogin(_ context.Context, id int64, at time.Time, ip string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.set.update(id, recordLogin(at, ip))
}

// ErrAccountFile is wrapped by the error a FileAccountStore returns when
// its file cannot be read as an account file.
var ErrAccountFile = errors.New("panel: unreadable account file")

// FileAccountStore keeps the accounts in one JSON file, which the server
// and the admin command (cmd/shieldon) share: each call reads the file,
// and a change writes it again at once (a temporary file renamed over
// it), mode 0600. Within a process it is safe for concurrent use; two
// processes changing the file at the same instant may lose one change
// (the last write wins), which the admin command, run by hand, does not
// risk in practice. The file holds password hashes, never a password,
// the TOTP secrets sealed and the recovery codes hashed; keep it out of
// the web root and readable by the server only.
type FileAccountStore struct {
	mu   sync.Mutex
	path string
}

// NewFileAccountStore returns a store over the file at path. A missing
// file is no account yet; it is created, with its directory, on the
// first change.
func NewFileAccountStore(path string) *FileAccountStore { return &FileAccountStore{path: path} }

var _ AccountStore = (*FileAccountStore)(nil)

// accountFile is the file's layout: the times in Unix seconds and the
// fields named as the PHP package's shieldon_users columns.
type accountFile struct {
	Version  int             `json:"version"`
	NextID   int64           `json:"next_id"`
	Accounts []accountRecord `json:"accounts"`
}

type accountRecord struct {
	ID                     int64    `json:"id"`
	Username               string   `json:"username"`
	Name                   string   `json:"name"`
	Password               string   `json:"password"`
	Role                   string   `json:"role"`
	Permissions            []string `json:"permissions"`
	TwoFactorSecret        *string  `json:"two_factor_secret"`
	TwoFactorConfirmedAt   *int64   `json:"two_factor_confirmed_at"`
	TwoFactorRecoveryCodes []string `json:"two_factor_recovery_codes"`
	TwoFactorLastStep      *int64   `json:"two_factor_last_step"`
	LastLoginAt            *int64   `json:"last_login_at"`
	LastLoginIP            *string  `json:"last_login_ip"`
	CreatedAt              int64    `json:"created_at"`
	UpdatedAt              int64    `json:"updated_at"`
}

const accountFileVersion = 1

func unix(t time.Time) *int64 {
	if t.IsZero() {
		return nil
	}
	ts := t.Unix()
	return &ts
}

func text(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func toRecord(a Account) accountRecord {
	return accountRecord{
		ID:                     a.ID,
		Username:               a.Username,
		Name:                   a.Name,
		Password:               a.PasswordHash,
		Role:                   string(a.Role),
		Permissions:            append([]string{}, a.Permissions...),
		TwoFactorSecret:        text(a.TwoFactor.Secret),
		TwoFactorConfirmedAt:   unix(a.TwoFactor.ConfirmedAt),
		TwoFactorRecoveryCodes: a.TwoFactor.RecoveryCodes,
		TwoFactorLastStep:      a.TwoFactor.LastStep,
		LastLoginAt:            unix(a.LastLoginAt),
		LastLoginIP:            text(a.LastLoginIP),
		CreatedAt:              a.CreatedAt.Unix(),
		UpdatedAt:              a.UpdatedAt.Unix(),
	}
}

func fromRecord(r accountRecord) Account {
	role, ok := enums.ParseRole(r.Role)
	if !ok {
		// As PHP's AccountStore reads a role it does not know.
		role = enums.RoleViewer
	}
	return Account{
		ID:           r.ID,
		Username:     r.Username,
		Name:         r.Name,
		Role:         role,
		Permissions:  r.Permissions,
		PasswordHash: r.Password,
		TwoFactor: TwoFactor{
			Secret:        deref(r.TwoFactorSecret),
			ConfirmedAt:   clock.Nullable(r.TwoFactorConfirmedAt),
			RecoveryCodes: r.TwoFactorRecoveryCodes,
			LastStep:      r.TwoFactorLastStep,
		},
		LastLoginAt: clock.Nullable(r.LastLoginAt),
		LastLoginIP: deref(r.LastLoginIP),
		CreatedAt:   clock.At(r.CreatedAt),
		UpdatedAt:   clock.At(r.UpdatedAt),
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (f *FileAccountStore) load() (accountSet, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return accountSet{next: 1}, nil
	}
	if err != nil {
		return accountSet{}, err
	}
	var file accountFile
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return accountSet{}, fmt.Errorf("%w %s: %v", ErrAccountFile, f.path, err)
	}
	if file.Version != accountFileVersion {
		return accountSet{}, fmt.Errorf("%w %s: version %d, not %d", ErrAccountFile, f.path, file.Version, accountFileVersion)
	}
	set := accountSet{next: file.NextID}
	for _, r := range file.Accounts {
		set.accounts = append(set.accounts, fromRecord(r))
		set.next = max(set.next, r.ID+1)
	}
	return set, nil
}

func (f *FileAccountStore) save(set accountSet) error {
	file := accountFile{Version: accountFileVersion, NextID: set.next, Accounts: []accountRecord{}}
	for _, a := range set.accounts {
		file.Accounts = append(file.Accounts, toRecord(a))
	}
	// Nothing in an account fails to encode.
	data, _ := json.MarshalIndent(file, "", "  ")
	dir := filepath.Dir(f.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return atomicfile.Write(dir, ".accounts-*", f.path, append(data, '\n'), 0o600)
}

// read runs read over the stored accounts.
func (f *FileAccountStore) read(read func(*accountSet)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	set, err := f.load()
	if err == nil {
		read(&set)
	}
	return err
}

// change runs change over the stored accounts, and writes them back when
// it succeeds.
func (f *FileAccountStore) change(change func(*accountSet) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	set, err := f.load()
	if err != nil {
		return err
	}
	if err := change(&set); err != nil {
		return err
	}
	return f.save(set)
}

// Insert implements AccountStore.
func (f *FileAccountStore) Insert(_ context.Context, account Account) (int64, error) {
	var id int64
	err := f.change(func(s *accountSet) (err error) {
		id, err = s.insert(account)
		return err
	})
	return id, err
}

// Find implements AccountStore.
func (f *FileAccountStore) Find(_ context.Context, id int64) (a Account, found bool, err error) {
	err = f.read(func(s *accountSet) { a, found = s.find(id) })
	return a, found, err
}

// FindByUsername implements AccountStore.
func (f *FileAccountStore) FindByUsername(_ context.Context, username string) (a Account, found bool, err error) {
	err = f.read(func(s *accountSet) { a, found = s.byUsername(username) })
	return a, found, err
}

// All implements AccountStore.
func (f *FileAccountStore) All(context.Context) (all []Account, err error) {
	err = f.read(func(s *accountSet) { all = s.all() })
	return all, err
}

// SetPassword implements AccountStore.
func (f *FileAccountStore) SetPassword(_ context.Context, id int64, hash string, at time.Time) error {
	return f.change(func(s *accountSet) error { return s.update(id, setPassword(hash, at)) })
}

// SetTwoFactor implements AccountStore.
func (f *FileAccountStore) SetTwoFactor(_ context.Context, id int64, twoFactor TwoFactor, at time.Time) error {
	return f.change(func(s *accountSet) error { return s.update(id, setTwoFactor(twoFactor, at)) })
}

// UseTOTPStep implements AccountStore: the file is read, checked and
// written under the store's lock.
func (f *FileAccountStore) UseTOTPStep(_ context.Context, id int64, step int64) (used bool, err error) {
	err = f.change(func(s *accountSet) error { return s.update(id, useStep(step, &used)) })
	return used, err
}

// SwapRecoveryCodes implements AccountStore.
func (f *FileAccountStore) SwapRecoveryCodes(_ context.Context, id int64, current, next []string) (swapped bool, err error) {
	err = f.change(func(s *accountSet) error { return s.update(id, swapCodes(current, next, &swapped)) })
	return swapped, err
}

// RecordLogin implements AccountStore.
func (f *FileAccountStore) RecordLogin(_ context.Context, id int64, at time.Time, ip string) error {
	return f.change(func(s *accountSet) error { return s.update(id, recordLogin(at, ip)) })
}
