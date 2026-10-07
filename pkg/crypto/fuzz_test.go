package crypto

import (
	"bytes"
	"testing"
)

func FuzzAEADRoundtrip(f *testing.F) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 7)
	}

	aead, err := NewAEADCipher(AEAD_CHACHA20_POLY1305, key)
	if err != nil {
		f.Fatalf("NewAEADCipher failed: %v", err)
	}

	f.Add([]byte("hello world"), []byte("ad-data"))
	f.Add([]byte(""), []byte(""))
	f.Add([]byte("1234567890"), []byte("test"))

	f.Fuzz(func(t *testing.T, payload []byte, ad []byte) {
		sealed, err := SealPacket(aead, payload, ad)
		if err != nil {
			t.Fatalf("SealPacket failed: %v", err)
		}

		decrypted, err := OpenPacket(aead, sealed, ad)
		if err != nil {
			t.Fatalf("OpenPacket failed: %v", err)
		}

		if !bytes.Equal(decrypted, payload) {
			t.Fatalf("Fuzz roundtrip mismatch: got %v, expected %v", decrypted, payload)
		}
	})
}

func FuzzOpenPacketMalformed(f *testing.F) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 13)
	}

	aead, err := NewAEADCipher(AEAD_AES_256_GCM, key)
	if err != nil {
		f.Fatalf("NewAEADCipher failed: %v", err)
	}

	f.Add([]byte("malformed-packet-bytes"))
	f.Add([]byte(""))
	f.Add([]byte{0x00, 0x01, 0x02, 0x03})

	f.Fuzz(func(t *testing.T, malformed []byte) {
		// Must not panic on malformed input
		_, _ = OpenPacket(aead, malformed, []byte("ad"))
	})
}
