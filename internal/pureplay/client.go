// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package pureplay talks to Pureplay's Accessory API. It keeps the connection up and turns
// messages into events. What to do about them is up to the app.
package pureplay

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"
)

// Close codes from tokenRevoked to lastRefusal mean the player has to act.
const (
	tokenRevoked = 4401
	lastRefusal  = 4408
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
	NoAnswer     bool // nothing accepted the connection, so Pureplay is not running or cannot be reached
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
			wait.next = firstWait
		}
	}
}

// disconnected works out why a session ended and tells the handler.
func (c *Client) disconnected(err error, retryAfter time.Duration) Disconnect {
	why := Disconnect{NoAnswer: isNoAnswer(err)}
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
