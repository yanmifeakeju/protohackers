package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"

	"protohackers.akeju.me/internal/config"
	"protohackers.akeju.me/internal/server"
)

func main() {
	listener, err := net.Listen("tcp", config.Port())
	if err != nil {
		slog.Error("listening", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	r := room{}

	handle := chat(&r)
	if err := server.Serve(ctx, listener, handle); err != nil {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}

func chat(r *room) func(net.Conn) {
	var nextID atomic.Uint64

	return func(conn net.Conn) {
		var c *client
		var clientID uint64
		remoteAddr := conn.RemoteAddr().String()

		defer func() {
			if c == nil {
				_ = conn.Close()
				return
			}
			c.Close()

			if err := <-c.exited; err != nil &&
				!errors.Is(err, net.ErrClosed) && !errors.Is(err, io.ErrClosedPipe) {
				slog.Debug("write", "remote_addr", remoteAddr, "err", err)
			}

			r.remove(clientID)
		}()

		slog.Info("Accepted", "remote_addr", remoteAddr)

		if _, err := io.WriteString(conn, "Welcome to budgetchat! What shall I call you?\n"); err != nil {
			slog.Debug("write welcome", "err", err)
			return
		}

		sc := bufio.NewScanner(conn)
		sc.Buffer(make([]byte, 0, 1024), 4096)

		if !sc.Scan() {
			if err := sc.Err(); err != nil {
				slog.Debug("read name", "remote_addr", remoteAddr, "err", err)
			}
			return
		}

		name := sc.Text()
		if !validName(name) {
			return
		}

		clientID = nextID.Add(1)
		c = newClient(name, conn)

		if err := r.add(clientID, c); err != nil {
			slog.Debug("room.add", "err", err)
			return
		}

		for sc.Scan() {
			if err := r.send(clientID, sc.Text()); err != nil {
				slog.Error("room.send", "err", err)
				return
			}
		}

		if err := sc.Err(); err != nil {
			slog.Debug("read", "remote_addr", remoteAddr, "err", err)
		}
	}
}

func validName(name string) bool {
	if len(name) == 0 || len(name) > 20 {
		return false
	}

	for i := range len(name) {
		c := name[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}

	return true
}
