package auth

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// RFC 6238 appendix B, SHA-1, with its seed "12345678901234567890".
func TestMatchesTheRFC6238TestVectors(t *testing.T) {
	key := []byte("12345678901234567890")
	for _, c := range []struct {
		unix int64
		want string
	}{
		{59, "94287082"},
		{1111111109, "07081804"},
		{1111111111, "14050471"},
		{1234567890, "89005924"},
		{2000000000, "69279037"},
		{20000000000, "65353130"},
	} {
		if got := TOTPAt(key, TOTPStep(c.unix), 8); got != c.want {
			t.Errorf("TOTPAt(%d) = %s, want %s", c.unix, got, c.want)
		}
		if got, err := TOTPCode(EncodeBase32(key), c.unix); got != c.want[2:] || err != nil {
			t.Errorf("TOTPCode(%d) = %s, %v; want %s", c.unix, got, err, c.want[2:])
		}
	}
}

func TestEncodesAndDecodesBase32AsRFC4648Does(t *testing.T) {
	for _, c := range []struct{ data, text string }{
		{"f", "MY"}, {"fo", "MZXQ"}, {"foo", "MZXW6"}, {"foob", "MZXW6YQ"}, {"fooba", "MZXW6YTB"}, {"foobar", "MZXW6YTBOI"},
	} {
		if got := EncodeBase32([]byte(c.data)); got != c.text {
			t.Errorf("EncodeBase32(%q) = %q, want %q", c.data, got, c.text)
		}
		for _, text := range []string{c.text, strings.ToLower(c.text) + "====", " " + c.text[:1] + " " + c.text[1:]} {
			if got, err := DecodeBase32(text); string(got) != c.data || err != nil {
				t.Errorf("DecodeBase32(%q) = %q, %v; want %q", text, got, err, c.data)
			}
		}
	}
	if got := EncodeBase32(nil); got != "" {
		t.Errorf("EncodeBase32(nil) = %q", got)
	}
}

func TestRefusesWhatIsNotBase32(t *testing.T) {
	// "ı" (dotless i) is not "I": only ASCII is upper-cased, as in PHP.
	for _, text := range []string{"", "====", "MZ1W", "MZ!W", "ıMZW"} {
		_, err := DecodeBase32(text)
		if !errors.Is(err, ErrNotBase32) || err.Error() != "Not a base32 string." {
			t.Errorf("DecodeBase32(%q) err = %v", text, err)
		}
	}
	if _, err := TOTPCode("MZ1W", 0); !errors.Is(err, ErrNotBase32) {
		t.Errorf("TOTPCode err = %v", err)
	}
	if _, _, err := VerifyTOTP("MZ1W", "123456", 0, nil); !errors.Is(err, ErrNotBase32) {
		t.Errorf("VerifyTOTP err = %v", err)
	}
}

func TestMakes160BitSecrets(t *testing.T) {
	secret := TOTPSecret()
	if !regexp.MustCompile(`^[A-Z2-7]{32}$`).MatchString(secret) {
		t.Errorf("secret = %q", secret)
	}
	key, err := DecodeBase32(secret)
	if len(key) != 20 || err != nil {
		t.Errorf("decoded secret = %d bytes, %v", len(key), err)
	}
	if TOTPSecret() == secret {
		t.Error("two secrets are equal")
	}
}

func TestAcceptsACodeOneStepEitherSideAndNeverOneStepAgain(t *testing.T) {
	secret := EncodeBase32([]byte("12345678901234567890"))
	const unix = int64(1111111111)
	step := TOTPStep(unix)
	code := func(at int64) string {
		c, err := TOTPCode(secret, at)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	ptr := func(v int64) *int64 { return &v }
	expect := func(name, c string, last *int64, want int64, ok bool) {
		t.Helper()
		got, found, err := VerifyTOTP(secret, c, unix, last)
		if err != nil || found != ok || (ok && got != want) {
			t.Errorf("%s: VerifyTOTP = %d, %v, %v; want %d, %v", name, got, found, err, want, ok)
		}
	}
	expect("current", "050471", nil, step, true)
	expect("with a space", "050 471", nil, step, true)
	expect("step before", code(unix-30), nil, step-1, true)
	expect("step after", code(unix+30), nil, step+1, true)
	expect("two steps before", code(unix-60), nil, 0, false)
	expect("two steps after", code(unix+60), nil, 0, false)
	// Replays: the step used last, or an earlier one, is refused.
	expect("replay", "050471", ptr(step), 0, false)
	expect("earlier replay", code(unix-30), ptr(step-1), 0, false)
	expect("later than the last", code(unix+30), ptr(step), step+1, true)
	expect("too short", "12345", nil, 0, false)
	expect("not digits", "abcdef", nil, 0, false)
	expect("too long", "0504711", nil, 0, false)
}

func TestWritesTheOtpauthURIAuthenticatorAppsRead(t *testing.T) {
	got := TOTPURI("JBSWY3DPEHPK3PXP", "Shieldon (Example)", "admin@example")
	want := "otpauth://totp/Shieldon%20%28Example%29:admin%40example?secret=JBSWY3DPEHPK3PXP&issuer=Shieldon%20%28Example%29&algorithm=SHA1&digits=6&period=30"
	if got != want {
		t.Errorf("TOTPURI = %q, want %q", got, want)
	}
	if got := rawURLEncode("a-_.~/é"); got != "a-_.~%2F%C3%A9" {
		t.Errorf("rawURLEncode = %q", got)
	}
}

func TestMakesSingleUseRecoveryCodesKeptAsHashes(t *testing.T) {
	codes := GenerateRecoveryCodes(RecoveryCodeCount)
	hashes := HashRecoveryCodes(codes)
	if len(codes) != 10 || len(slices.Compact(slices.Sorted(slices.Values(codes)))) != 10 {
		t.Fatalf("codes = %q", codes)
	}
	pattern := regexp.MustCompile(`^[a-z2-9]{5}-[a-z2-9]{5}$`)
	for _, code := range codes {
		if !pattern.MatchString(code) || strings.ContainsAny(code, "ilo01") {
			t.Errorf("code %q", code)
		}
	}
	sum := sha256.Sum256([]byte(strings.ReplaceAll(codes[0], "-", "")))
	if hashes[0] != hex.EncodeToString(sum[:]) {
		t.Errorf("hash = %s", hashes[0])
	}
	if len(GenerateRecoveryCodes(3)) != 3 || len(GenerateRecoveryCodes(-1)) != 0 {
		t.Error("unexpected count")
	}

	left, ok := RedeemRecoveryCode(hashes, strings.ToUpper(strings.ReplaceAll(codes[3], "-", " ")))
	if !ok || len(left) != 9 || slices.Contains(left, hashes[3]) {
		t.Fatalf("redeem = %d left, %v", len(left), ok)
	}
	if again, ok := RedeemRecoveryCode(left, codes[3]); ok || again != nil {
		t.Errorf("a code was redeemed twice")
	}
	if _, ok := RedeemRecoveryCode(hashes, "aaaaa-aaaaa"); ok {
		t.Errorf("an unknown code was redeemed")
	}
	// Only ASCII is lower-cased, as in PHP: the Kelvin sign is not "k".
	if HashRecoveryCode("Kabcd") == HashRecoveryCode("kabcd") {
		t.Error("a non-ASCII letter was folded")
	}
}

func TestRandomIndexIsUniformOverTheAlphabet(t *testing.T) {
	seen := make([]int, len(recoveryAlphabet))
	for range 5000 {
		seen[randomIndex(len(recoveryAlphabet))]++
	}
	for i, n := range seen {
		if n == 0 {
			t.Errorf("index %d never drawn", i)
		}
	}
	if !bytes.Equal([]byte(recoveryAlphabet), []byte("abcdefghjkmnpqrstuvwxyz23456789")) {
		t.Error("alphabet changed")
	}
}
