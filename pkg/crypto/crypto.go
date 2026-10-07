package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"

	"crypto/sha256"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/curve25519"
	"golang.org/x/crypto/hkdf"
)

var (
	ErrCiphertextTooShort = errors.New("crypto: ciphertext too short")
	ErrDecryptionFailed   = errors.New("crypto: message authentication failed")
	ErrInvalidKeySize     = errors.New("crypto: invalid key size")
)

// GenerateX25519KeyPair generates a Curve25519 private/public keypair.
func GenerateX25519KeyPair() (privKey [32]byte, pubKey [32]byte, err error) {
	if _, err = io.ReadFull(rand.Reader, privKey[:]); err != nil {
		return
	}
	curve25519.ScalarBaseMult(&pubKey, &privKey)
	return
}

// ComputeSharedSecret derives an X25519 shared secret from a private and peer's public key.
func ComputeSharedSecret(privKey [32]byte, peerPubKey [32]byte) ([32]byte, error) {
	var sharedSecret [32]byte
	curve25519.ScalarMult(&sharedSecret, &privKey, &peerPubKey)
	return sharedSecret, nil
}

// DeriveKey derives a cryptographic key using HKDF-SHA256 with optional salt and info context.
func DeriveKey(secret []byte, salt []byte, info []byte, length int) ([]byte, error) {
	if length <= 0 || length > 1024 {
		return nil, ErrInvalidKeySize
	}
	kdf := hkdf.New(sha256.New, secret, salt, info)
	key := make([]byte, length)
	if _, err := io.ReadFull(kdf, key); err != nil {
		return nil, fmt.Errorf("hkdf derive failed: %w", err)
	}
	return key, nil
}

// AEADType represents standard authenticated encryption algorithms.
type AEADType string

const (
	AEAD_AES_128_GCM       AEADType = "aes-128-gcm"
	AEAD_AES_256_GCM       AEADType = "aes-256-gcm"
	AEAD_CHACHA20_POLY1305 AEADType = "chacha20-poly1305"
)

// NewAEADCipher instantiates an AEAD cipher instance from standard Go crypto.
func NewAEADCipher(cipherType AEADType, key []byte) (cipher.AEAD, error) {
	switch cipherType {
	case AEAD_AES_128_GCM:
		if len(key) != 16 {
			return nil, ErrInvalidKeySize
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, err
		}
		return cipher.NewGCM(block)
	case AEAD_AES_256_GCM:
		if len(key) != 32 {
			return nil, ErrInvalidKeySize
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, err
		}
		return cipher.NewGCM(block)
	case AEAD_CHACHA20_POLY1305:
		if len(key) != chacha20poly1305.KeySize {
			return nil, ErrInvalidKeySize
		}
		return chacha20poly1305.New(key)
	default:
		return nil, fmt.Errorf("crypto: unsupported aead algorithm %q", cipherType)
	}
}

// SealPacket encrypts and authenticates plaintext with a fresh random nonce.
// Output format: [Nonce || Ciphertext+Tag]
func SealPacket(aead cipher.AEAD, plaintext, additionalData []byte) ([]byte, error) {
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	out := aead.Seal(nonce, nonce, plaintext, additionalData)
	return out, nil
}

// OpenPacket decrypts and authenticates encrypted data with prepended nonce.
func OpenPacket(aead cipher.AEAD, packet, additionalData []byte) ([]byte, error) {
	nonceSize := aead.NonceSize()
	if len(packet) < nonceSize+aead.Overhead() {
		return nil, ErrCiphertextTooShort
	}
	nonce := packet[:nonceSize]
	ciphertext := packet[nonceSize:]
	plaintext, err := aead.Open(nil, nonce, ciphertext, additionalData)
	if err != nil {
		return nil, ErrDecryptionFailed
	}
	return plaintext, nil
}
