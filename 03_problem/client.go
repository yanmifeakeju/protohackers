package main

import (
	"errors"
	"io"
	"net"
	"sync"
)

var errClientClosed = errors.New("client is closed")

const outgoingQueueSize = 64

type client struct {
	name   string
	conn   net.Conn
	out    chan string
	done   chan struct{}
	exited chan error
	once   sync.Once
}

func newClient(name string, conn net.Conn) *client {
	c := &client{
		name:   name,
		conn:   conn,
		out:    make(chan string, outgoingQueueSize),
		done:   make(chan struct{}),
		exited: make(chan error, 1),
	}
	go c.writeLoop()

	return c
}

func (c *client) close() {
	c.once.Do(func() {
		close(c.done)
		_ = c.conn.Close()
	})
}

func (c *client) enqueue(message string) bool {
	select {
	case <-c.done:
		return false
	default:
	}

	select {
	case <-c.done:
		return false
	case c.out <- message:
		return true
	default:
		c.close()
		return false
	}
}

func (c *client) writeLoop() {
	var writeErr error
	defer func() {
		c.exited <- writeErr
		close(c.exited)
	}()
	defer c.close()

	for {
		select {
		case <-c.done:
			return
		case message := <-c.out:
			if _, err := io.WriteString(c.conn, message); err != nil {
				writeErr = err
				return
			}
		}
	}
}
