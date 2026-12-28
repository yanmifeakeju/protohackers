package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"regexp"
	"syscall"
	"time"

	"protohackers.akeju.me/internal/config"
	"protohackers.akeju.me/internal/server"
)

func main() {
	listener, err := net.Listen("tcp", config.Port())
	if err != nil {
		slog.Error("listener", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	bogAddress := []byte("7YWHMfk9JZe0LM0g1ZauHuiSxhI")
	err = server.Serve(ctx, listener, func(c net.Conn) {
		log := slog.With("remote_addr", c.RemoteAddr().String())
		log.Info("Accepted")
		if err := bogusCoinProxy("chat.protohackers.com:16963", c, bogAddress); err != nil {
			log.Error("bogusCoin", "err", err)
		}
		log.Info("Disconnected")
	})
}

func bogusCoinProxy(upstreamAddr string, client net.Conn, bogAddress []byte) error {
	defer client.Close()

	upstream, err := net.DialTimeout("tcp", upstreamAddr, 5*time.Second)
	if err != nil {
		return err
	}

	defer upstream.Close()

	done := make(chan error, 2)
	forward := func(dst, src net.Conn) {
		err := relay(dst, src, bogAddress)
		done <- err
	}

	go forward(upstream, client)
	go forward(client, upstream)

	err = <-done
	upstream.Close()
	client.Close()
	<-done

	return err
}

func relay(dst io.Writer, src io.Reader, bogusAddress []byte) error {
	reader := bufio.NewReader(src)

	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}

			return err
		}

		line = rewriteLine(bytes.TrimSuffix(line, []byte{'\n'}), bogusAddress)
		line = append(line, '\n')
		if _, err := dst.Write(line); err != nil {
			return err
		}
	}
}

var bogusCoinRe = regexp.MustCompile(`^7[a-zA-Z0-9]{25,34}$`)

func rewriteLine(line []byte, address []byte) []byte {
	fields := bytes.Split(line, []byte{' '})
	for i, field := range fields {
		if bogusCoinRe.Match(field) {
			fields[i] = address
		}
	}

	return bytes.Join(fields, []byte{' '})
}
