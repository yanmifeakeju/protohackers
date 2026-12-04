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
	"sync"
	"syscall"
	"time"
)

func main() {
	port := os.Getenv("PROTOHACKER_PORT")

	if port == "" {
		port = ":9000"
	}

	listener, err := net.Listen("tcp", port)
	if err != nil {
		slog.Error("listening", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := server(ctx, listener, handle); err != nil {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}

func server(ctx context.Context, listener net.Listener, h func(net.Conn)) error {
	defer listener.Close()
	slog.Info("Listening", "address", listener.Addr().String())

	var wg sync.WaitGroup
	defer wg.Wait()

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

func handle(conn net.Conn) {

	remoteAddr := conn.RemoteAddr().String()
	slog.Info("Accepted", "remote_addr", remoteAddr)

	defer func() {
		conn.Close()
		slog.Info("Disconneted", "remote_addr", remoteAddr)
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
	op := data[0]

	v1 := int32(binary.BigEndian.Uint32(data[1:5]))
	v2 := int32(binary.BigEndian.Uint32(data[5:9]))

	return op, v1, v2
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
