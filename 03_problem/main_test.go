package main

import (
	"bufio"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestChat(t *testing.T) {
	handle := chat(&room{})
	alice, aliceReader := chatClient(t, handle)
	writeChatLine(t, alice, "alice\r\n")
	readChatLine(t, aliceReader, "* The room contains: \n")

	bob, bobReader := chatClient(t, handle)
	writeChatLine(t, bob, "bob\n")
	readChatLine(t, bobReader, "* The room contains: alice\n")
	readChatLine(t, aliceReader, "* bob has entered the room\n")

	writeChatLine(t, alice, "hello\n")
	readChatLine(t, bobReader, "[alice] hello\n")
	writeChatLine(t, bob, strings.Repeat("x", 1000)+"\n")
	readChatLine(t, aliceReader, "[bob] "+strings.Repeat("x", 1000)+"\n")

	if err := bob.Close(); err != nil {
		t.Fatalf("close bob: %v", err)
	}
	readChatLine(t, aliceReader, "* bob has left the room\n")
}

func TestChatNames(t *testing.T) {
	for _, tt := range []struct {
		name  string
		valid bool
	}{
		{name: "a", valid: true},
		{name: "User123", valid: true},
		{name: strings.Repeat("a", 16), valid: true},
		{name: strings.Repeat("a", 20), valid: true},
		{name: ""},
		{name: strings.Repeat("a", 21)},
		{name: "user name"},
		{name: "user_name"},
		{name: "café"},
		{name: "user\rname"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := &room{}
			existing := newQueuedClient(t, "existing")
			if err := r.add(99, existing.client); err != nil {
				t.Fatalf("add existing client: %v", err)
			}
			existing.Reset()
			conn, reader := chatClient(t, chat(r))
			writeChatLine(t, conn, tt.name+"\n")
			if tt.valid {
				readChatLine(t, reader, "* The room contains: existing\n")
				return
			}
			if line, err := reader.ReadString('\n'); err != io.EOF {
				t.Fatalf("invalid name: got %q, %v; want EOF", line, err)
			}
			if !hasClient(r, 99) {
				t.Error("existing client was removed")
			}
			assertClientOutput(t, "existing", existing, "")
		})
	}
}

func chatClient(t *testing.T, handle func(net.Conn)) (net.Conn, *bufio.Reader) {
	t.Helper()
	client, server := net.Pipe()
	if err := client.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		handle(server)
	}()
	t.Cleanup(func() {
		client.Close()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			server.Close()
			t.Error("chat handler did not return")
		}
	})
	reader := bufio.NewReader(client)
	readChatLine(t, reader, "Welcome to budgetchat! What shall I call you?\n")
	return client, reader
}

func writeChatLine(t *testing.T, conn net.Conn, line string) {
	t.Helper()
	if _, err := io.WriteString(conn, line); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func readChatLine(t *testing.T, reader *bufio.Reader, want string) {
	t.Helper()
	got, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestChatPipelinedNameAndMessage(t *testing.T) {
	handle := chat(&room{})
	bob, bobReader := chatClient(t, handle)
	writeChatLine(t, bob, "bob\n")
	readChatLine(t, bobReader, "* The room contains: \n")

	alice, aliceReader := chatClient(t, handle)
	writeChatLine(t, alice, "alice\n  hello  \n")
	readChatLine(t, aliceReader, "* The room contains: bob\n")
	readChatLine(t, bobReader, "* alice has entered the room\n")
	readChatLine(t, bobReader, "[alice]   hello  \n")
}

func TestChatSlowClientDoesNotBlockRoom(t *testing.T) {
	handle := chat(&room{})
	alice, aliceReader := chatClient(t, handle)
	writeChatLine(t, alice, "alice\n")
	readChatLine(t, aliceReader, "* The room contains: \n")

	bob, _ := chatClient(t, handle)
	writeChatLine(t, bob, "bob\n")
	readChatLine(t, aliceReader, "* bob has entered the room\n")
	for range outgoingQueueSize + 2 {
		writeChatLine(t, alice, "hello\n")
	}
	readChatLine(t, aliceReader, "* bob has left the room\n")

	carol, carolReader := chatClient(t, handle)
	writeChatLine(t, carol, "carol\n")
	readChatLine(t, carolReader, "* The room contains: alice\n")
	readChatLine(t, aliceReader, "* carol has entered the room\n")
	writeChatLine(t, alice, "still working\n")
	readChatLine(t, carolReader, "[alice] still working\n")
}
