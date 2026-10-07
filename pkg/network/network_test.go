package network

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/shisno2/MeowSTT/pkg/statistics"
)

func TestTCPServerStartClose(t *testing.T) {
	stats := statistics.NewManager()
	echoHandler := func(ctx context.Context, conn net.Conn) {
		buf := make([]byte, 64)
		n, _ := conn.Read(buf)
		if n > 0 {
			_, _ = conn.Write(buf[:n])
		}
	}

	server := NewTCPServer(TCPConfig{
		ListenAddr: "127.0.0.1:0", // OS picks free port
	}, echoHandler, stats)

	if err := server.Start(); err != nil {
		t.Fatalf("TCPServer.Start failed: %v", err)
	}

	addr := server.listener.Addr().String()

	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("Dial failed: %v", err)
	}

	msg := []byte("ping")
	_, _ = conn.Write(msg)
	recv := make([]byte, 4)
	_, _ = conn.Read(recv)
	conn.Close()

	if string(recv) != "ping" {
		t.Fatalf("expected ping, got %s", string(recv))
	}

	if err := server.Close(); err != nil {
		t.Fatalf("TCPServer.Close failed: %v", err)
	}
}

func TestUDPServerStartClose(t *testing.T) {
	stats := statistics.NewManager()
	server := NewUDPServer(UDPConfig{
		ListenAddr:     "127.0.0.1:0",
		SessionTimeout: 100 * time.Millisecond,
	}, stats, nil)

	if err := server.Start(); err != nil {
		t.Fatalf("UDPServer.Start failed: %v", err)
	}

	addr := server.listener.LocalAddr().String()

	clientConn, err := net.Dial("udp", addr)
	if err != nil {
		t.Fatalf("Dial UDP failed: %v", err)
	}

	_, _ = clientConn.Write([]byte("udp packet"))
	clientConn.Close()

	time.Sleep(50 * time.Millisecond)
	snap := stats.Snapshot()
	if snap.RxPackets == 0 {
		t.Fatalf("expected at least 1 RxPacket, got 0")
	}

	if err := server.Close(); err != nil {
		t.Fatalf("UDPServer.Close failed: %v", err)
	}
}
