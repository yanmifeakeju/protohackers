package main

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
)

func TestRoom(t *testing.T) {
	t.Run("client exists only while in the room", func(t *testing.T) {
		r := &room{}
		if hasClient(r, 1) {
			t.Error("client exists in an empty room")
		}

		output := newQueuedClient(t, "user1")
		if err := r.add(1, output.client); err != nil {
			t.Fatalf("add user1: %v", err)
		}
		if !hasClient(r, 1) {
			t.Error("added client does not exist")
		}
		if hasClient(r, 99) {
			t.Error("unknown client exists")
		}

		r.remove(1)
		if hasClient(r, 1) {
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

		closed := newQueuedClient(t, "user3")
		closed.close()
		if err := r.add(3, closed.client); !errors.Is(err, errClientClosed) {
			t.Errorf("add closed client: got %v, want %v", err, errClientClosed)
		}
		if hasClient(r, 3) {
			t.Error("client exists after failed add")
		}

		assertClientOutput(t, "user1", clients[0], "")
		assertClientOutput(t, "user2", clients[1], "")
		if err := r.send(3, "hello"); !errors.Is(err, errClientNotFound) {
			t.Errorf("send from failed add: got error %v, want %v", err, errClientNotFound)
		}
		assertClientOutput(t, "user1", clients[0], "")
		assertClientOutput(t, "user2", clients[1], "")

		newcomer := newQueuedClient(t, "user4")
		if err := r.add(4, newcomer.client); err != nil {
			t.Fatalf("add user4: %v", err)
		}
		assertClientOutput(t, "user4", newcomer, "* The room contains: user1, user2\n")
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

		newcomer := newQueuedClient(t, "user3")
		if err := r.add(3, newcomer.client); err != nil {
			t.Fatalf("add user3: %v", err)
		}
		assertClientOutput(t, "user3", newcomer, "* The room contains: user2\n")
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

func hasClient(r *room, clientID uint64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.clients[clientID]
	return ok
}

func newTestRoom(t *testing.T, names ...string) (*room, []*queuedClient) {
	t.Helper()

	r := &room{}
	clients := make([]*queuedClient, len(names))
	for i, name := range names {
		clients[i] = newQueuedClient(t, name)
		if err := r.add(uint64(i+1), clients[i].client); err != nil {
			t.Fatalf("add %s: %v", name, err)
		}
	}
	return r, clients
}

type queuedClient struct {
	*client
	transcript strings.Builder
}

func newQueuedClient(t *testing.T, name string) *queuedClient {
	t.Helper()
	conn, peer := net.Pipe()
	c := &client{
		name: name,
		conn: conn,
		out:  make(chan string, outgoingQueueSize),
		done: make(chan struct{}),
	}
	t.Cleanup(func() { c.close(); peer.Close() })
	return &queuedClient{client: c}
}

func (c *queuedClient) String() string {
	for {
		select {
		case line := <-c.out:
			c.transcript.WriteString(line)
		default:
			return c.transcript.String()
		}
	}
}

func (c *queuedClient) Reset() {
	_ = c.String()
	c.transcript.Reset()
}

func assertClientOutput(t *testing.T, name string, client *queuedClient, want string) {
	t.Helper()

	if got := client.String(); got != want {
		t.Errorf("%s: got %q, want %q", name, got, want)
	}
}
