// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package pureplay

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // The WebSocket protocol asks for it.
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

// A minimal WebSocket client (RFC 6455): just what Pureplay's Accessory API needs.
const (
	wsText, wsBinary, wsClose, wsPing, wsPong = 1, 2, 8, 9, 10

	wsMaxMessage = 16 << 20
	wsTimeout    = 5 * time.Second
)

type wsConn struct {
	conn net.Conn
	r    *bufio.Reader
	mu   sync.Mutex // guards writes
}

// closeError is a close frame from the other side.
type closeError struct{ Code int }

func (e closeError) Error() string { return fmt.Sprintf("connection closed with code %d", e.Code) }

// wsAccept is how a server proves that it understood the key.
func wsAccept(key string) string {
	//nolint:gosec // The WebSocket protocol asks for SHA-1, and it protects nothing here.
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func wsDial(ctx context.Context, addr, protocol string) (*wsConn, error) {
	dialer := net.Dialer{Timeout: wsTimeout}
	conn, err := dialer.DialContext(ctx, "tcp4", addr)
	if err != nil {
		return nil, err
	}
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })() // or the handshake would go on after ctx is done
	raw := make([]byte, 16)
	rand.Read(raw)
	key := base64.StdEncoding.EncodeToString(raw)
	c := &wsConn{conn: conn, r: bufio.NewReader(conn)}
	resp, err := c.handshake(addr, key, protocol)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols || resp.Header.Get("Sec-WebSocket-Accept") != wsAccept(key) {
		_ = conn.Close()
		return nil, fmt.Errorf("not a WebSocket server: %s", resp.Status)
	}
	return c, nil
}

func (c *wsConn) handshake(addr, key, protocol string) (*http.Response, error) {
	if err := c.conn.SetDeadline(time.Now().Add(wsTimeout)); err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(c.conn, "GET / HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Protocol: %s\r\n\r\n",
		addr, key, protocol); err != nil {
		return nil, err
	}
	resp, err := http.ReadResponse(c.r, nil)
	if err != nil {
		return nil, err
	}
	return resp, c.conn.SetDeadline(time.Time{})
}

func (c *wsConn) Close() error { return c.conn.Close() }

// Read returns the next whole message, answering pings on the way.
func (c *wsConn) Read() ([]byte, error) {
	var msg []byte
	for {
		var head [2]byte
		if _, err := io.ReadFull(c.r, head[:]); err != nil {
			return nil, err
		}
		final, op, size := head[0]&0x80 != 0, int(head[0]&0x0f), uint64(head[1]&0x7f)
		if head[1]&0x80 != 0 {
			return nil, errors.New("server sent a masked frame")
		}
		var ext [8]byte
		switch size {
		case 126:
			if _, err := io.ReadFull(c.r, ext[:2]); err != nil {
				return nil, err
			}
			size = uint64(binary.BigEndian.Uint16(ext[:2]))
		case 127:
			if _, err := io.ReadFull(c.r, ext[:]); err != nil {
				return nil, err
			}
			size = binary.BigEndian.Uint64(ext[:])
		}
		if size > wsMaxMessage || uint64(len(msg))+size > wsMaxMessage {
			return nil, errors.New("message is too large")
		}
		body := make([]byte, size)
		if _, err := io.ReadFull(c.r, body); err != nil {
			return nil, err
		}
		switch op {
		case wsPing:
			_ = c.write(wsPong, body) // if this fails, why it was closed may still be there to read
		case wsPong:
		case wsClose:
			code := 1005
			if len(body) >= 2 {
				code = int(binary.BigEndian.Uint16(body))
			}
			_ = c.write(wsClose, body) // it is closing either way
			return nil, closeError{code}
		default:
			msg = append(msg, body...)
			if final {
				return msg, nil
			}
		}
	}
}

func (c *wsConn) Write(msg []byte) error { return c.write(wsText, msg) }

func (c *wsConn) write(op byte, body []byte) error {
	frame := []byte{0x80 | op}
	switch n := len(body); {
	case n < 126:
		frame = append(frame, 0x80|byte(n))
	case n < 1<<16:
		frame = binary.BigEndian.AppendUint16(append(frame, 0x80|126), uint16(n))
	default:
		frame = binary.BigEndian.AppendUint64(append(frame, 0x80|127), uint64(n))
	}
	mask := make([]byte, 4)
	rand.Read(mask)
	frame = append(frame, mask...)
	for i, b := range body {
		frame = append(frame, b^mask[i%4])
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.conn.SetWriteDeadline(time.Now().Add(wsTimeout)); err != nil {
		return err
	}
	_, err := c.conn.Write(frame)
	return err
}
