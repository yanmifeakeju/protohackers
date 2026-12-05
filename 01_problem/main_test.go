package main

import (
	"bufio"
	"context"
	"io"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"protohackers.akeju.me/internal/server"
)

func TestProcess(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    bool
		wantErr bool
	}{
		{"valid prime", `{"method":"isPrime","number":7}`, true, false},
		{"valid prime e0", `{"method":"isPrime","number":7e0}`, true, false},
		{"valid prime e1", `{"method":"isPrime","number":0.7e1}`, true, false},
		{"valid prime decimal", `{"method":"isPrime","number":7.0}`, true, false},
		{"valid composite", `{"method":"isPrime","number":10}`, false, false},
		{"valid composite decimal", `{"method":"isPrime","number":10.0}`, false, false},
		{"valid negative", `{"method":"isPrime","number":-7}`, false, false},
		{"valid float", `{"method":"isPrime","number":7.5}`, false, false},
		{"valid float e1", `{"method":"isPrime","number":75e-1}`, false, false},
		{"valid huge composite", `{"method":"isPrime","number":239813095069782022754783254137403891958168463309959299888}`, false, false},
		{"valid huge prime", `{"method":"isPrime","number":999999999999999989}`, true, false},
		{"valid huge prime decimal", `{"method":"isPrime","number":999999999999999989.0}`, true, false},
		{"valid extraneous field", `{"method":"isPrime","number":7,"extra":"hello"}`, true, false},
		{"malformed no method", `{"number":7}`, false, true},
		{"malformed wrong method", `{"method":"hasPrime","number":7}`, false, true},
		{"malformed no number", `{"method":"isPrime"}`, false, true},
		{"malformed string number", `{"method":"isPrime","number":"7"}`, false, true},
		{"malformed invalid json", `{"method":"isPrime"`, false, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := process([]byte(tc.input))
			if (err != nil) != tc.wantErr {
				t.Fatalf("process() err = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr && got.Prime != tc.want {
				t.Errorf("process() Prime = %v, want %v", got.Prime, tc.want)
			}
		})
	}
}

func TestHandle(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()

	go handle(serverConn)

	reader := bufio.NewReader(clientConn)

	// 1. Send a valid request -> read valid response
	if _, err := io.WriteString(clientConn, `{"method":"isPrime","number":7}`+"\n"); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	got, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}

	if want := `{"method":"isPrime","prime":true}` + "\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	// 2. Send a malformed request -> read "malformed\n"
	if _, err := io.WriteString(clientConn, `{"method":"wrong"}`+"\n"); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	got, err = reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}

	if want := "malformed\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	// 3. Prove handle() closed the connection: next read must return io.EOF
	if _, err := reader.ReadByte(); err != io.EOF {
		t.Errorf("expected io.EOF after malformed request, got %v", err)
	}
}

func TestHandleMultiple(t *testing.T) {
	serverConn, clientConn := net.Pipe()

	if err := clientConn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}

	defer clientConn.Close()

	go handle(serverConn)

	reader := bufio.NewReader(clientConn)

	chunks := []string{
		`{"method":"isPrime","number":7}`,
		`{"method":"isPrime","number":10}`,
		`{"method":"isPrime","number":2}`,
		`{"method":"isPrime","number":1}`,
		`{"method":"isPrime","number":-7}`,
	}

	response := []string{}

	for _, chunk := range chunks {
		if _, err := io.WriteString(clientConn, chunk+"\n"); err != nil {
			t.Fatalf("write failed: %v", err)
		}

		got, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read failed: %v", err)
		}

		response = append(response, got)
	}

	want := []string{
		`{"method":"isPrime","prime":true}` + "\n",
		`{"method":"isPrime","prime":false}` + "\n",
		`{"method":"isPrime","prime":true}` + "\n",
		`{"method":"isPrime","prime":false}` + "\n",
		`{"method":"isPrime","prime":false}` + "\n",
	}

	if !slices.Equal(response, want) {
		t.Errorf("got %v, want %v", response, want)
	}
}

func TestServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- server.Serve(ctx, listener, handle)
	}()

	const numClients = 5
	var wg sync.WaitGroup

	for range numClients {
		wg.Go(func() {
			conn, err := net.Dial("tcp", listener.Addr().String())
			if err != nil {
				t.Errorf("dial: %v", err)
				return
			}

			defer conn.Close()

			if _, err := io.WriteString(conn, `{"method":"isPrime","number":7}`+"\n"); err != nil {
				t.Errorf("write: %v", err)
				return
			}

			got, err := bufio.NewReader(conn).ReadString('\n')
			if err != nil {
				t.Errorf("read: %v", err)
				return
			}

			if want := `{"method":"isPrime","prime":true}` + "\n"; got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}

	wg.Wait()
	cancel()

	if err := <-errCh; err != nil {
		t.Errorf("server: %v", err)
	}
}

func TestServerShutdownWithIdleClient(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	defer listener.Close()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	accepted := make(chan struct{})
	done := make(chan error, 1)

	go func() {
		done <- server.Serve(ctx, listener, func(conn net.Conn) {
			close(accepted)
			handle(conn)
		})
	}()

	conn, err := net.DialTimeout("tcp", listener.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	defer conn.Close()

	select {
	case <-accepted:
	case <-time.After(2 * time.Second):
		t.Fatal("server did not accept the client")
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("server returned an error: %v", err)
		}

	case <-time.After(7 * time.Second):
		t.Fatal("server did not shutdown with an idle client")
	}
}
