package store

import (
	"crypto/rand"
	"encoding/hex"
	"io"
)

func randRead(b []byte) (int, error) { return io.ReadFull(rand.Reader, b) }

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := randRead(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
