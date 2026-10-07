package tun

import (
	"bytes"
	"testing"
)

func TestMemoryDevice(t *testing.T) {
	dev := NewMemoryDevice("testtun0", 1500)
	defer dev.Close()

	if dev.Name() != "testtun0" {
		t.Fatalf("expected name testtun0, got %s", dev.Name())
	}
	if dev.MTU() != 1500 {
		t.Fatalf("expected MTU 1500, got %d", dev.MTU())
	}

	testPkt := []byte{0x45, 0x00, 0x00, 0x14, 0x00, 0x00, 0x00, 0x00, 0x40, 0x06, 0x00, 0x00, 192, 168, 1, 10, 8, 8, 8, 8}
	dev.InjectPacket(testPkt)

	readBuf := make([]byte, 1500)
	n, err := dev.Read(readBuf)
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}

	if !bytes.Equal(readBuf[:n], testPkt) {
		t.Fatalf("read packet mismatch")
	}

	hdr, err := ParseIPv4(readBuf[:n])
	if err != nil {
		t.Fatalf("ParseIPv4 failed: %v", err)
	}
	if hdr.Protocol != 6 { // TCP
		t.Fatalf("expected proto 6, got %d", hdr.Protocol)
	}
	if hdr.DstIP.String() != "8.8.8.8" {
		t.Fatalf("expected dst 8.8.8.8, got %s", hdr.DstIP.String())
	}
}
