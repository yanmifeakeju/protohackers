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
	slog.Info("Listening", "address", listener.Addr().String())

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

	remoteAddr := conn.RemoteAddr().String()
	slog.Info("Accepted", "remote_addr", remoteAddr)

	n, err := io.Copy(conn, conn)
	if err != nil {
		slog.Error("copy", "remote_addr", remoteAddr, "err", err)
		return
	}

	slog.Info("Closed", "remote_addr", remoteAddr, "bytes", n)
}
