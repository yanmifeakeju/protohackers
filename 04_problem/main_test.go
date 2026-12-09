package main

import (
	"net"
	"strings"
	"testing"
	"time"
)

func TestHandle(t *testing.T) {
	server, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		done <- handle(server, &store{})
	}()
	t.Cleanup(func() {
		server.Close()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("handle: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Error("handle did not return after the connection closed")
		}
	})

	client, err := net.Dial("udp4", server.LocalAddr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { client.Close() })

	for _, tt := range []struct {
		name    string
		request string
		want    string // Empty means the request must not produce a reply.
	}{
		{name: "missing key", request: "missing", want: "missing="},
		{name: "insert", request: "hello=world"},
		{name: "retrieve", request: "hello", want: "hello=world"},
		{name: "replace", request: "hello=again"},
		{name: "retrieve replacement", request: "hello", want: "hello=again"},
		{name: "empty value", request: "hello="},
		{name: "retrieve empty value", request: "hello", want: "hello="},
		{name: "empty key", request: "=value"},
		{name: "retrieve empty key", request: "", want: "=value"},
		{name: "empty key and value", request: "="},
		{name: "retrieve empty key and value", request: "", want: "="},
		{name: "equals in value", request: "equation=a=b=c"},
		{name: "retrieve equals in value", request: "equation", want: "equation=a=b=c"},
		{name: "binary data", request: "\x00\xff=\x00\xfe"},
		{name: "retrieve binary data", request: "\x00\xff", want: "\x00\xff=\x00\xfe"},
		{name: "version", request: "version", want: "version=Ken's Key-Value Store 1.0"},
		{name: "overwrite version", request: "version=replaced"},
		{name: "version stays unchanged", request: "version", want: "version=Ken's Key-Value Store 1.0"},
		{name: "999 byte insert", request: "large=" + strings.Repeat("x", 993)},
		{name: "retrieve large value", request: "large", want: "large=" + strings.Repeat("x", 993)},
		{name: "earlier entry survives buffer reuse", request: "equation", want: "equation=a=b=c"},
	} {
		// These steps deliberately share a store and run in order.
		if !t.Run(tt.name, func(t *testing.T) {
			if err := client.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
				t.Fatalf("set write deadline: %v", err)
			}
			if _, err := client.Write([]byte(tt.request)); err != nil {
				t.Fatalf("write: %v", err)
			}

			wait := 3 * time.Second
			if tt.want == "" {
				wait = 100 * time.Millisecond
			}
			if err := client.SetReadDeadline(time.Now().Add(wait)); err != nil {
				t.Fatalf("set read deadline: %v", err)
			}
			buf := make([]byte, 2048)
			n, err := client.Read(buf)
			if tt.want == "" {
				if err, ok := err.(net.Error); ok && err.Timeout() {
					return
				}
				t.Fatalf("insert replied with %q, err %v; want a read timeout", buf[:n], err)
			}
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			if got := string(buf[:n]); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		}) {
			return
		}
	}
}
