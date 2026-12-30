package access

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Argon2id settings: the OWASP minimum of 19 MiB, two passes and one thread. They are
// written into every hash, so raising them later does not break old passwords.
const (
	hashMemory = 19 * 1024
	hashPasses = 2
	hashLength = 32
)

const (
	minPassword = 12
	maxPassword = 200
)

// notHashed is compared when there is no user, so that the answer takes equally long.
var notHashed = hashPassword("no user has this password")

func hashPassword(password string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt) // never fails
	key := argon2.IDKey([]byte(password), salt, hashPasses, hashMemory, 1, hashLength)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=1$%s$%s", hashMemory, hashPasses,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

func passwordMatches(password, stored string) (bool, error) {
	parts := strings.Split(stored, "$")
	if len(parts) != 6 {
		return false, errors.New("a stored password hash cannot be read")
	}
	var memory, passes uint32
	_, errSettings := fmt.Sscanf(parts[3], "m=%d,t=%d,p=1", &memory, &passes)
	salt, errSalt := base64.RawStdEncoding.DecodeString(parts[4])
	want, errKey := base64.RawStdEncoding.DecodeString(parts[5])
	if err := errors.Join(errSettings, errSalt, errKey); err != nil {
		return false, fmt.Errorf("a stored password hash cannot be read: %w", err)
	}
	got := argon2.IDKey([]byte(password), salt, passes, memory, 1, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// hashingSlot waits until there is memory for one more password hash.
func (s *Service) hashingSlot(ctx context.Context) (release func(), err error) {
	select {
	case s.hashing <- struct{}{}:
		return func() { <-s.hashing }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// commonPasswords are compared without the digits and signs at the end, which people add
// to get past a length rule.
var commonPasswords = []string{
	"", "password", "passw0rd", "p@ssword", "p@ssw0rd", "passwordpassword", "mypassword", "changeme", "welcome",
	"letmein", "iloveyou", "administrator", "admin", "qwerty", "qwertyuiop", "qwertyqwerty", "asdfghjkl",
	"qazwsxedcrfv", "1q2w3e4r5t6y", "1qaz2wsx3edc", "abcdefghijkl", "abcdefghijklmnop", "accountant", "accounting",
	"finance", "company", "kenya", "nairobi",
}

func checkNewPassword(password, email, organisation string) error {
	if n := utf8.RuneCountInString(password); n < minPassword || n > maxPassword {
		return refuse(Invalid, "Use a password of %d to %d characters.", minPassword, maxPassword)
	}
	lower := strings.ToLower(password)
	base := strings.TrimRight(lower, "0123456789 !@#$%^&*().,-_=+?/")
	name, _, _ := strings.Cut(email, "@")
	guesses := append([]string{email, name, organisation}, commonPasswords...)
	characters := map[rune]bool{}
	for _, c := range lower {
		characters[c] = true
	}
	if len(characters) < 5 || slices.Contains(guesses, lower) || slices.Contains(guesses, base) {
		return refuse(Invalid, "This password is easy to guess. Try a few unrelated words.")
	}
	return nil
}

// newToken makes a secret for a session or a set-up link. The tenant number in front tells
// the server where to look; it proves nothing by itself.
func newToken(tenantID int32) (token string, hash []byte) {
	secret := rand.Text()
	return fmt.Sprintf("%d.%s", tenantID, secret), hashToken(secret)
}

func hashToken(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

func readToken(token string) (tenantID int32, hash []byte, ok bool) {
	number, secret, found := strings.Cut(token, ".")
	id, err := strconv.ParseInt(number, 10, 32)
	if !found || err != nil || id <= 0 || secret == "" {
		return 0, nil, false
	}
	return int32(id), hashToken(secret), true
}

// Authenticator secrets are tied to their user, so one copied to another row cannot be read.
func secretOwner(tenantID, userID int32) []byte {
	return fmt.Appendf(nil, "totp:%d:%d", tenantID, userID)
}

func (s *Service) encrypt(secret []byte, tenantID, userID int32) []byte {
	return s.secrets.Seal(nil, nil, secret, secretOwner(tenantID, userID))
}

func (s *Service) decrypt(stored []byte, tenantID, userID int32) ([]byte, error) {
	secret, err := s.secrets.Open(nil, nil, stored, secretOwner(tenantID, userID))
	if err != nil {
		return nil, fmt.Errorf("read an authenticator secret; was ERP_SECRET_KEY changed? %w", err)
	}
	return secret, nil
}

const codeSeconds = 30

func newCodeSecret() []byte {
	secret := make([]byte, 20)
	_, _ = rand.Read(secret) // never fails
	return secret
}

// codeAt is the 6-digit code of RFC 6238 for one 30-second step.
func codeAt(secret []byte, step int64) string {
	mac := hmac.New(sha1.New, secret)
	_ = binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	number := binary.BigEndian.Uint32(sum[offset:]) & 0x7fffffff
	return fmt.Sprintf("%06d", number%1_000_000)
}

// findStep returns the step that a code belongs to. It allows one step either way, because
// phone clocks differ, and refuses a step that was used before.
func findStep(secret []byte, code string, now time.Time, last int64) (int64, bool) {
	code = strings.ReplaceAll(code, " ", "")
	current := now.Unix() / codeSeconds
	for step := current - 1; step <= current+1; step++ {
		if step > last && subtle.ConstantTimeCompare([]byte(codeAt(secret, step)), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

func secretText(secret []byte) string {
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
}

// authenticatorAddress is what the QR code holds.
func authenticatorAddress(secret []byte, organisation, email string) string {
	issuer := "ERP " + organisation
	return fmt.Sprintf("otpauth://totp/%s:%s?secret=%s&issuer=%s",
		url.PathEscape(issuer), url.PathEscape(email), secretText(secret),
		strings.ReplaceAll(url.QueryEscape(issuer), "+", "%20"))
}
