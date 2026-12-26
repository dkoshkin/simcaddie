// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package pureplay

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// serve gives a connection on which the server has already sent these bytes.
func serve(t *testing.T, sent []byte) *wsConn {
	t.Helper()
	here, there := net.Pipe()
	t.Cleanup(func() { _ = here.Close(); _ = there.Close() })
	go func() { _, _ = there.Write(sent) }()
	go func() { _, _ = io.Copy(io.Discard, there) }() // what the client answers
	return &wsConn{conn: here, r: bufio.NewReader(here)}
}

func TestRead(t *testing.T) {
	medium, large := strings.Repeat("m", 300), strings.Repeat("l", 70_000)
	c := serve(t, bytes.Join([][]byte{
		{0x81, 2, 'h', 'i'},
		{0x01, 1, 'a', 0x89, 1, 'p', 0x80, 1, 'b'}, // in two parts, with a ping between them
		append([]byte{0x82, 126, 0x01, 0x2c}, medium...),
		append([]byte{0x82, 127, 0, 0, 0, 0, 0, 0x01, 0x11, 0x70}, large...),
		{0x88, 2, 0x11, 0x31},
	}, nil))
	for _, want := range []string{"hi", "ab", medium, large} {
		if got, err := c.Read(); err != nil || string(got) != want {
			t.Fatalf("got %d bytes, want %d: %v", len(got), len(want), err)
		}
	}
	var closed closeError
	if _, err := c.Read(); !errors.As(err, &closed) || closed.Code != 4401 {
		t.Errorf("got %v, want close code 4401", err)
	}
}

func TestReadBadFrames(t *testing.T) {
	for name, sent := range map[string][]byte{
		"masked":    {0x81, 0x80, 0, 0, 0, 0},
		"too large": {0x82, 127, 0, 0, 0, 1, 0, 0, 0, 0},
	} {
		if _, err := serve(t, sent).Read(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDialSomethingElse(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	if _, err := wsDial(t.Context(), strings.TrimPrefix(server.URL, "http://"), "binary"); err == nil {
		t.Error("connected to an ordinary web server")
	}
}

// halfClosed is a connection the other side has closed after sending something.
type halfClosed struct {
	net.Conn
	sent *bytes.Reader
}

func (c halfClosed) Read(b []byte) (int, error)       { return c.sent.Read(b) }
func (c halfClosed) Write([]byte) (int, error)        { return 0, net.ErrClosed }
func (c halfClosed) SetWriteDeadline(time.Time) error { return nil }

// TestCloseBehindAPing matters because the close code says whether to stop asking the player.
func TestCloseBehindAPing(t *testing.T) {
	sent := bytes.NewReader([]byte{0x80 | wsPing, 0, 0x80 | wsClose, 2, 4403 >> 8, 4403 & 0xff})
	conn := halfClosed{sent: sent}
	c := &wsConn{conn: conn, r: bufio.NewReader(conn)}
	_, err := c.Read()
	if closed, ok := errors.AsType[closeError](err); !ok || closed.Code != 4403 {
		t.Errorf("got %v, want close code 4403", err)
	}
}
