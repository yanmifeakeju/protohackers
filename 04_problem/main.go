package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"protohackers.akeju.me/internal/config"
)

func main() {
	conn, err := net.ListenPacket("udp", config.Port())
	if err != nil {
		slog.Error("listening", "err", err)
		os.Exit(1)
	}

	slog.Info("Listening", "address", conn.LocalAddr().String())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	stopClose := context.AfterFunc(ctx, func() {
		conn.Close()
	})
	defer stopClose()

	var s store
	if err := handle(conn, &s); err != nil {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}

func handle(conn net.PacketConn, s *store) error {
	defer conn.Close()

	const maxPacketBytes = 1000
	buf := make([]byte, maxPacketBytes)

	for {
		n, addr, err := conn.ReadFrom(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		slog.Debug("received", "remote_addr", addr, "bytes", n)

		resp, reply := s.process(buf[:n])
		if !reply {
			continue
		}

		if _, err := conn.WriteTo(resp, addr); err != nil {
			slog.Error("write", "addr", addr, "err", err)
		}
	}
}
