// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package pureplay talks to Pureplay's Accessory API. It keeps the connection up and turns
// messages into events. What to do about them is up to the app.
package pureplay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"slices"
	"sync"
	"time"
)

const (
	maxWait      = 30 * time.Second // between attempts to connect
	maxWaitHere  = 5 * time.Second  // the same, while Pureplay is not running on this computer
	steadyAfter  = 10 * time.Second // a connection that lasted this long starts the wait over
	apiVersion   = 1
	tokenRevoked = 4401 // close codes from here to lastRefusal mean the player has to act
	lastRefusal  = 4408
	pairID       = "pair"
)

// Handler is told what happens, one call at a time and in order.
type Handler interface {
	// Approving is called while the player is being asked to approve this app.
	Approving()
	// Connected gives the token to use next time, and whether commands may be sent.
	Connected(token string, control bool)
	Event(e Event)
	// Reply answers the command sent with this id.
	Reply(id string, r Reply)
	// Disconnected is called after every failed or ended connection. No more replies come for
	// commands sent before it.
	Disconnected(why Disconnect)
}

// Disconnect says what is needed before connecting can work again.
type Disconnect struct {
	Refused      bool // not trying again until Reconnect is called
	TokenRevoked bool // the saved token is no longer any good
}

// Client keeps a connection to the game.
type Client struct {
	addr      string
	version   string // of this app, shown in Pureplay
	token     string // only used by Run
	handler   Handler
	reconnect chan struct{}

	mu   sync.Mutex
	conn *wsConn // the latest connection, which may have ended
}

// NewClient makes a client. The token is the one from the last Connected call, or "".
func NewClient(addr, version, token string, handler Handler) *Client {
	return &Client{
		addr: addr, version: version, token: token, handler: handler, reconnect: make(chan struct{}, 1),
	}
}

// Reconnect tries again now, also after a refusal.
func (c *Client) Reconnect() {
	select {
	case c.reconnect <- struct{}{}:
	default:
	}
}

// Send sends a command without waiting for the network. Call it only while connected. Either
// Reply is called with this id, or Disconnected.
func (c *Client) Send(id, command string, data map[string]any) {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	go func() {
		if err := send(conn, request{Type: "command", ID: id, Command: command, Data: data}); err != nil {
			log.Printf("pureplay: %v", err)
			_ = conn.Close() // the reader sees this and reconnects
		}
	}()
}

// Run connects, and connects again whenever that ends, until ctx is done.
func (c *Client) Run(ctx context.Context) {
	wait := newBackoff(c.addr)
	for ctx.Err() == nil {
		began := time.Now()
		s := &session{client: c}
		err := s.run(ctx)
		why := c.disconnected(err, s.retryAfter)
		if s.paired || why.Refused {
			log.Printf("pureplay: %v", err)
		}
		pause := wait.after(err, time.Since(began), s.retryAfter)
		var timer <-chan time.Time
		if !why.Refused {
			timer = time.After(pause)
		}
		select {
		case <-ctx.Done():
		case <-timer:
		case <-c.reconnect:
			wait.next = time.Second
		}
	}
}

// backoff is how long to wait between attempts to connect.
type backoff struct {
	here bool // Pureplay is on this computer
	next time.Duration
}

func newBackoff(addr string) *backoff {
	host, _, _ := net.SplitHostPort(addr)
	ip := net.ParseIP(host)
	return &backoff{here: ip != nil && ip.IsLoopback(), next: time.Second}
}

// after is the wait after an attempt that ended with err and lasted this long. Trying often is
// only fine while nothing accepts the connection, because Pureplay then never sees it. It is never
// less than asked, which is what Pureplay said to wait.
func (b *backoff) after(err error, lasted, asked time.Duration) time.Duration {
	if lasted > steadyAfter {
		b.next = time.Second
	}
	if failed, ok := errors.AsType[*net.OpError](err); ok && failed.Op == "dial" && b.here {
		b.next = min(b.next, maxWaitHere)
	}
	wait := max(b.next, asked)
	b.next = min(b.next*2, maxWait)
	return wait
}

// disconnected works out why a session ended and tells the handler.
func (c *Client) disconnected(err error, retryAfter time.Duration) Disconnect {
	var why Disconnect
	if closed, ok := errors.AsType[closeError](err); ok {
		why.Refused = closed.Code >= tokenRevoked && closed.Code <= lastRefusal
		why.TokenRevoked = closed.Code == tokenRevoked
	}
	if why.TokenRevoked {
		c.token = ""
	}
	// Without a token every attempt puts a prompt in the game, so after a refusal
	// or a cooldown wait for the player to ask again.
	why.Refused = why.Refused || (retryAfter > 0 && c.token == "")
	c.handler.Disconnected(why)
	return why
}

// session is one connection.
type session struct {
	client     *Client
	conn       *wsConn
	paired     bool
	seq        int           // of the last event
	retryAfter time.Duration // how long Pureplay asked us to wait before the next connection
}

func (s *session) run(ctx context.Context) error {
	conn, err := wsDial(ctx, s.client.addr, "binary")
	if err != nil {
		return err
	}
	closeConn := func() { _ = conn.Close() }
	defer closeConn()
	defer context.AfterFunc(ctx, closeConn)()

	s.conn = conn
	s.client.mu.Lock()
	s.client.conn = conn
	s.client.mu.Unlock()

	pair := map[string]any{"client": "SimCaddie", "version": s.client.version, "token": nil}
	if s.client.token != "" {
		pair["token"] = s.client.token
	}
	if err := send(conn, request{Type: "pair", ID: pairID, Data: pair}); err != nil {
		return err
	}
	for {
		raw, err := conn.Read()
		if err != nil {
			return err
		}
		var m message
		if err := json.Unmarshal(raw, &m); err != nil {
			log.Printf("pureplay: unreadable message: %v", err)
			continue
		}
		if err := s.handle(&m); err != nil {
			return err
		}
	}
}

// handle returns an error when the connection is of no more use.
func (s *session) handle(m *message) error {
	switch m.Type {
	case "hello":
		var hello struct{ Version int }
		if err := json.Unmarshal(m.Data, &hello); err != nil || hello.Version != apiVersion {
			s.retryAfter = time.Minute
			return fmt.Errorf("unsupported Accessory API version %d", hello.Version)
		}
	case "pairing.pending":
		s.client.handler.Approving()
	case "paired":
		return s.onPaired(m)
	case "response":
		s.onResponse(m)
	case "event":
		s.onEvent(m)
	}
	return nil
}

func (s *session) onPaired(m *message) error {
	var p struct {
		Token  string   `json:"token"`
		Scopes []string `json:"scopes"`
	}
	if err := json.Unmarshal(m.Data, &p); err != nil {
		return err
	}
	s.paired, s.client.token = true, p.Token
	s.client.handler.Connected(p.Token, slices.Contains(p.Scopes, "control"))
	log.Printf("pureplay: connected, scopes %v", p.Scopes)
	sub := map[string]any{"events": subscriptions, "snapshot": true}
	return send(s.conn, request{Type: "subscribe", ID: "sub", Data: sub})
}

func (s *session) onResponse(m *message) {
	if m.Error != nil {
		if m.Error.RetryAfterMs > 0 && (m.ID == nil || *m.ID == pairID) {
			s.retryAfter = time.Duration(m.Error.RetryAfterMs) * time.Millisecond
		}
		log.Printf("pureplay: %s: %s", m.Error.Code, m.Error.Message)
	}
	if m.ID != nil {
		s.client.handler.Reply(*m.ID, Reply{OK: m.OK, Data: m.Data})
	}
}

func (s *session) onEvent(m *message) {
	if s.seq != 0 && m.Seq != s.seq+1 && m.Event != snapshotEvent {
		s.requestSnapshot() // some events were missed
	}
	s.seq = m.Seq
	e, refresh, err := decodeEvent(m.Event, m.Data)
	if err != nil {
		log.Printf("pureplay: %v", err)
	}
	if e != nil {
		s.client.handler.Event(e)
	}
	if refresh {
		s.requestSnapshot()
	}
}

func (s *session) requestSnapshot() {
	if err := send(s.conn, request{Type: "state.get", ID: "state"}); err != nil {
		log.Printf("pureplay: %v", err)
	}
}

func send(conn *wsConn, r request) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return conn.Write(data)
}
