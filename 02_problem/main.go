package main

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"slices"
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
	log := slog.With("remote_addr", conn.RemoteAddr().String())
	log.Info("Accepted")

	defer func() {
		conn.Close()
		log.Info("Disconnected")
	}()

	var data [9]byte
	var out [4]byte

	var st store

	for {
		_, err := io.ReadFull(conn, data[:])
		if err != nil {
			if !errors.Is(err, io.EOF) {
				log.Debug("read", "err", err)
			}
			return
		}

		op, v1, v2 := decode(data)

		switch op {
		case 'I':
			st.insert(v1, v2)
		case 'Q':
			binary.BigEndian.PutUint32(out[:], uint32(st.query(v1, v2)))
			if _, err := conn.Write(out[:]); err != nil {
				log.Debug("write", "err", err)
				return
			}
		}
	}
}

func decode(data [9]byte) (byte, int32, int32) {
	return data[0], int32(binary.BigEndian.Uint32(data[1:5])), int32(binary.BigEndian.Uint32(data[5:9]))
}

// store keeps prices sorted by timestamp.
type store struct {
	entries []entry
}

type entry struct {
	timestamp, price int32
}

func (st *store) search(timestamp int32) (int, bool) {
	return slices.BinarySearchFunc(st.entries, timestamp, func(e entry, ts int32) int {
		return cmp.Compare(e.timestamp, ts)
	})
}

func (st *store) insert(timestamp, price int32) {
	i, found := st.search(timestamp)
	if found {
		st.entries[i].price = price
		return
	}
	st.entries = slices.Insert(st.entries, i, entry{timestamp, price})
}

func (st *store) query(minTime, maxTime int32) int32 {
	if minTime > maxTime {
		return 0
	}

	lo, _ := st.search(minTime)
	hi, found := st.search(maxTime)
	if found {
		hi++
	}
	if lo == hi {
		return 0
	}

	var sum int64
	for _, e := range st.entries[lo:hi] {
		sum += int64(e.price)
	}
	return int32(sum / int64(hi-lo))
}
