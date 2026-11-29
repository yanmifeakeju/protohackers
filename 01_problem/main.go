package main

import (
	"bufio"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

type request struct {
	Method *string        `json:"method"`
	Number jsontext.Value `json:"number"`
}

type response struct {
	Method string `json:"method"`
	Prime  bool   `json:"prime"`
}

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
	defer wg.Wait() // wait for all in-fligh connection before server returns

	done := make(chan struct{})
	defer close(done)

	go func() {
		select {
		case <-ctx.Done():
			listener.Close()
		case <-done:
		}
	}()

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
			h(conn)
		})
	}
}

func handle(conn net.Conn) {
	defer conn.Close()

	remoteAddr := conn.RemoteAddr().String()
	slog.Info("Accepted", "remote_addr", remoteAddr)

	process(conn, conn)
}

func process(in io.Reader, out io.Writer) {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 1024), 1024*1024)

	enc := jsontext.NewEncoder(out)

	for scanner.Scan() {
		var req request
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			slog.Error("unmarshal", "err", err)
			io.WriteString(out, "malformed\n")
			return
		}

		if req.Method == nil || *req.Method != "isPrime" || req.Number.Kind() != '0' {
			slog.Error("malformed", "method", req.Method, "number", req.Number.String())
			io.WriteString(out, "malformed\n")
			return
		}

		result := isPrime(req.Number)
		if err := json.MarshalEncode(enc, result); err != nil {
			slog.Error("marshal", "err", err)
			return
		}
	}

	if scanner.Err() != nil {
		slog.Info("scanner", "err", scanner.Err())
	}
}

const method = "isPrime"

func isPrime(raw jsontext.Value) response {
	var n big.Int
	if err := n.UnmarshalText(raw); err != nil {
		return response{Method: method, Prime: false}
	}

	return response{Method: method, Prime: n.ProbablyPrime(20)}
}
