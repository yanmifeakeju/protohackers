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
	"strings"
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
		defer conn.Close()
		remoteAddr := conn.RemoteAddr().String()
		slog.Info("Accepted", "remote_addr", remoteAddr)

		if _, err := io.WriteString(conn, "Welcome to budgetchat! What shall I call you?\n"); err != nil {
			slog.Debug("write welcome", "err", err)
			return
		}

		reader := bufio.NewReader(conn)

		name, err := reader.ReadString('\n')
		if err != nil {
			if !errors.Is(err, io.EOF) {
				slog.Debug("read name", "err", err)
			}
			return
		}

		name = strings.TrimSuffix(name, "\n")
		name = strings.TrimSuffix(name, "\r")
		if !validName(name) {
			return
		}

		clientID := nextID.Add(1)
		if err := r.add(clientID, name, conn); err != nil {
			slog.Debug("room.add", "err", err)
			return
		}
		defer r.remove(clientID)

		for {
			msg, err := reader.ReadString('\n')
			if err != nil {
				if !errors.Is(err, io.EOF) {
					slog.Debug("read message", "err", err)
				}
				return
			}

			if err := r.send(clientID, msg); err != nil {
				slog.Error("room.send", "err", err)
				return
			}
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
