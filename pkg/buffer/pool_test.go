package buffer

import (
	"bytes"
	"testing"
)

func TestPoolGetPut(t *testing.T) {
	b := Get()
	if len(b) != DefaultBufferSize {
		t.Fatalf("expected len %d, got %d", DefaultBufferSize, len(b))
	}
	b[0] = 0x42
	Put(b)

	b2 := Get()
	if len(b2) != DefaultBufferSize {
		t.Fatalf("expected len %d, got %d", DefaultBufferSize, len(b2))
	}
	Put(b2)
}

func TestCopyBuffer(t *testing.T) {
	data := []byte("Hello, MeowSTT network engine!")
	src := bytes.NewReader(data)
	dst := &bytes.Buffer{}

	n, err := CopyBuffer(dst, src)
	if err != nil {
		t.Fatalf("CopyBuffer failed: %v", err)
	}
	if n != int64(len(data)) {
		t.Fatalf("copied %d bytes, expected %d", n, len(data))
	}
	if !bytes.Equal(dst.Bytes(), data) {
		t.Fatalf("data mismatch")
	}
}
