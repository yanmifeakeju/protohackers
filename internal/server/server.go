package server

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"time"
)

// Serve accepts connections and runs each handler in its own goroutine.
// It owns the listener; handlers are responsible for closing their connections.
// Canceling ctx closes the listener and sets a five-second deadline on active
// connections. Serve waits for all handlers to return before returning.
// A closed listener is treated as a normal shutdown.
func Serve(ctx context.Context, listener net.Listener, h func(net.Conn)) error {
	defer listener.Close()
	slog.Info("Listening", "address", listener.Addr().String())

	var wg sync.WaitGroup
	defer wg.Wait() // wait for all in-flight connections before server returns

	stop := context.AfterFunc(ctx, func() {
		listener.Close()
	})
	defer stop()

	for {
		conn, err := listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			slog.Error("accept", "err", err)
			continue
		}

		wg.Go(func() {
			stop := context.AfterFunc(ctx, func() {
				if err := conn.SetDeadline(
					time.Now().Add(5 * time.Second),
				); err != nil {
					conn.Close()
				}
			})

			defer stop()

			h(conn)
		})
	}
}
