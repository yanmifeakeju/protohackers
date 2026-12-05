package server_test

import (
	"context"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"protohackers.akeju.me/internal/server"
)

func TestServe(t *testing.T) {
	listener := listen(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- server.Serve(ctx, listener, func(conn net.Conn) {
			defer conn.Close()
			io.Copy(conn, conn)
		})
	}()

	var clients sync.WaitGroup
	for range 5 {
		clients.Go(func() {
			conn, err := net.DialTimeout("tcp", listener.Addr().String(), 2*time.Second)
			if err != nil {
				t.Errorf("dial: %v", err)
				return
			}
			defer conn.Close()
			if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Errorf("set deadline: %v", err)
				return
			}
			const message = "hello\n"
			if _, err := io.WriteString(conn, message); err != nil {
				t.Errorf("write: %v", err)
				return
			}
			response := make([]byte, len(message))
			if _, err := io.ReadFull(conn, response); err != nil {
				t.Errorf("read: %v", err)
				return
			}
			if got := string(response); got != message {
				t.Errorf("response = %q, want %q", got, message)
			}
		})
	}
	clients.Wait()
	cancel()
	waitForShutdown(t, done)
}

func TestServeShutdownWithIdleClient(t *testing.T) {
	listener := listen(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	accepted := make(chan struct{})
	handled := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- server.Serve(ctx, listener, func(conn net.Conn) {
			defer close(handled)
			defer conn.Close()
			close(accepted)
			io.Copy(io.Discard, conn)
		})
	}()

	conn, err := net.DialTimeout("tcp", listener.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	select {
	case <-accepted:
	case <-time.After(2 * time.Second):
		t.Fatal("server did not accept the client")
	}

	cancel()
	waitForShutdown(t, done)
	select {
	case <-handled:
	default:
		t.Error("server returned before its handler finished")
	}
}

func TestServeClosedListener(t *testing.T) {
	listener := listen(t)
	if err := listener.Close(); err != nil {
		t.Fatalf("close listener: %v", err)
	}
	if err := server.Serve(t.Context(), listener, func(net.Conn) {
		t.Error("handler called for a closed listener")
	}); err != nil {
		t.Errorf("Serve: %v", err)
	}
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { listener.Close() })
	return listener
}

func waitForShutdown(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve: %v", err)
		}
	case <-time.After(7 * time.Second):
		t.Fatal("server did not shut down")
	}
}
