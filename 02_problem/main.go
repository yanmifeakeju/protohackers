package main

import (
	"context"
	"encoding/binary"
	"errors"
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
		slog.Error("listening", "err", err)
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
	remoteAddr := conn.RemoteAddr().String()
	slog.Info("Accepted", "remote_addr", remoteAddr)

	defer func() {
		conn.Close()
		slog.Info("Disconnected", "remote_addr", remoteAddr)
	}()

	var data [9]byte
	var out [4]byte

	st := &store{entries: map[int32]int32{}}

	for {
		_, err := io.ReadFull(conn, data[:])
		if err != nil {
			if errors.Is(err, io.EOF) {
				// Peer closed
				return
			}
			slog.Error("read", "err", err)
			return
		}

		op, v1, v2 := decode(data)

		switch op {
		case 'I':
			st.insert(v1, v2)
		case 'Q':
			binary.BigEndian.PutUint32(out[:], uint32(st.query(v1, v2)))
			if _, err := conn.Write(out[:]); err != nil {
				return
			}
		}
	}
}

func decode(data [9]byte) (byte, int32, int32) {
	return data[0], int32(binary.BigEndian.Uint32(data[1:5])), int32(binary.BigEndian.Uint32(data[5:9]))
}

type store struct {
	entries map[int32]int32
}

func (st *store) insert(timestamp, price int32) {
	st.entries[timestamp] = price
}

func (st *store) query(minTime, maxTime int32) int32 {
	var sum int64
	var count int64

	for ts, price := range st.entries {
		if ts >= minTime && ts <= maxTime {
			sum += int64(price)
			count++
		}
	}

	if count == 0 {
		return 0
	}

	return int32(sum / count)
}
