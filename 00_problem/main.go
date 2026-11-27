package main

import (
	"io"
	"log/slog"
	"net"
	"os"
)

func main() {
	port := ":9000"
	listener, err := net.Listen("tcp", port)
	if err != nil {
		slog.Error("Error listening", "err", err)
		os.Exit(1)
	}

	defer listener.Close()
	slog.Info("Listening", "port", port)

	for {

		conn, err := listener.Accept()
		if err != nil {
			slog.Error("Error accepting conn", "err", err)
			continue
		}

		go handle(conn)
	}
}

func handle(conn net.Conn) {
	defer conn.Close()

	if _, err := io.Copy(conn, conn); err != nil {
		slog.Error("copy", "err", err)
	}
}
