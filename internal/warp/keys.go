package warp

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"

	"golang.org/x/crypto/curve25519"
)

// Key is a Curve25519 key as used by WireGuard.
type Key [32]byte

// NewPrivateKey generates a clamped Curve25519 private key.
func NewPrivateKey() (Key, error) {
	var k Key
	if _, err := rand.Read(k[:]); err != nil {
		return k, err
	}
	k[0] &= 248
	k[31] = (k[31] & 127) | 64
	return k, nil
}

// ParseKey decodes a base64 (standard WireGuard) or hex encoded key.
func ParseKey(s string) (Key, error) {
	var k Key
	var b []byte
	var err error
	switch len(s) {
	case 44:
		b, err = base64.StdEncoding.DecodeString(s)
	case 64:
		b, err = hex.DecodeString(s)
	default:
		return k, fmt.Errorf("invalid key length %d", len(s))
	}
	if err != nil {
		return k, err
	}
	if len(b) != 32 {
		return k, errors.New("key must be 32 bytes")
	}
	copy(k[:], b)
	return k, nil
}

// Public derives the public key of a private key.
func (k Key) Public() Key {
	var pub Key
	curve25519.ScalarBaseMult((*[32]byte)(&pub), (*[32]byte)(&k))
	return pub
}

func (k Key) String() string { return base64.StdEncoding.EncodeToString(k[:]) }
func (k Key) Hex() string    { return hex.EncodeToString(k[:]) }
func (k Key) IsZero() bool   { return k == Key{} }

func (k Key) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

func (k *Key) UnmarshalText(b []byte) error {
	p, err := ParseKey(string(b))
	if err != nil {
		return err
	}
	*k = p
	return nil
}
