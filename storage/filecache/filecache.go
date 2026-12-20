// Package filecache holds a contracts.Cache in a local directory, one file
// per key. With storage/cachestore over it, counters and pools live on
// disk and are shared by every process on the machine that uses the same
// directory. It has no PHP counterpart (PHP takes any PSR-16 cache, many
// of them file-backed).
package filecache

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/internal/atomicfile"
)

const (
	suffix      = ".cache"
	tempPattern = ".shieldon-cache-*"
	claimPrefix = ".shieldon-expired-"
	headerSize  = 8
)

// Cache is a contracts.Cache in a directory. Each entry is a file named
// after the SHA-256 of its key, holding its expiry (Unix nanoseconds, big
// endian) and its value, written atomically (a temporary file renamed into
// place, mode 0600), so readers never see half an entry. Expired entries
// are deleted when read and by Prune, never a fresh entry another process
// wrote meanwhile. It is safe for concurrent use, also
// across processes; like any cache it has no atomic read-modify-write.
type Cache struct {
	dir   string
	clock contracts.Clock
}

var _ contracts.Cache = (*Cache)(nil)

// New returns a cache in dir, which it creates (mode 0700) when missing,
// reading the time from c (clock.System when nil).
func New(dir string, c contracts.Clock) (*Cache, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if c == nil {
		c = clock.System{}
	}
	return &Cache{dir: dir, clock: c}, nil
}

func (c *Cache) path(key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(c.dir, hex.EncodeToString(sum[:])+suffix)
}

// Get returns the value stored under key, and false when there is none,
// it expired or its file is not an entry.
func (c *Cache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	data, err := os.ReadFile(c.path(key))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if len(data) < headerSize {
		return nil, false, nil
	}
	if c.expired(data) {
		_, err := c.removeExpired(c.path(key))
		return nil, false, err
	}
	return data[headerSize:], true, nil
}

// Set stores value under key for ttl; a ttl of zero or less deletes key.
func (c *Cache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if ttl <= 0 {
		return c.Delete(ctx, key)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	data := make([]byte, headerSize+len(value))
	binary.BigEndian.PutUint64(data, uint64(c.clock.Now().Add(ttl).UnixNano()))
	copy(data[headerSize:], value)
	return atomicfile.Write(c.dir, tempPattern, c.path(key), data, 0o600)
}

// Delete removes key.
func (c *Cache) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return c.remove(c.path(key))
}

// Prune deletes every expired entry and returns how many it deleted.
// Meant for a scheduled clean-up.
func (c *Cache) Prune(ctx context.Context) (int, error) {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return 0, err
	}
	pruned := 0
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return pruned, err
		}
		if !strings.HasSuffix(entry.Name(), suffix) {
			continue
		}
		file := filepath.Join(c.dir, entry.Name())
		data, err := os.ReadFile(file)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return pruned, err
		}
		if len(data) >= headerSize && !c.expired(data) {
			continue
		}
		// A file deleted meanwhile counts for nothing.
		n, err := c.removeExpired(file)
		if err != nil {
			return pruned, err
		}
		pruned += n
	}
	return pruned, nil
}

func (c *Cache) expired(data []byte) bool {
	return int64(binary.BigEndian.Uint64(data)) <= c.clock.Now().UnixNano()
}

// removeExpired deletes file, read as expired or broken, and returns 1, or
// 0 when it was gone or is fresh now.
//
// Another process may have renamed a fresh entry into place since the
// caller read the file, so it is first moved aside (an atomic claim of
// whatever is there now) and read again. A fresh entry is linked back,
// unless an even newer one has arrived meanwhile, which wins.
func (c *Cache) removeExpired(file string) (int, error) {
	claimed := filepath.Join(c.dir, claimPrefix+rand.Text())
	if err := os.Rename(file, claimed); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	data, err := os.ReadFile(claimed)
	if err == nil && len(data) >= headerSize && !c.expired(data) {
		err := os.Link(claimed, file)
		if errors.Is(err, fs.ErrExist) {
			err = nil
		}
		return 0, errors.Join(err, os.Remove(claimed))
	}
	return 1, os.Remove(claimed)
}

// remove deletes file; a file already gone is not an error.
func (c *Cache) remove(file string) error {
	_, err := removeFile(file)
	return err
}

// removeFile deletes file and returns 1, or 0 when it was already gone.
func removeFile(file string) (int, error) {
	err := os.Remove(file)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return 1, nil
}
