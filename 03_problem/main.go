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
		log := slog.With("remote_addr", conn.RemoteAddr().String())
		log.Info("Accepted")

		sc, name, ok := handshake(conn, log)
		if !ok {
			_ = conn.Close()
			log.Info("Disconnected")
			return
		}

		session(r, nextID.Add(1), name, conn, sc, log.With("name", name))
	}
}

// Returns the scanner because it may have buffered bytes past the name.
func handshake(conn net.Conn, log *slog.Logger) (*bufio.Scanner, string, bool) {
	if _, err := io.WriteString(conn, "Welcome to budgetchat! What shall I call you?\n"); err != nil {
		log.Debug("write welcome", "err", err)
		return nil, "", false
	}

	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 1024), 4096)

	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			log.Debug("read name", "err", err)
		}
		return nil, "", false
	}

	name := sc.Text()
	if !validName(name) {
		log.Debug("invalid name", "name", name)
		return nil, "", false
	}

	return sc, name, true
}

func session(r *room, id uint64, name string, conn net.Conn, sc *bufio.Scanner, log *slog.Logger) {
	c := newClient(name, conn)
	defer func() {
		c.close()
		if err := <-c.exited; err != nil &&
			!errors.Is(err, net.ErrClosed) && !errors.Is(err, io.ErrClosedPipe) {
			log.Debug("write", "err", err)
		}
		r.remove(id)
		log.Info("Disconnected")
	}()

	if err := r.add(id, c); err != nil {
		log.Debug("room.add", "err", err)
		return
	}

	for sc.Scan() {
		if err := r.send(id, sc.Text()); err != nil {
			log.Error("room.send", "err", err)
			return
		}
	}

	if err := sc.Err(); err != nil {
		log.Debug("read", "err", err)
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
