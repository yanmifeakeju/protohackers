package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
)

func startTestServer(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}

	t.Cleanup(func() {
		listener.Close()
	})

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go handle(conn)
		}
	}()

	return listener.Addr().String()
}

func echoRoundTrip(t *testing.T, addr string, payload []byte) []byte {
	t.Helper()

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("failed to dial: %v", err)
	}
	defer conn.Close()

	tcpConn, ok := conn.(*net.TCPConn)
	if !ok {
		t.Fatalf("expected *net.TCPConn, got %T", conn)
	}

	if _, err := tcpConn.Write(payload); err != nil {
		t.Fatalf("failed to write: %v", err)
	}

	if err := tcpConn.CloseWrite(); err != nil {
		t.Fatalf("failed to close write side: %v", err)
	}

	got, err := io.ReadAll(tcpConn)
	if err != nil {
		t.Fatalf("failed to read response: %v", err)
	}

	return got
}

func TestEcho(t *testing.T) {
	addr := startTestServer(t)

	tests := []struct {
		name    string
		payload []byte
	}{
		{
			name:    "empty payload",
			payload: []byte{},
		},
		{
			name:    "plain text",
			payload: []byte("hello protohackers\n"),
		},
		{
			name: "binary data with all byte values",
			payload: func() []byte {
				b := make([]byte, 256)
				for i := range b {
					b[i] = byte(i)
				}
				return b
			}(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := echoRoundTrip(t, addr, tc.payload)
			if !bytes.Equal(got, tc.payload) {
				t.Errorf("got %v, want %v", got, tc.payload)
			}
		})
	}
}

func TestConcurrentClients(t *testing.T) {
	addr := startTestServer(t)

	const numClients = 5
	var wg sync.WaitGroup
	wg.Add(numClients)

	for i := range numClients {
		go func(id int) {
			defer wg.Done()

			payload := fmt.Appendf(nil, "client-%d-payload-\x00\xff", id)
			got := echoRoundTrip(t, addr, payload)
			if !bytes.Equal(got, payload) {
				t.Errorf("client %d: got %q, want %q", id, got, payload)
			}
		}(i)
	}

	wg.Wait()
}

func TestStreamingEchoBeforeEOF(t *testing.T) {
	addr := startTestServer(t)

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("failed to dial: %v", err)
	}
	defer conn.Close()

	tcpConn := conn.(*net.TCPConn)

	chunks := [][]byte{
		[]byte("first chunk"),
		[]byte("second chunk"),
		{0x00, 0x01, 0xfe, 0xff},
	}

	for _, chunk := range chunks {
		if _, err := tcpConn.Write(chunk); err != nil {
			t.Fatalf("failed to write chunk: %v", err)
		}

		buf := make([]byte, len(chunk))
		if _, err := io.ReadFull(tcpConn, buf); err != nil {
			t.Fatalf("failed to read echoed chunk: %v", err)
		}

		if !bytes.Equal(buf, chunk) {
			t.Errorf("got %q, want %q", buf, chunk)
		}
	}

	if err := tcpConn.CloseWrite(); err != nil {
		t.Fatalf("failed to close write side: %v", err)
	}

	rest, err := io.ReadAll(tcpConn)
	if err != nil {
		t.Fatalf("failed to read EOF: %v", err)
	}
	if len(rest) != 0 {
		t.Errorf("expected EOF with no extra bytes, got %q", rest)
	}
}
