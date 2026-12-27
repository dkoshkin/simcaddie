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

	wsMaxMessage  = 16 << 20
	wsTimeout     = 5 * time.Second
	wsNoCloseCode = 1005 // stands for a close frame without a code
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
		f, err := c.readFrame(wsMaxMessage - uint64(len(msg)))
		if err != nil {
			return nil, err
		}
		switch f.op {
		case wsPing:
			_ = c.write(wsPong, f.body) // if this fails, why it was closed may still be there to read
		case wsPong:
		case wsClose:
			_ = c.write(wsClose, f.body) // it is closing either way
			return nil, closeError{f.closeCode()}
		default:
			msg = append(msg, f.body...)
			if f.isFinal {
				return msg, nil
			}
		}
	}
}

// frame is one part of a message, or a whole one.
type frame struct {
	op      byte
	isFinal bool // the last part of its message
	body    []byte
}

// closeCode is why the other side closed the connection.
func (f *frame) closeCode() int {
	if len(f.body) < 2 {
		return wsNoCloseCode
	}
	return int(binary.BigEndian.Uint16(f.body))
}

// readFrame reads one frame with a body of at most this many bytes.
func (c *wsConn) readFrame(most uint64) (*frame, error) {
	var head [2]byte
	if _, err := io.ReadFull(c.r, head[:]); err != nil {
		return nil, err
	}
	if head[1]&0x80 != 0 {
		return nil, errors.New("server sent a masked frame")
	}
	size, err := c.readSize(head[1])
	if err != nil {
		return nil, err
	}
	if size > most {
		return nil, errors.New("message is too large")
	}
	f := &frame{op: head[0] & 0x0f, isFinal: head[0]&0x80 != 0, body: make([]byte, size)}
	_, err = io.ReadFull(c.r, f.body)
	return f, err
}

// readSize gives the size of a body. Only a small one fits in the header, and 126 and 127 stand for a
// larger one in the next 2 or 8 bytes.
func (c *wsConn) readSize(inHeader byte) (uint64, error) {
	var ext [8]byte
	switch inHeader {
	case 126:
		_, err := io.ReadFull(c.r, ext[:2])
		return uint64(binary.BigEndian.Uint16(ext[:2])), err
	case 127:
		_, err := io.ReadFull(c.r, ext[:])
		return binary.BigEndian.Uint64(ext[:]), err
	}
	return uint64(inHeader), nil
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
