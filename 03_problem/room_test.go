package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestRoom(t *testing.T) {
	t.Run("client exists only while in the room", func(t *testing.T) {
		r := &room{}
		if r.exists(1) {
			t.Error("client exists in an empty room")
		}

		var output strings.Builder
		if err := r.add(1, "user1", &output); err != nil {
			t.Fatalf("add user1: %v", err)
		}
		if !r.exists(1) {
			t.Error("added client does not exist")
		}
		if r.exists(99) {
			t.Error("unknown client exists")
		}

		r.remove(1)
		if r.exists(1) {
			t.Error("removed client still exists")
		}
	})

	t.Run("user joins a room", func(t *testing.T) {
		_, clients := newTestRoom(t, "user1", "user2", "user3")

		assertClientOutput(t, "user1", clients[0],
			"* The room contains: \n"+
				"* user2 has entered the room\n"+
				"* user3 has entered the room\n")
		assertClientOutput(t, "user2", clients[1],
			"* The room contains: user1\n"+
				"* user3 has entered the room\n")
		assertClientOutput(t, "user3", clients[2],
			"* The room contains: user1, user2\n")
	})

	t.Run("failed add does not add or announce the client", func(t *testing.T) {
		r, clients := newTestRoom(t, "user1", "user2")
		for _, c := range clients {
			c.Reset()
		}

		writeErr := errors.New("write failed")
		if err := r.add(3, "user3", failingWriter{err: writeErr}); !errors.Is(err, writeErr) {
			t.Errorf("add user3: got error %v, want %v", err, writeErr)
		}
		if r.exists(3) {
			t.Error("client exists after failed add")
		}

		assertClientOutput(t, "user1", clients[0], "")
		assertClientOutput(t, "user2", clients[1], "")
		if err := r.send(3, "hello"); !errors.Is(err, errClientNotFound) {
			t.Errorf("send from failed add: got error %v, want %v", err, errClientNotFound)
		}
		assertClientOutput(t, "user1", clients[0], "")
		assertClientOutput(t, "user2", clients[1], "")

		var newcomer strings.Builder
		if err := r.add(4, "user4", &newcomer); err != nil {
			t.Fatalf("add user4: %v", err)
		}
		assertClientOutput(t, "user4", &newcomer, "* The room contains: user1, user2\n")
	})

	t.Run("user sends message to a room", func(t *testing.T) {
		r, clients := newTestRoom(t, "user1", "user2", "user3")
		for _, c := range clients {
			c.Reset()
		}

		for clientID := uint64(1); clientID <= 3; clientID++ {
			if err := r.send(clientID, fmt.Sprintf("hello from user%d", clientID)); err != nil {
				t.Fatalf("send from user%d: %v", clientID, err)
			}
		}

		assertClientOutput(t, "user1", clients[0],
			"[user2] hello from user2\n[user3] hello from user3\n")
		assertClientOutput(t, "user2", clients[1],
			"[user1] hello from user1\n[user3] hello from user3\n")
		assertClientOutput(t, "user3", clients[2],
			"[user1] hello from user1\n[user2] hello from user2\n")
	})

	t.Run("user leaves a room", func(t *testing.T) {
		r, clients := newTestRoom(t, "user1", "user2", "user3")
		for _, c := range clients {
			c.Reset()
		}

		r.remove(2)

		assertClientOutput(t, "user1", clients[0], "* user2 has left the room\n")
		assertClientOutput(t, "user2", clients[1], "")
		assertClientOutput(t, "user3", clients[2], "* user2 has left the room\n")

		if err := r.send(1, "still here"); err != nil {
			t.Fatalf("send from user1: %v", err)
		}

		assertClientOutput(t, "user1", clients[0], "* user2 has left the room\n")
		assertClientOutput(t, "user2", clients[1], "")
		assertClientOutput(t, "user3", clients[2],
			"* user2 has left the room\n[user1] still here\n")

		if err := r.send(2, "already left"); !errors.Is(err, errClientNotFound) {
			t.Errorf("send from departed user: got error %v, want %v", err, errClientNotFound)
		}
	})

	t.Run("new user does not see departed users", func(t *testing.T) {
		r, _ := newTestRoom(t, "user1", "user2")
		r.remove(1)

		var newcomer strings.Builder
		if err := r.add(3, "user3", &newcomer); err != nil {
			t.Fatalf("add user3: %v", err)
		}
		assertClientOutput(t, "user3", &newcomer, "* The room contains: user2\n")
	})

	t.Run("unknown user cannot send messages", func(t *testing.T) {
		r, clients := newTestRoom(t, "user1")
		clients[0].Reset()

		if err := r.send(99, "hello"); !errors.Is(err, errClientNotFound) {
			t.Errorf("send from unknown user: got error %v, want %v", err, errClientNotFound)
		}
		assertClientOutput(t, "user1", clients[0], "")
	})

	t.Run("leaving twice does not repeat the notification", func(t *testing.T) {
		r, clients := newTestRoom(t, "user1", "user2")
		for _, c := range clients {
			c.Reset()
		}

		r.remove(2)
		r.remove(2)

		assertClientOutput(t, "user1", clients[0], "* user2 has left the room\n")
		assertClientOutput(t, "user2", clients[1], "")
	})
}

// newTestRoom assigns IDs starting at 1 and preserves each client's join messages.
func newTestRoom(t *testing.T, names ...string) (*room, []*strings.Builder) {
	t.Helper()

	r := &room{}
	clients := make([]*strings.Builder, len(names))
	for i, name := range names {
		clients[i] = new(strings.Builder)
		if err := r.add(uint64(i+1), name, clients[i]); err != nil {
			t.Fatalf("add %s: %v", name, err)
		}
	}
	return r, clients
}

type failingWriter struct {
	err error
}

func (w failingWriter) Write([]byte) (int, error) {
	return 0, w.err
}

func assertClientOutput(t *testing.T, name string, client *strings.Builder, want string) {
	t.Helper()

	if got := client.String(); got != want {
		t.Errorf("%s: got %q, want %q", name, got, want)
	}
}
