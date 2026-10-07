package crypto

import (
	"bytes"
	"testing"
)

func TestX25519AndHKDF(t *testing.T) {
	alicePriv, alicePub, err := GenerateX25519KeyPair()
	if err != nil {
		t.Fatalf("GenerateX25519KeyPair Alice failed: %v", err)
	}

	bobPriv, bobPub, err := GenerateX25519KeyPair()
	if err != nil {
		t.Fatalf("GenerateX25519KeyPair Bob failed: %v", err)
	}

	aliceSecret, err := ComputeSharedSecret(alicePriv, bobPub)
	if err != nil {
		t.Fatalf("ComputeSharedSecret Alice failed: %v", err)
	}

	bobSecret, err := ComputeSharedSecret(bobPriv, alicePub)
	if err != nil {
		t.Fatalf("ComputeSharedSecret Bob failed: %v", err)
	}

	if !bytes.Equal(aliceSecret[:], bobSecret[:]) {
		t.Fatalf("Shared secrets do not match")
	}

	keyAlice, err := DeriveKey(aliceSecret[:], []byte("salt123"), []byte("meowstt-v1"), 32)
	if err != nil {
		t.Fatalf("DeriveKey failed: %v", err)
	}

	keyBob, err := DeriveKey(bobSecret[:], []byte("salt123"), []byte("meowstt-v1"), 32)
	if err != nil {
		t.Fatalf("DeriveKey failed: %v", err)
	}

	if !bytes.Equal(keyAlice, keyBob) {
		t.Fatalf("Derived keys do not match")
	}
}

func TestAEADCiphers(t *testing.T) {
	ciphers := []struct {
		algo    AEADType
		keySize int
	}{
		{AEAD_AES_128_GCM, 16},
		{AEAD_AES_256_GCM, 32},
		{AEAD_CHACHA20_POLY1305, 32},
	}

	msg := []byte("MeowSTT secure protocol packet payload")
	ad := []byte("session-id-12345")

	for _, tc := range ciphers {
		t.Run(string(tc.algo), func(t *testing.T) {
			key := make([]byte, tc.keySize)
			for i := range key {
				key[i] = byte(i + 1)
			}

			aead, err := NewAEADCipher(tc.algo, key)
			if err != nil {
				t.Fatalf("NewAEADCipher %s failed: %v", tc.algo, err)
			}

			sealed, err := SealPacket(aead, msg, ad)
			if err != nil {
				t.Fatalf("SealPacket failed: %v", err)
			}

			opened, err := OpenPacket(aead, sealed, ad)
			if err != nil {
				t.Fatalf("OpenPacket failed: %v", err)
			}

			if !bytes.Equal(opened, msg) {
				t.Fatalf("Decrypted message does not match original")
			}

			// Tamper test
			sealed[len(sealed)-1] ^= 0xFF
			_, err = OpenPacket(aead, sealed, ad)
			if err == nil {
				t.Fatalf("Expected tamper error, got nil")
			}
		})
	}
}
