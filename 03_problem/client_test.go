package main

import (
	"bufio"
	"errors"
	"net"
	"os"
	"sync"
	"testing"
	"time"
)

func TestClientWritesInOrder(t *testing.T) {
	conn, peer := net.Pipe()
	c := newClient("alice", conn)
	t.Cleanup(func() { c.Close(); peer.Close(); waitForWriter(t, c.exited) })
	if err := peer.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"first\n", "second\n"} {
		if !c.enqueue(line) {
			t.Fatal("enqueue failed")
		}
	}
	reader := bufio.NewReader(peer)
	readChatLine(t, reader, "first\n")
	readChatLine(t, reader, "second\n")
}

func TestClientCloseUnblocksIO(t *testing.T) {
	conn, peer := net.Pipe()
	defer peer.Close()
	c := newClient("alice", conn)
	defer c.Close()

	readExited := make(chan struct{})
	go func() {
		defer close(readExited)
		var b [1]byte
		_, _ = conn.Read(b[:])
	}()
	c.enqueue("blocked write\n")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(c.Close)
	}
	wg.Wait()
	waitForExit(t, readExited)
	waitForWriter(t, c.exited)
	if c.enqueue("after close\n") {
		t.Error("enqueue succeeded after Close returned")
	}
}

type failingWriteConn struct {
	net.Conn
	err error
}

func (c failingWriteConn) Write([]byte) (int, error) {
	return 0, c.err
}

func TestClientWriteFailureClosesConnection(t *testing.T) {
	conn, peer := net.Pipe()
	defer peer.Close()
	if err := peer.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}

	writeErr := errors.New("write failed")
	c := newClient("alice", failingWriteConn{Conn: conn, err: writeErr})
	defer c.Close()
	if !c.enqueue("hello\n") {
		t.Fatal("enqueue failed")
	}

	if err := waitForWriter(t, c.exited); !errors.Is(err, writeErr) {
		t.Fatalf("writer error: got %v, want %v", err, writeErr)
	}

	select {
	case <-c.done:
	default:
		t.Fatal("write failure did not close client")
	}

	var b [1]byte
	if _, err := peer.Read(b[:]); err == nil {
		t.Fatal("connection remained open")
	} else if errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("connection remained open until deadline")
	}
}

func waitForExit(t *testing.T, exited <-chan struct{}) {
	t.Helper()

	select {
	case <-exited:
	case <-time.After(3 * time.Second):
		t.Fatal("goroutine did not exit")
	}
}

func TestClientCloseReportsNil(t *testing.T) {
	conn, peer := net.Pipe()
	defer peer.Close()

	c := newClient("alice", conn)
	c.Close()

	if err := waitForWriter(t, c.exited); err != nil {
		t.Fatalf("idle writer shutdown: %v", err)
	}
}

func waitForWriter(t *testing.T, exited <-chan error) error {
	t.Helper()

	select {
	case err := <-exited:
		return err
	case <-time.After(3 * time.Second):
		t.Fatal("writer did not exit")
		return nil
	}
}
