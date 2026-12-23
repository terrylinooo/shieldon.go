package auth

import (
	"errors"
	"strings"
	"testing"
)

// The vector the three ports of the panel share.
const (
	sharedPassword = "correct horse battery staple"
	sharedHash     = "$pbkdf2-sha256$i=600000$AAECAwQFBgcICQoLDA0ODw$7xdxRO7JQgy8EJPSqLNEqSvFBtDU7JwCjdGfgyTYweY"
)

func sharedSalt() []byte {
	salt := make([]byte, 16)
	for i := range salt {
		salt[i] = byte(i)
	}
	return salt
}

// 600000 iterations take seconds under -race: the hash and the check of
// the shared vector run side by side, and a wrong password is tried on a
// cheaper hash (TestHashesWithANewSaltEachTime).
func TestHashesTheSharedVector(t *testing.T) {
	t.Run("hash", func(t *testing.T) {
		t.Parallel()
		got, err := PasswordHasher{}.hashWith(sharedPassword, sharedSalt(), PasswordIterations)
		if err != nil || got != sharedHash {
			t.Fatalf("got %q, %v", got, err)
		}
	})
	t.Run("verify", func(t *testing.T) {
		t.Parallel()
		if !(PasswordHasher{}).Verify(sharedPassword, sharedHash) {
			t.Fatal("the shared vector does not verify")
		}
		if (PasswordHasher{}).NeedsRehash(sharedHash) {
			t.Fatal("a hash at the default count needs a rehash")
		}
	})
}

func TestHashesWithANewSaltEachTime(t *testing.T) {
	h := PasswordHasher{Iterations: 1000}
	a, errA := h.Hash("a long enough password")
	b, errB := h.Hash("a long enough password")
	if errA != nil || errB != nil || a == b || !strings.HasPrefix(a, "$pbkdf2-sha256$i=1000$") {
		t.Fatalf("got %q, %q (%v, %v)", a, b, errA, errB)
	}
	if !h.Verify("a long enough password", a) || !h.Verify("a long enough password", b) {
		t.Fatal("a fresh hash does not verify")
	}
	if h.Verify("a long enough passwore", a) || h.Verify("", a) {
		t.Fatal("a wrong password verifies")
	}
	if _, salt, key, ok := parsePasswordHash(a); !ok || len(salt) != 16 || len(key) != 32 {
		t.Fatalf("salt %d, key %d bytes", len(salt), len(key))
	}
}

func TestReadsTheCountFromTheHash(t *testing.T) {
	old, _ := PasswordHasher{Iterations: 1000}.Hash("an older password")
	if !(PasswordHasher{Iterations: 5000}).Verify("an older password", old) {
		t.Fatal("an older count does not verify")
	}
	if !(PasswordHasher{Iterations: 5000}).NeedsRehash(old) || (PasswordHasher{Iterations: 1000}).NeedsRehash(old) || (PasswordHasher{Iterations: 500}).NeedsRehash(old) {
		t.Fatal("NeedsRehash does not follow the count")
	}
	if !(PasswordHasher{}).NeedsRehash("not a hash") {
		t.Fatal("an unreadable hash needs no rehash")
	}
}

func TestCapsTheConfiguredCount(t *testing.T) {
	if got := (PasswordHasher{Iterations: MaxPasswordIterations + 1}).iterations(); got != MaxPasswordIterations {
		t.Fatalf("got %d", got)
	}
	if got := (PasswordHasher{Iterations: -1}).iterations(); got != PasswordIterations {
		t.Fatalf("got %d", got)
	}
}

func TestRefusesWhatIsNotAHash(t *testing.T) {
	salt, key := "AAECAwQFBgcICQoLDA0ODw", "7xdxRO7JQgy8EJPSqLNEqSvFBtDU7JwCjdGfgyTYweY"
	for _, encoded := range []string{
		"",
		"plain text",
		"$2y$10$abcdefghijklmnopqrstuv",
		"x$pbkdf2-sha256$i=600000$" + salt + "$" + key,
		"$pbkdf2-sha512$i=600000$" + salt + "$" + key,
		"$pbkdf2-sha256$n=600000$" + salt + "$" + key,
		"$pbkdf2-sha256$i=$" + salt + "$" + key,
		"$pbkdf2-sha256$i=0600000$" + salt + "$" + key,
		"$pbkdf2-sha256$i=0$" + salt + "$" + key,
		"$pbkdf2-sha256$i=-1$" + salt + "$" + key,
		"$pbkdf2-sha256$i=1e6$" + salt + "$" + key,
		"$pbkdf2-sha256$i=1000000000$" + salt + "$" + key,
		"$pbkdf2-sha256$i=100000001$" + salt + "$" + key,
		"$pbkdf2-sha256$i=600000$$" + key,
		"$pbkdf2-sha256$i=600000$" + salt + "==$" + key,
		"$pbkdf2-sha256$i=600000$" + salt + "$" + key + "=",
		"$pbkdf2-sha256$i=600000$" + salt + "$" + key[:40],
		"$pbkdf2-sha256$i=600000$" + salt + "$" + key + "$",
	} {
		if _, _, _, ok := parsePasswordHash(encoded); ok {
			t.Errorf("%q reads as a hash", encoded)
		}
		if (PasswordHasher{}).Verify(sharedPassword, encoded) {
			t.Errorf("%q verifies", encoded)
		}
	}
}

func TestReportsAKeyThatCannotBeDerived(t *testing.T) {
	failure := errors.New("refused")
	saved := deriveKey
	deriveKey = func(string, []byte, int) ([]byte, error) { return nil, failure }
	t.Cleanup(func() { deriveKey = saved })

	if _, err := (PasswordHasher{}).Hash("a long enough password"); !errors.Is(err, ErrPasswordHash) || !errors.Is(err, failure) {
		t.Fatalf("got %v", err)
	}
	if (PasswordHasher{}).Verify(sharedPassword, sharedHash) {
		t.Fatal("a failed derivation verifies")
	}
}
