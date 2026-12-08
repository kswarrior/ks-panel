package dbprov

import (
	"crypto/rand"
	"fmt"
	"strings"
)

// passwordAlphabet excludes visually ambiguous characters and every
// character that needs escaping in MySQL/PostgreSQL/Redis/Mongo URI and DDL
// grammars. 24 characters from a 56-symbol alphabet carry ~139 bits.
const passwordAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

const generatedPasswordLen = 24

// GeneratePassword returns a cryptographically secure password using
// rejection sampling (no modulo bias) from the engine-safe alphabet.
func GeneratePassword() (string, error) {
	buf := make([]byte, generatedPasswordLen)
	limit := byte(256 - (256 % len(passwordAlphabet)))
	i := 0
	var b [1]byte
	for i < len(buf) {
		if _, err := rand.Read(b[:]); err != nil {
			return "", fmt.Errorf("failed to generate password: %w", err)
		}
		if b[0] >= limit {
			continue
		}
		buf[i] = passwordAlphabet[int(b[0])%len(passwordAlphabet)]
		i++
	}
	return string(buf), nil
}

// ValidatePassword enforces the shared credential policy: 8-128 printable
// characters, no control characters and no whitespace that would break CLI
// argument or URI handling. Auto-generated passwords always satisfy this.
func ValidatePassword(password string) error {
	if len(password) < 8 || len(password) > 128 {
		return fmt.Errorf("%w: password must be 8-128 characters", ErrInvalidPassword)
	}
	for _, r := range password {
		if r < 0x21 || r == 0x7f {
			return fmt.Errorf("%w: password must not contain spaces or control characters", ErrInvalidPassword)
		}
	}
	return nil
}

// SQLStringLiteral returns a validated password as a single-quoted SQL string
// literal. Passwords are restricted to printable non-space characters, so the
// only grammar-sensitive byte is the single quote (MySQL also treats
// backslash as an escape by default).
func SQLStringLiteral(password string, backslashEscapes bool) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	var b strings.Builder
	b.Grow(len(password) + 2)
	b.WriteByte('\'')
	for _, r := range password {
		switch {
		case r == '\'':
			b.WriteString("''")
		case r == '\\' && backslashEscapes:
			b.WriteString(`\\`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('\'')
	return b.String(), nil
}
