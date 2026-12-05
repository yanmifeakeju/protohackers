package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
)

var errClientNotFound = errors.New("client not found")

type client struct {
	name string
	w    io.Writer
}

type room struct {
	mu      sync.Mutex
	clients map[uint64]client
}

func (r *room) exists(clientID uint64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	_, ok := r.clients[clientID]
	return ok
}

func (r *room) add(clientID uint64, name string, w io.Writer) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.clients == nil {
		r.clients = make(map[uint64]client)
	}

	names := make([]string, 0, len(r.clients))

	for _, c := range r.clients {
		names = append(names, c.name)
	}

	slices.Sort(names)
	msg := fmt.Sprintf("* The room contains: %s\n", strings.Join(names, ", "))
	if _, err := io.WriteString(w, msg); err != nil {
		return err
	}

	joinMsg := fmt.Sprintf("* %s has entered the room\n", name)
	for _, c := range r.clients {
		io.WriteString(c.w, joinMsg)
	}

	r.clients[clientID] = client{name: name, w: w}
	return nil
}

func (r *room) send(clientID uint64, message string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	c, ok := r.clients[clientID]
	if !ok {
		return errClientNotFound
	}

	msg := fmt.Sprintf("[%s] %s\n", c.name, strings.TrimRight(message, " \t\r\n"))
	for id, other := range r.clients {
		if id != clientID {
			io.WriteString(other.w, msg)
		}
	}

	return nil
}

func (r *room) remove(clientID uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	c, ok := r.clients[clientID]
	if !ok {
		return
	}

	delete(r.clients, clientID)

	msg := fmt.Sprintf("* %s has left the room\n", c.name)
	for _, other := range r.clients {
		io.WriteString(other.w, msg)
	}
}
