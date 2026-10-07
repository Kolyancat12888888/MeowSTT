package transport

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestRegistry(t *testing.T) {
	reg := NewRegistry()
	direct := NewDirectTransport(2 * time.Second)
	reg.Register(direct)

	got, ok := reg.Get("direct")
	if !ok || got.Name() != "direct" {
		t.Fatalf("expected direct transport")
	}

	_, ok = reg.Get("nonexistent")
	if ok {
		t.Fatalf("expected false for nonexistent transport")
	}
}

func TestWSTransportUpgrade(t *testing.T) {
	// Create local mock HTTP/WS server
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		buf := make([]byte, 1024)
		n, _ := conn.Read(buf)
		req := string(buf[:n])
		if strings.Contains(req, "Upgrade: websocket") {
			resp := "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n"
			_, _ = conn.Write([]byte(resp))

			// Echo loop
			echoBuf := make([]byte, 256)
			nr, _ := conn.Read(echoBuf)
			if nr > 0 {
				_, _ = conn.Write(echoBuf[:nr])
			}
		}
	}()

	wsTransport := NewWSTransport(2 * time.Second)
	stream, err := wsTransport.DialStream(context.Background(), DialOptions{
		TargetAddress: ln.Addr().String(),
		WebSocket: &WSOptions{
			Path: "/ws",
		},
	})
	if err != nil {
		t.Fatalf("DialStream WS failed: %v", err)
	}
	defer stream.Close()

	msg := []byte("hello ws")
	_, err = stream.Write(msg)
	if err != nil {
		t.Fatalf("stream.Write failed: %v", err)
	}

	recv := make([]byte, len(msg))
	_, err = stream.Read(recv)
	if err != nil {
		t.Fatalf("stream.Read failed: %v", err)
	}

	if string(recv) != "hello ws" {
		t.Fatalf("expected 'hello ws', got '%s'", string(recv))
	}
}
