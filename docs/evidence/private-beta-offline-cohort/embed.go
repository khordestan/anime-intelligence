// Package betacohort embeds the versioned offline preview reference. It is
// independent of catalog seeding, providers and production permissions.
package betacohort

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"strings"
)

//go:embed expected.json
var expected string

// Reader returns a read-only reader for the checked-in reference.
func Reader() *strings.Reader { return strings.NewReader(expected) }

// SHA256 identifies the exact reviewed artifact behind a receipt.
func SHA256() string {
	sum := sha256.Sum256([]byte(expected))
	return hex.EncodeToString(sum[:])
}
