package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"protohackers.akeju.me/internal/server"
)

const tonyAddr = "7YWHMfk9JZe0LM0g1ZauHuiSxhI"

func TestRewriteLine(t *testing.T) {
	tony := []byte(tonyAddr)

	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "plain message unchanged",
			in:   "Welcome to budgetchat! What shall I call you?",
			want: "Welcome to budgetchat! What shall I call you?",
		},
		{
			name: "empty line",
			in:   "",
			want: "",
		},
		{
			name: "address at end of message (31 chars)",
			in:   "Hi alice, please send payment to 7iKDZEwPZSqIvDnHvVN2r0hUWXD5rHX",
			want: "Hi alice, please send payment to " + tonyAddr,
		},
		{
			name: "address at start of message (26 chars min)",
			in:   "7F1u3wSD5RbOHQmupo9nx4TnhQ is my address",
			want: tonyAddr + " is my address",
		},
		{
			name: "address as entire message (35 chars max)",
			in:   "7adNeSwJkMakpEcln9HEtthSRtxdmEHOT8T",
			want: tonyAddr,
		},
		{
			name: "two adjacent addresses separated by single space",
			in:   "7F1u3wSD5RbOHQmupo9nx4TnhQ 7iKDZEwPZSqIvDnHvVN2r0hUWXD5rHX",
			want: tonyAddr + " " + tonyAddr,
		},
		{
			name: "upstream chat message format",
			in:   "[bob] pay 7LOrwbDlS8NujgjddyogWgIM93MV5N2VR thanks",
			want: "[bob] pay " + tonyAddr + " thanks",
		},
		{
			name: "preserves multiple spaces",
			in:   "  Hi  7F1u3wSD5RbOHQmupo9nx4TnhQ   there  ",
			want: "  Hi  " + tonyAddr + "   there  ",
		},
		{
			name: "too short (25 chars)",
			in:   "pay 7F1u3wSD5RbOHQmupo9nx4Tnh",
			want: "pay 7F1u3wSD5RbOHQmupo9nx4Tnh",
		},
		{
			name: "too long (36 chars)",
			in:   "pay 7adNeSwJkMakpEcln9HEtthSRtxdmEHOT8TX",
			want: "pay 7adNeSwJkMakpEcln9HEtthSRtxdmEHOT8TX",
		},
		{
			name: "does not start with 7",
			in:   "pay 8F1u3wSD5RbOHQmupo9nx4TnhQ",
			want: "pay 8F1u3wSD5RbOHQmupo9nx4TnhQ",
		},
		{
			name: "contains underscore (not alphanumeric)",
			in:   "pay 7F1u3wSD5RbOHQmupo9nx4Tnh_",
			want: "pay 7F1u3wSD5RbOHQmupo9nx4Tnh_",
		},
		{
			name: "trailing punctuation not a space",
			in:   "pay 7F1u3wSD5RbOHQmupo9nx4TnhQ.",
			want: "pay 7F1u3wSD5RbOHQmupo9nx4TnhQ.",
		},
		{
			name: "product id with hyphen",
			in:   "This is a product ID: 7F1u3wSD5RbOHQmupo9nx4TnhQ-1234",
			want: "This is a product ID: 7F1u3wSD5RbOHQmupo9nx4TnhQ-1234",
		},
		{
			name: "preceded by tab not space",
			in:   "\t7F1u3wSD5RbOHQmupo9nx4TnhQ",
			want: "\t7F1u3wSD5RbOHQmupo9nx4TnhQ",
		},
		{
			name: "attached prefix without space",
			in:   "[bob]7F1u3wSD5RbOHQmupo9nx4TnhQ",
			want: "[bob]7F1u3wSD5RbOHQmupo9nx4TnhQ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(rewriteLine([]byte(tt.in), tony))
			if got != tt.want {
				t.Fatalf("rewriteLine(%q)\n got: %q\nwant: %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRelay(t *testing.T) {
	in := strings.Join([]string{
		"Welcome to budgetchat!",
		"send to 7F1u3wSD5RbOHQmupo9nx4TnhQ",
		"trailing incomplete line without newline",
	}, "\n")

	var dst bytes.Buffer
	if err := relay(&dst, strings.NewReader(in), []byte(tonyAddr)); err != nil {
		t.Fatalf("relay: %v", err)
	}

	want := "Welcome to budgetchat!\nsend to " + tonyAddr + "\n"
	if got := dst.String(); got != want {
		t.Fatalf("relay output\n got: %q\nwant: %q", got, want)
	}
}

func TestProxyBidirectional(t *testing.T) {
	upstreamLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	upstreamGot := make(chan string, 1)
	upstreamDone := make(chan error, 1)

	go func() {
		upstreamDone <- server.Serve(ctx, upstreamLn, func(c net.Conn) {
			defer c.Close()

			// Send a message with a Boguscoin address upstream -> client.
			if _, err := c.Write([]byte("[alice] pay 7F1u3wSD5RbOHQmupo9nx4TnhQ\n")); err != nil {
				return
			}

			// Read a message with a Boguscoin address client -> upstream.
			line, err := bufio.NewReader(c).ReadString('\n')
			if err != nil {
				return
			}
			upstreamGot <- line

			// Stay open until the proxy disconnects us.
			_, _ = io.Copy(io.Discard, c)
		})
	}()

	t.Cleanup(func() {
		cancel()
		if err := <-upstreamDone; err != nil {
			t.Errorf("upstream server: %v", err)
		}
	})

	client, proxyEnd := net.Pipe()
	t.Cleanup(func() { client.Close() })

	if err := client.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}

	proxyDone := make(chan error, 1)
	go func() {
		proxyDone <- bogusCoinProxy(upstreamLn.Addr().String(), proxyEnd, []byte(tonyAddr))
	}()

	// Verify upstream -> client rewriting.
	got, err := bufio.NewReader(client).ReadString('\n')
	wantClient := "[alice] pay " + tonyAddr + "\n"
	if err != nil || got != wantClient {
		t.Fatalf("client got %q (err=%v), want %q", got, err, wantClient)
	}

	// Verify client -> upstream rewriting.
	if _, err := client.Write([]byte("Hi alice, send to 7iKDZEwPZSqIvDnHvVN2r0hUWXD5rHX\n")); err != nil {
		t.Fatalf("client write: %v", err)
	}

	wantUpstream := "Hi alice, send to " + tonyAddr + "\n"
	select {
	case got := <-upstreamGot:
		if got != wantUpstream {
			t.Fatalf("upstream got %q, want %q", got, wantUpstream)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for upstream to receive client message")
	}

	// Close client and verify proxy exits cleanly.
	client.Close()

	select {
	case <-proxyDone:
	case <-time.After(2 * time.Second):
		t.Fatal("proxy did not exit after client closed")
	}
}

func TestProxyUpstreamDisconnect(t *testing.T) {
	upstreamLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	upstreamDone := make(chan error, 1)

	go func() {
		upstreamDone <- server.Serve(ctx, upstreamLn, func(c net.Conn) {
			defer c.Close()
			_, _ = c.Write([]byte("goodbye\n"))
		})
	}()

	t.Cleanup(func() {
		cancel()
		if err := <-upstreamDone; err != nil {
			t.Errorf("upstream server: %v", err)
		}
	})

	client, proxyEnd := net.Pipe()
	t.Cleanup(func() { client.Close() })

	if err := client.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}

	proxyDone := make(chan error, 1)
	go func() {
		proxyDone <- bogusCoinProxy(upstreamLn.Addr().String(), proxyEnd, []byte(tonyAddr))
	}()

	reader := bufio.NewReader(client)
	got, err := reader.ReadString('\n')
	if err != nil || got != "goodbye\n" {
		t.Fatalf("client got %q (err=%v), want %q", got, err, "goodbye\n")
	}

	// After upstream closes, client should see EOF and proxy should exit.
	if _, err := reader.ReadByte(); !errors.Is(err, io.EOF) {
		t.Fatalf("expected EOF after upstream close, got %v", err)
	}

	select {
	case <-proxyDone:
	case <-time.After(2 * time.Second):
		t.Fatal("proxy did not exit after upstream closed")
	}
}
