package initcmd

import (
	"crypto/rand"
	"fmt"
	"io"
)

// NewUUIDv4 generates a random RFC 4122 version 4 UUID string.
func NewUUIDv4() (string, error) {
	var b [16]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		return "", fmt.Errorf("failed to generate random UUID: %w", err)
	}
	// Set version (4) and RFC 4122 variant (10xx).
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80

	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4],
		b[4:6],
		b[6:8],
		b[8:10],
		b[10:16],
	), nil
}
