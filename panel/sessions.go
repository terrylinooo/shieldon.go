package panel

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/terrylinooo/shieldon.go/contracts"
)

// Session is what the server keeps of one browser's visit to the panel.
// The browser holds only an opaque random id in a cookie; the store sees
// only a keyed hash of it (SessionStore), so a copy of the store opens no
// session.
type Session struct {
	// CSRFToken is the token every request but a GET carries in
	// X-CSRF-TOKEN.
	CSRFToken string
	// UserID is the account signed in, 0 for a guest.
	UserID int64
	// Fingerprint is the signed-in account's password fingerprint
	// (Fingerprint) at sign-in: a changed password ends the session.
	Fingerprint string
	// SeenAt is the signed-in account's last request; ConfirmedAt when it
	// last gave its password or a code (sudo mode).
	SeenAt      time.Time
	ConfirmedAt time.Time
	// ChallengeID, ChallengeFingerprint and ChallengeAt are the account
	// whose password was right and whose second factor is awaited.
	ChallengeID          int64
	ChallengeFingerprint string
	ChallengeAt          time.Time
}

// SessionStore keeps the sessions by key, a keyed hash of the cookie's id.
// A session expires ttl after it was last saved. It must be safe for
// concurrent use.
type SessionStore interface {
	// Load returns the session saved under key, and false when there is
	// none or it expired.
	Load(ctx context.Context, key string) (Session, bool, error)
	// Save stores session under key for ttl.
	Save(ctx context.Context, key string, session Session, ttl time.Duration) error
	// Delete forgets the session under key; a key without one is no
	// error.
	Delete(ctx context.Context, key string) error
}

// sweepInterval is how often, at most, MemorySessionStore.Save drops every
// expired session: a sweep is O(sessions), and every cookieless request
// saves a guest's session, so a sweep on every save would make a flood of
// them quadratic.
const sweepInterval = time.Minute

// MemorySessionStore keeps the sessions in memory: a restart signs every
// account out, and instances do not share them. An expired session is
// dropped when it is loaded, and all of them at most once a minute, on a
// save. Safe for concurrent use.
type MemorySessionStore struct {
	mu        sync.Mutex
	now       func() time.Time
	sessions  map[string]storedSession
	nextSweep time.Time
	sweeps    int // for the tests
}

type storedSession struct {
	session Session
	expires time.Time
}

// NewMemorySessionStore returns an empty store that reads the time from
// now (nil: time.Now).
func NewMemorySessionStore(now func() time.Time) *MemorySessionStore {
	if now == nil {
		now = time.Now
	}
	return &MemorySessionStore{now: now, sessions: map[string]storedSession{}}
}

var _ SessionStore = (*MemorySessionStore)(nil)

// Load implements SessionStore.
func (m *MemorySessionStore) Load(_ context.Context, key string) (Session, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	stored, found := m.sessions[key]
	if !found || !m.now().Before(stored.expires) {
		delete(m.sessions, key)
		return Session{}, false, nil
	}
	return stored.session, true, nil
}

// Save implements SessionStore.
func (m *MemorySessionStore) Save(_ context.Context, key string, session Session, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	if !now.Before(m.nextSweep) {
		for k, stored := range m.sessions {
			if !now.Before(stored.expires) {
				delete(m.sessions, k)
			}
		}
		m.nextSweep = now.Add(sweepInterval)
		m.sweeps++
	}
	m.sessions[key] = storedSession{session: session, expires: now.Add(ttl)}
	return nil
}

// Delete implements SessionStore.
func (m *MemorySessionStore) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, key)
	return nil
}

// randomToken returns 32 bytes from crypto/rand in unpadded base64url: a
// session id or a CSRF token.
func randomToken() string {
	b := make([]byte, 32)
	// crypto/rand.Read never returns an error.
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// sessions starts, renews and saves the sessions of the panel's requests.
type sessions struct {
	store    SessionStore
	secret   []byte
	lifetime time.Duration
	cookie   string
	path     string
	secure   bool
}

// visit is one request's session: its id (the cookie's value), what it
// holds, and whether the browser must be sent the id.
type visit struct {
	id      string
	data    Session
	setID   bool
	oldKeys []string
}

func (s *sessions) key(id string) string {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(id))
	return hex.EncodeToString(mac.Sum(nil))
}

// start returns the request's session, or a new one (a guest's, with a new
// CSRF token) when the cookie names none.
func (s *sessions) start(r *http.Request) (*visit, error) {
	if cookie, err := r.Cookie(s.cookie); err == nil && cookie.Value != "" {
		data, found, err := s.store.Load(r.Context(), s.key(cookie.Value))
		if err != nil {
			return nil, err
		}
		if found {
			return &visit{id: cookie.Value, data: data}, nil
		}
	}
	return &visit{id: randomToken(), data: Session{CSRFToken: randomToken()}, setID: true}, nil
}

// renew gives v a new id, keeping what it holds: the old id stops working
// once v is saved (signing in, sudo mode).
func (s *sessions) renew(v *visit) {
	if !v.setID {
		v.oldKeys = append(v.oldKeys, s.key(v.id))
	}
	v.id, v.setID = randomToken(), true
}

// save stores v, forgets the ids it had before and sends the browser its
// id when it is new. Call it before the answer's body is written.
func (s *sessions) save(w http.ResponseWriter, r *http.Request, v *visit) error {
	for _, old := range v.oldKeys {
		if err := s.store.Delete(r.Context(), old); err != nil {
			return err
		}
	}
	v.oldKeys = nil
	if err := s.store.Save(r.Context(), s.key(v.id), v.data, s.lifetime); err != nil {
		return err
	}
	if v.setID {
		http.SetCookie(w, &http.Cookie{ // NOSONAR: Secure follows the app's SecureCookie option
			Name:     s.cookie,
			Value:    v.id,
			Path:     s.path,
			HttpOnly: true,
			Secure:   s.secure,
			SameSite: http.SameSiteLaxMode,
		})
		v.setID = false
	}
	return nil
}

// CacheSessionStore keeps the sessions in a contracts.Cache, as JSON
// under "shieldon-panel-session:" and the key: storage/filecache keeps
// them in files that outlive a restart, and a cache several servers share
// (your Redis adapter) lets any of them answer a signed-in request. The
// cache sees the keyed hash of a session's id, never the id; the session
// holds no password and no secret but its CSRF token. Safe for concurrent
// use when the cache is.
type CacheSessionStore struct {
	cache contracts.Cache
}

// NewCacheSessionStore returns a store in cache.
func NewCacheSessionStore(cache contracts.Cache) *CacheSessionStore {
	return &CacheSessionStore{cache: cache}
}

var _ SessionStore = (*CacheSessionStore)(nil)

const sessionCachePrefix = "shieldon-panel-session:"

// Load implements SessionStore. A value that is not a session (another
// program's, or damaged) is no session.
func (s *CacheSessionStore) Load(ctx context.Context, key string) (Session, bool, error) {
	data, found, err := s.cache.Get(ctx, sessionCachePrefix+key)
	if err != nil || !found {
		return Session{}, false, err
	}
	var session Session
	if json.Unmarshal(data, &session) != nil {
		return Session{}, false, nil
	}
	return session, true, nil
}

// Save implements SessionStore.
func (s *CacheSessionStore) Save(ctx context.Context, key string, session Session, ttl time.Duration) error {
	// A Session always encodes.
	data, _ := json.Marshal(session)
	return s.cache.Set(ctx, sessionCachePrefix+key, data, ttl)
}

// Delete implements SessionStore.
func (s *CacheSessionStore) Delete(ctx context.Context, key string) error {
	return s.cache.Delete(ctx, sessionCachePrefix+key)
}
