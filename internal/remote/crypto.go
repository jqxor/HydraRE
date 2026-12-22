package remote

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

// Secret is the pre-shared key between one PC and one phone. The relay only
// learns Token (a hash), never Secret; frames are AES-256-GCM encrypted.
type Secret [32]byte

func NewSecret() (Secret, error) {
	var s Secret
	if _, err := rand.Read(s[:]); err != nil {
		return s, err
	}
	return s, nil
}

func ParseSecret(value string) (Secret, error) {
	var s Secret
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != len(s) {
		return s, fmt.Errorf("secret must be 64 hex characters")
	}
	copy(s[:], raw)
	return s, nil
}

func (s Secret) Hex() string { return hex.EncodeToString(s[:]) }

// Token is the routing value sent to the relay. It must not be reversible to
// Secret; the relay uses it only to match a node with its client.
func (s Secret) Token() string {
	sum := sha256.Sum256(append([]byte("hydrare-relay-token-v1\x00"), s[:]...))
	return hex.EncodeToString(sum[:])
}

func (s Secret) key() [32]byte {
	return sha256.Sum256(append([]byte("hydrare-relay-aes-v1\x00"), s[:]...))
}

func (s Secret) Seal(plain []byte) ([]byte, error) {
	key := s.key()
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, err
	}
	frame := make([]byte, 1+len(nonce), 1+len(nonce)+len(plain)+aead.Overhead())
	frame[0] = 1
	copy(frame[1:], nonce)
	return aead.Seal(frame, nonce, plain, nil), nil
}

func (s Secret) Open(frame []byte) ([]byte, error) {
	if len(frame) < 2 || frame[0] != 1 {
		return nil, errors.New("not an encrypted frame")
	}
	key := s.key()
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(frame) < 1+aead.NonceSize()+aead.Overhead() {
		return nil, errors.New("encrypted frame too short")
	}
	nonce := frame[1 : 1+aead.NonceSize()]
	return aead.Open(nil, nonce, frame[1+aead.NonceSize():], nil)
}
