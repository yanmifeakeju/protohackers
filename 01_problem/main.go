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
	"syscall"

	"protohackers.akeju.me/internal/config"
	"protohackers.akeju.me/internal/server"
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
	defer conn.Close()

	remoteAddr := conn.RemoteAddr().String()
	slog.Info("Accepted", "remote_addr", remoteAddr)

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 1024), 1024*1024)

	enc := jsontext.NewEncoder(conn)

	for scanner.Scan() {
		res, err := process(scanner.Bytes())
		if err != nil {
			slog.Debug("process", "err", err)
			if _, err := io.WriteString(conn, "malformed\n"); err != nil {
				slog.Info("write malformed", "err", err)
			}

			return
		}

		if err := json.MarshalEncode(enc, res); err != nil {
			slog.Info("write response", "err", err)
			return
		}
	}

	if scanner.Err() != nil {
		slog.Info("scanner", "err", scanner.Err())
	}
}

const method = "isPrime"

var errMalformed = errors.New("malformed request")

func process(line []byte) (response, error) {
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		return response{}, err
	}

	if req.Method == nil || *req.Method != method || req.Number.Kind() != '0' {
		return response{}, errMalformed
	}

	var n big.Rat
	if err := n.UnmarshalText(req.Number); err != nil {
		return response{}, err
	}

	prime := n.IsInt() && n.Num().ProbablyPrime(20)

	return response{Method: method, Prime: prime}, nil
}
