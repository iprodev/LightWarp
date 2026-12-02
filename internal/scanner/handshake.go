// Package scanner finds WARP endpoints that answer a real WireGuard
// handshake from the current network, and ranks them by round-trip time.
package scanner

import (
	"crypto/hmac"
	"crypto/rand"
	"encoding/binary"
	"hash"
	"sync"
	"time"

	"golang.org/x/crypto/blake2s"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/curve25519"
)

const (
	noiseConstruction = "Noise_IKpsk2_25519_ChaChaPoly_BLAKE2s"
	wgIdentifier      = "WireGuard v1 zx2c4 Jason@zx2c4.com"
	wgLabelMAC1       = "mac1----"

	initiationSize = 148
	responseSize   = 92
)

func blakeHash(parts ...[]byte) [32]byte {
	h, _ := blake2s.New256(nil)
	for _, p := range parts {
		h.Write(p)
	}
	var out [32]byte
	h.Sum(out[:0])
	return out
}

func newBlake() hash.Hash { h, _ := blake2s.New256(nil); return h }

func hmac1(key, in []byte) [32]byte {
	m := hmac.New(newBlake, key)
	m.Write(in)
	var out [32]byte
	m.Sum(out[:0])
	return out
}

func hmac2(key, in0, in1 []byte) [32]byte {
	m := hmac.New(newBlake, key)
	m.Write(in0)
	m.Write(in1)
	var out [32]byte
	m.Sum(out[:0])
	return out
}

// kdf2 is WireGuard's KDF with two outputs.
func kdf2(ck [32]byte, input []byte) (t0, t1 [32]byte) {
	prk := hmac1(ck[:], input)
	t0 = hmac1(prk[:], []byte{0x1})
	t1 = hmac2(prk[:], t0[:], []byte{0x2})
	return
}

func mixHash(h [32]byte, data []byte) [32]byte { return blakeHash(h[:], data) }

var (
	tsMu   sync.Mutex
	tsLast = map[[32]byte][12]byte{}
)

// tai64n returns a strictly increasing TAI64N timestamp per static key.
// Responders drop initiations whose timestamp is not newer than the last one.
func tai64n(key [32]byte) [12]byte {
	tsMu.Lock()
	defer tsMu.Unlock()
	now := time.Now()
	var ts [12]byte
	binary.BigEndian.PutUint64(ts[:8], uint64(0x400000000000000a)+uint64(now.Unix()))
	binary.BigEndian.PutUint32(ts[8:], uint32(now.Nanosecond()))
	if last, ok := tsLast[key]; ok && string(ts[:]) <= string(last[:]) {
		// Bump the last one by 1ns.
		sec := binary.BigEndian.Uint64(last[:8])
		ns := binary.BigEndian.Uint32(last[8:]) + 1
		if ns >= 1e9 {
			sec, ns = sec+1, 0
		}
		binary.BigEndian.PutUint64(ts[:8], sec)
		binary.BigEndian.PutUint32(ts[8:], ns)
	}
	tsLast[key] = ts
	return ts
}

// BuildInitiation builds a WireGuard handshake initiation (message type 1)
// from priv to the responder peerPub. mac2 is left zero (no cookie).
func BuildInitiation(priv, peerPub [32]byte, sender uint32) ([]byte, error) {
	var pub [32]byte
	curve25519.ScalarBaseMult(&pub, &priv)

	ck := blakeHash([]byte(noiseConstruction))
	h := mixHash(mixHash(ck, []byte(wgIdentifier)), peerPub[:])

	var ephPriv, ephPub [32]byte
	if _, err := rand.Read(ephPriv[:]); err != nil {
		return nil, err
	}
	ephPriv[0] &= 248
	ephPriv[31] = (ephPriv[31] & 127) | 64
	curve25519.ScalarBaseMult(&ephPub, &ephPriv)

	msg := make([]byte, initiationSize)
	msg[0] = 1
	binary.LittleEndian.PutUint32(msg[4:8], sender)
	copy(msg[8:40], ephPub[:])
	h = mixHash(h, ephPub[:])
	ck, _ = kdf2(ck, ephPub[:]) // KDF1(ck, e.pub)

	ss, err := curve25519.X25519(ephPriv[:], peerPub[:])
	if err != nil {
		return nil, err
	}
	var key [32]byte
	ck, key = kdf2(ck, ss)
	aead, _ := chacha20poly1305.New(key[:])
	var nonce [12]byte
	encStatic := aead.Seal(nil, nonce[:], pub[:], h[:])
	copy(msg[40:88], encStatic)
	h = mixHash(h, encStatic)

	ss, err = curve25519.X25519(priv[:], peerPub[:])
	if err != nil {
		return nil, err
	}
	ck, key = kdf2(ck, ss)
	_ = ck
	aead, _ = chacha20poly1305.New(key[:])
	ts := tai64n(pub)
	encTS := aead.Seal(nil, nonce[:], ts[:], h[:])
	copy(msg[88:116], encTS)

	macKey := blakeHash([]byte(wgLabelMAC1), peerPub[:])
	mac, _ := blake2s.New128(macKey[:])
	mac.Write(msg[:116])
	mac.Sum(msg[116:116])
	return msg, nil
}

// IsResponse reports whether b is a handshake response to sender.
func IsResponse(b []byte, sender uint32) bool {
	return len(b) == responseSize && b[0] == 2 && binary.LittleEndian.Uint32(b[8:12]) == sender
}
