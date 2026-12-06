package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

var errClientNotFound = errors.New("client not found")

type room struct {
	mu      sync.Mutex
	clients map[uint64]*client
}

func (r *room) add(clientID uint64, newcomer *client) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.clients == nil {
		r.clients = make(map[uint64]*client)
	}

	names := make([]string, 0, len(r.clients))
	for _, c := range r.clients {
		names = append(names, c.name)
	}
	slices.Sort(names)

	if !newcomer.enqueue(fmt.Sprintf("* The room contains: %s\n", strings.Join(names, ", "))) {
		return errClientClosed
	}

	line := fmt.Sprintf("* %s has entered the room\n", newcomer.name)
	for _, c := range r.clients {
		c.enqueue(line)
	}

	r.clients[clientID] = newcomer
	return nil
}

func (r *room) send(clientID uint64, message string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	sender, ok := r.clients[clientID]
	if !ok {
		return errClientNotFound
	}

	line := fmt.Sprintf("[%s] %s\n", sender.name, message)
	for id, recipient := range r.clients {
		if id != clientID {
			recipient.enqueue(line)
		}
	}

	return nil
}

func (r *room) remove(clientID uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()

	departed, ok := r.clients[clientID]
	if !ok {
		return
	}

	delete(r.clients, clientID)

	line := fmt.Sprintf("* %s has left the room\n", departed.name)
	for _, recipient := range r.clients {
		recipient.enqueue(line)
	}
}
