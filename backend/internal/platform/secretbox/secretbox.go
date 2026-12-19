// Package secretbox encrypts small secrets (aggregator keys) at rest with
// AES-256-GCM. The key comes from BARRAPOS_SECRETS_KEY.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
)

type Box struct{ aead cipher.AEAD }

// New takes a 32-byte key.
func New(key []byte) (*Box, error) {
	if len(key) != 32 {
		return nil, errors.New("secretbox: key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// DevKey is a fixed key for local development only.
func DevKey() []byte {
	k := sha256.Sum256([]byte("barrapos-dev-only-secrets-key"))
	return k[:]
}

// Seal encrypts plain. aad binds the ciphertext to its owner (e.g. the
// row id), so a value copied to another row does not decrypt.
func (b *Box) Seal(plain, aad []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, plain, aad), nil
}

func (b *Box) Open(sealed, aad []byte) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(sealed) < n {
		return nil, errors.New("secretbox: sealed value too short")
	}
	return b.aead.Open(nil, sealed[:n], sealed[n:], aad)
}
