package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/jsontext"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
)

func TestIsPrime(t *testing.T) {
	tests := []struct {
		name string
		n    jsontext.Value
		want bool
	}{
		{"negative", jsontext.Value("-7"), false},
		{"zero", jsontext.Value("0"), false},
		{"one", jsontext.Value("1"), false},
		{"two", jsontext.Value("2"), true},
		{"small prime", jsontext.Value("3"), true},
		{"small composite", jsontext.Value("4"), false},
		{"float", jsontext.Value("7.5"), false},
		{"large invalid number", jsontext.Value("239813095069782022754783254137403891958168463309959299888"), false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isPrime(tc.n).Prime; got != tc.want {
				t.Errorf("isPrime(%v) = %v, want %v", tc.n, got, tc.want)
			}
		})
	}
}

func TestProcess(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "request valid prime number",
			input: `{"method":"isPrime", "number":7}` + "\n",
			want:  `{"method":"isPrime","prime":true}` + "\n",
		},
		{
			name: "multiple requests",
			input: lines(
				`{"method":"isPrime", "number":7}`,
				`{"method":"isPrime", "number":-7}`,
				`{"method":"isPrime", "number":10}`,
				`{"method":"isPrime", "number":5}`,
				`{"method":"isPrime", "number":2}`,
			),
			want: lines(
				`{"method":"isPrime","prime":true}`,
				`{"method":"isPrime","prime":false}`,
				`{"method":"isPrime","prime":false}`,
				`{"method":"isPrime","prime":true}`,
				`{"method":"isPrime","prime":true}`,
			),
		},

		{
			name:  "request extraneous field",
			input: `{"method":"isPrime", "number":7, "extra":"hellooooo"}` + "\n",
			want:  `{"method":"isPrime","prime":true}` + "\n",
		},

		{
			name:  "request exceeding default 64KB scanner buffer",
			input: `{"method":"isPrime", "number":7, "extra":"` + strings.Repeat("a", 70_000) + `"}` + "\n",
			want:  `{"method":"isPrime","prime":true}` + "\n",
		},

		{
			name: "malformed requests no method",
			input: lines(
				`{"method":"isPrime", "number":7}`,
				`{"number": -7}`,
				`{"method":"isPrime", "number":10}`,
				`{"method":"isPrime", "number":5}`,
				`{"method":"isPrime", "number":2}`,
			),
			want: lines(
				`{"method":"isPrime","prime":true}`,
				"malformed",
			),
		},

		{
			name: "malformed requests incorret method",
			input: lines(
				`{"method":"isPrime", "number":7}`,
				`{"method":"hasPrime", "number": -7}`,
				`{"method":"isPrime", "number":10}`,
				`{"method":"isPrime", "number":5}`,
				`{"method":"isPrime", "number":2}`,
			),
			want: lines(
				`{"method":"isPrime","prime":true}`,
				"malformed",
			),
		},
		{
			name: "malformed requests no number",
			input: lines(
				`{"method":"isPrime", "number":7}`,
				`{"method":"isPrime"}`, // no number
				`{"method":"isPrime", "number":10}`,
				`{"method":"isPrime", "number":5}`,
				`{"method":"isPrime", "number":2}`,
			),
			want: lines(
				`{"method":"isPrime","prime":true}`,
				"malformed",
			),
		},

		{
			name: "malformed requests string number",
			input: lines(
				`{"method":"isPrime", "number":7}`,
				`{"method":"isPrime", "number": "7"}`,
				`{"method":"isPrime", "number":10}`,
				`{"method":"isPrime", "number":5}`,
				`{"method":"isPrime", "number":2}`,
			),
			want: lines(
				`{"method":"isPrime","prime":true}`,
				"malformed",
			),
		},

		{
			name: "malformed requests invalid json",
			input: lines(
				`{"method":"isPrime", "number":7}`,
				`{"method":"isPrime"`,
				`{"method":"isPrime", "number":10}`,
				`{"method":"isPrime", "number":5}`,
				`{"method":"isPrime", "number":2}`,
			),
			want: lines(
				`{"method":"isPrime","prime":true}`,
				"malformed",
			),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := strings.NewReader(tc.input)
			out := bytes.Buffer{}

			process(in, &out)

			got := out.String()
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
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

func TestServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- server(ctx, listener, handle)
	}()

	const numClients = 5
	var wg sync.WaitGroup

	for range numClients {
		wg.Go(func() {
			conn, err := net.Dial("tcp", listener.Addr().String())
			if err != nil {
				t.Errorf("dail: %v", err)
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

func lines(s ...string) string {
	return strings.Join(s, "\n") + "\n"
}
