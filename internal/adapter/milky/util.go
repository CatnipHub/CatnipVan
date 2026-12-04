package milky

import (
	"crypto/rand"
	"encoding/hex"
)

func newEcho() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
