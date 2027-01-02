package app

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

const cloudPasswordSchemeV1 = "sha256-email-v1"

// deriveCloudPasswordProof derives the client-side password credential sent to
// the cloud API. The raw password never leaves the device in the request body;
// the server still applies scrypt before storing anything. Email is normalized
// the same way as the backend (trim + lowercase).
func deriveCloudPasswordProof(email, password string) string {
	normalizedEmail := strings.ToLower(strings.TrimSpace(email))
	sum := sha256.Sum256([]byte("tilemcu-password-v1:" + normalizedEmail + ":" + password))
	return hex.EncodeToString(sum[:])
}
