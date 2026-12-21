package filecache_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/internal/storetest"
	"github.com/terrylinooo/shieldon.go/storage"
	"github.com/terrylinooo/shieldon.go/storage/cachestore"
	"github.com/terrylinooo/shieldon.go/storage/filecache"
)

func newCache(t *testing.T) (*filecache.Cache, *clock.Frozen, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "cache")
	c := clock.NewFrozenAt(storetest.Start)
	cache, err := filecache.New(dir, c)
	if err != nil {
		t.Fatal(err)
	}
	return cache, c, dir
}

// The counter store over the file cache passes the CounterStore contract.
func TestCounterStoreOnFilesContract(t *testing.T) {
	storetest.CounterStore(t, storage.ErrInvalidArgument, func(t *testing.T) (contracts.CounterStore, *clock.Frozen) {
		cache, c, _ := newCache(t)
		store, err := cachestore.NewCounterStore(cache, c)
		if err != nil {
			t.Fatal(err)
		}
		return store, c
	})
}

func TestStoresReadsExpiresAndDeletes(t *testing.T) {
	cache, c, dir := newCache(t)
	ctx := t.Context()
	if err := cache.Set(ctx, "a", []byte("one"), 10*time.Second); err != nil {
		t.Fatal(err)
	}
	if v, ok, err := cache.Get(ctx, "a"); string(v) != "one" || !ok || err != nil {
		t.Fatalf("get = %q %v %v", v, ok, err)
	}
	if v, ok, err := cache.Get(ctx, "missing"); v != nil || ok || err != nil {
		t.Fatalf("missing = %q %v %v", v, ok, err)
	}
	c.Advance(10 * time.Second)
	if _, ok, err := cache.Get(ctx, "a"); ok || err != nil {
		t.Fatalf("expired = %v %v", ok, err)
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Errorf("expired entry left: %v", files)
	}
	_ = cache.Set(ctx, "b", []byte("two"), time.Second)
	if err := cache.Set(ctx, "b", nil, 0); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := cache.Get(ctx, "b"); ok {
		t.Error("a zero ttl kept the entry")
	}
	if err := cache.Delete(ctx, "b"); err != nil {
		t.Errorf("deleting a missing key: %v", err)
	}
}

func TestPrunesExpiredAndBrokenEntriesOnly(t *testing.T) {
	cache, c, dir := newCache(t)
	ctx := t.Context()
	_ = cache.Set(ctx, "short", []byte("x"), time.Second)
	_ = cache.Set(ctx, "long", []byte("y"), time.Hour)
	if err := os.WriteFile(filepath.Join(dir, "broken.cache"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Advance(time.Minute)
	if n, err := cache.Prune(ctx); n != 2 || err != nil {
		t.Errorf("prune = %d %v", n, err)
	}
	if _, ok, _ := cache.Get(ctx, "long"); !ok {
		t.Error("a live entry was pruned")
	}
	if _, err := os.Stat(filepath.Join(dir, "other.txt")); err != nil {
		t.Error("a foreign file was pruned")
	}
}

// A process that dies between moving an expired entry aside and deleting
// it, or in the middle of a write, leaves a file behind that no entry
// name matches. Prune deletes such files once they are a minute old, and
// leaves younger ones, which another process may still be using.
// Regression: the moved-aside entries stayed for good.
func TestPrunesWhatADeadProcessLeftBehind(t *testing.T) {
	cache, c, dir := newCache(t)
	ctx := t.Context()
	_ = cache.Set(ctx, "live", []byte("x"), time.Hour)
	now := time.Now() // wall-clock time, as file times are, not the cache's clock
	stamp := func(at time.Time) string { return strconv.FormatInt(at.UnixNano(), 10) }
	files := map[string]bool{ // name -> kept
		".shieldon-expired-" + stamp(now.Add(-time.Minute)) + "-OLD": false,
		".shieldon-expired-" + stamp(now.Add(-time.Second)) + "-NEW": true,
		".shieldon-expired-WITHOUTATIME":                             false,
		".shieldon-cache-old":                                        false,
		".shieldon-cache-new":                                        true,
		"other.txt":                                                  true,
	}
	for name := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("12345678x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := now.Add(-time.Minute)
	if err := os.Chtimes(filepath.Join(dir, ".shieldon-cache-old"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(dir, ".shieldon-cache-new"), now, now); err != nil {
		t.Fatal(err)
	}
	if n, err := cache.Prune(ctx); n != 0 || err != nil {
		t.Errorf("prune = %d %v; leftovers are not entries", n, err)
	}
	for name, kept := range files {
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != kept {
			t.Errorf("%s: kept = %v, want %v", name, err == nil, kept)
		}
	}
	if _, ok, _ := cache.Get(ctx, "live"); !ok {
		t.Error("a live entry was pruned")
	}

	// An entry moved aside now is named with the time.
	_ = cache.Set(ctx, "short", []byte("x"), time.Second)
	c.Advance(time.Minute)
	if n, err := cache.Prune(ctx); n != 1 || err != nil {
		t.Errorf("prune = %d %v", n, err)
	}

	// A leftover that cannot be deleted is an error.
	stuck := filepath.Join(dir, ".shieldon-expired-1-STUCK")
	if err := os.MkdirAll(filepath.Join(stuck, "inside"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Prune(ctx); err == nil {
		t.Error("a leftover that cannot be deleted was not reported")
	}
}

func TestReadsABrokenEntryAsMissing(t *testing.T) {
	cache, _, dir := newCache(t)
	ctx := t.Context()
	_ = cache.Set(ctx, "a", []byte("x"), time.Hour)
	files, _ := os.ReadDir(dir)
	if err := os.WriteFile(filepath.Join(dir, files[0].Name()), []byte("1234567"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := cache.Get(ctx, "a"); ok || err != nil {
		t.Errorf("get = %v %v", ok, err)
	}
}

func TestStopsWhenTheContextIsDone(t *testing.T) {
	cache, _, _ := newCache(t)
	_ = cache.Set(t.Context(), "a", []byte("x"), time.Hour)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := cache.Get(ctx, "a"); !errors.Is(err, context.Canceled) {
		t.Errorf("get: %v", err)
	}
	if err := cache.Set(ctx, "a", nil, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("set: %v", err)
	}
	if err := cache.Delete(ctx, "a"); !errors.Is(err, context.Canceled) {
		t.Errorf("delete: %v", err)
	}
	if _, err := cache.Prune(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("prune: %v", err)
	}
}

func TestReportsFileSystemErrors(t *testing.T) {
	base := t.TempDir()
	file := filepath.Join(base, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := filecache.New(filepath.Join(file, "dir"), nil); err == nil {
		t.Error("New under a file succeeded")
	}
	cache, err := filecache.New(filepath.Join(base, "cache"), nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	_ = cache.Set(ctx, "a", []byte("x"), time.Hour)
	dir := filepath.Join(base, "cache")
	entries, _ := os.ReadDir(dir)
	entry := filepath.Join(dir, entries[0].Name())
	// An entry that is a directory cannot be read or removed as a file.
	if err := os.Remove(entry); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(entry, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := cache.Get(ctx, "a"); err == nil {
		t.Error("get of a directory succeeded")
	}
	if err := cache.Delete(ctx, "a"); err == nil {
		t.Error("delete of a non-empty directory succeeded")
	}
	if _, err := cache.Prune(ctx); err == nil {
		t.Error("prune over a directory succeeded")
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Prune(ctx); err == nil {
		t.Error("prune of a missing directory succeeded")
	}
}

func TestReportsAnEntryItCannotDelete(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root deletes files in a read-only directory")
	}
	cache, c, dir := newCache(t)
	ctx := t.Context()
	_ = cache.Set(ctx, "a", []byte("x"), time.Second)
	c.Advance(time.Minute)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if n, err := cache.Prune(ctx); n != 0 || err == nil {
		t.Errorf("prune = %d %v", n, err)
	}
}

// hookClock runs one hook per call to Now, in order: a way to let "another
// process" write between the cache's read of an entry and its removal.
type hookClock struct {
	*clock.Frozen
	hooks []func()
}

func (c *hookClock) Now() time.Time {
	if len(c.hooks) > 0 {
		hook := c.hooks[0]
		c.hooks = c.hooks[1:]
		hook()
	}
	return c.Frozen.Now()
}

// raceCache returns a cache whose entry "a" has expired, a second cache
// over the same directory (another process) with the same time, and the
// hook clock of the first.
func raceCache(t *testing.T) (*filecache.Cache, *filecache.Cache, *hookClock, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "cache")
	hc := &hookClock{Frozen: clock.NewFrozenAt(storetest.Start)}
	cache, err := filecache.New(dir, hc)
	if err != nil {
		t.Fatal(err)
	}
	other, err := filecache.New(dir, clock.NewFrozenAt(storetest.Start+60))
	if err != nil {
		t.Fatal(err)
	}
	_ = cache.Set(t.Context(), "a", []byte("old"), time.Second)
	hc.Advance(time.Minute)
	return cache, other, hc, dir
}

func value(t *testing.T, cache *filecache.Cache) string {
	t.Helper()
	v, ok, err := cache.Get(t.Context(), "a")
	if err != nil || !ok {
		t.Fatalf("get = %q %v %v", v, ok, err)
	}
	return string(v)
}

func onlyEntries(t *testing.T, dir string, want int) {
	t.Helper()
	if files, _ := os.ReadDir(dir); len(files) != want {
		t.Errorf("files: %v", files)
	}
}

// Regression: an expired entry is removed only if it is still expired, so
// a fresh entry another process renamed into place after the read stays.
func TestKeepsAFreshEntryWrittenAfterTheExpiredOneWasRead(t *testing.T) {
	cache, other, hc, dir := raceCache(t)
	ctx := t.Context()
	hc.hooks = []func(){func() { _ = other.Set(ctx, "a", []byte("new"), time.Hour) }}
	if _, ok, err := cache.Get(ctx, "a"); ok || err != nil {
		t.Fatalf("get = %v %v", ok, err)
	}
	if got := value(t, cache); got != "new" {
		t.Errorf("value = %q", got)
	}
	onlyEntries(t, dir, 1)

	_ = cache.Set(ctx, "a", []byte("old"), time.Second)
	hc.Advance(time.Minute)
	other2, _ := filecache.New(dir, clock.NewFrozenAt(storetest.Start+120))
	hc.hooks = []func(){func() { _ = other2.Set(ctx, "a", []byte("new"), time.Hour) }}
	if n, err := cache.Prune(ctx); n != 0 || err != nil {
		t.Fatalf("prune = %d %v", n, err)
	}
	if got := value(t, cache); got != "new" {
		t.Errorf("after prune = %q", got)
	}
	onlyEntries(t, dir, 1)
}

// When an even newer entry arrives while a fresh one is moved aside, the
// newest wins.
func TestKeepsTheNewestEntryWhenTwoArriveDuringARemoval(t *testing.T) {
	cache, other, hc, dir := raceCache(t)
	ctx := t.Context()
	hc.hooks = []func(){
		func() { _ = other.Set(ctx, "a", []byte("new"), time.Hour) },
		func() { _ = other.Set(ctx, "a", []byte("newest"), time.Hour) },
	}
	if _, ok, err := cache.Get(ctx, "a"); ok || err != nil {
		t.Fatalf("get = %v %v", ok, err)
	}
	if got := value(t, cache); got != "newest" {
		t.Errorf("value = %q", got)
	}
	onlyEntries(t, dir, 1)
}

// An expired entry deleted by another process meanwhile is not an error.
func TestIgnoresAnEntryDeletedDuringARemoval(t *testing.T) {
	cache, other, hc, dir := raceCache(t)
	ctx := t.Context()
	hc.hooks = []func(){func() { _ = other.Delete(ctx, "a") }}
	if _, ok, err := cache.Get(ctx, "a"); ok || err != nil {
		t.Fatalf("get = %v %v", ok, err)
	}
	_ = cache.Set(ctx, "a", []byte("old"), time.Second)
	hc.Advance(time.Minute)
	hc.hooks = []func(){func() { _ = other.Delete(ctx, "a") }}
	if n, err := cache.Prune(ctx); n != 0 || err != nil {
		t.Fatalf("prune = %d %v", n, err)
	}
	onlyEntries(t, dir, 0)
}
