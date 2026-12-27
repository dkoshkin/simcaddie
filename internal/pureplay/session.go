// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package pureplay

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"time"
)

const (
	apiVersion = 1
	pairID     = "pair"
)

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

	pair := map[string]any{"client": "simcaddie", "version": s.client.version, "token": nil}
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
	sub := map[string]any{"events": subscriptions(), "snapshot": true}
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
