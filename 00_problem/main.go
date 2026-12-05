package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"protohackers.akeju.me/internal/config"
	"protohackers.akeju.me/internal/server"
)

func main() {
	listener, err := net.Listen("tcp", config.Port())
	if err != nil {
		slog.Error("Error listening", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := server.Serve(ctx, listener, handle); err != nil {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}

func handle(conn net.Conn) {
	defer conn.Close()

	remoteAddr := conn.RemoteAddr().String()
	slog.Info("Accepted", "remote_addr", remoteAddr)

	n, err := io.Copy(conn, conn)
	if err != nil {
		slog.Error("copy", "remote_addr", remoteAddr, "err", err)
		return
	}

	slog.Info("Closed", "remote_addr", remoteAddr, "bytes", n)
}
