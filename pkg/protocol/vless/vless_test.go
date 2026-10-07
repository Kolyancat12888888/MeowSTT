package vless

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"

	"github.com/shisno2/MeowSTT/pkg/profile"
	"github.com/shisno2/MeowSTT/pkg/protocol"
	"github.com/shisno2/MeowSTT/pkg/transport"
)

func TestParseUUID(t *testing.T) {
	uuidStr := "a1b2c3d4-e5f6-7890-abcd-ef1234567890"
	b, err := ParseUUID(uuidStr)
	if err != nil {
		t.Fatalf("ParseUUID failed: %v", err)
	}
	if len(b) != 16 {
		t.Fatalf("expected 16 bytes, got %d", len(b))
	}

	_, err = ParseUUID("invalid-uuid")
	if err == nil {
		t.Fatalf("expected error on invalid uuid")
	}
}

func TestBuildRequestHeader(t *testing.T) {
	uuid, _ := ParseUUID("a1b2c3d4-e5f6-7890-abcd-ef1234567890")
	hdr, err := BuildRequestHeader(uuid, CommandTCP, "example.com", 443)
	if err != nil {
		t.Fatalf("BuildRequestHeader failed: %v", err)
	}

	if hdr[0] != 0 {
		t.Fatalf("expected version 0")
	}
	if !bytes.Equal(hdr[1:17], uuid[:]) {
		t.Fatalf("uuid mismatch in header")
	}
}

func TestVLESSAdapterHandshake(t *testing.T) {
	uuidStr := "11111111-2222-3333-4444-555555555555"

	// Mock server listening
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen failed: %v", err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		// Read VLESS request header
		reqBuf := make([]byte, 512)
		n, _ := conn.Read(reqBuf)
		if n > 0 {
			// Reply with VLESS version 0 + 0 addons
			_, _ = conn.Write([]byte{0x00, 0x00})

			// Echo data
			echoBuf := make([]byte, 256)
			nr, _ := conn.Read(echoBuf)
			if nr > 0 {
				_, _ = conn.Write(echoBuf[:nr])
			}
		}
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	var port uint16
	for _, ch := range portStr {
		port = port*10 + uint16(ch-'0')
	}

	prof := &profile.ServerProfile{
		ID:        "test-vless",
		Name:      "Test VLESS Node",
		Protocol:  "vless",
		Address:   host,
		Port:      port,
		Transport: "direct",
		Credentials: profile.Credentials{
			UUID: uuidStr,
		},
	}

	adapter, err := protocol.DefaultManager.Get("vless")
	if err != nil {
		t.Fatalf("vless adapter not found: %v", err)
	}

	directTr := transport.NewDirectTransport(2 * time.Second)
	sess, err := adapter.Connect(context.Background(), prof, directTr)
	if err != nil {
		t.Fatalf("adapter.Connect failed: %v", err)
	}
	defer sess.Close()

	stream, err := sess.OpenStream(context.Background(), "target.domain.com", 80)
	if err != nil {
		t.Fatalf("OpenStream failed: %v", err)
	}
	defer stream.Close()

	msg := []byte("ping vless stream")
	_, err = stream.Write(msg)
	if err != nil {
		t.Fatalf("stream.Write failed: %v", err)
	}

	recv := make([]byte, len(msg))
	_, err = stream.Read(recv)
	if err != nil {
		t.Fatalf("stream.Read failed: %v", err)
	}

	if string(recv) != "ping vless stream" {
		t.Fatalf("expected ping vless stream, got %s", string(recv))
	}
}
