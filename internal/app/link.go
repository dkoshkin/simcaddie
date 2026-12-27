// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"net"
	"slices"

	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

// linkState is how the connection to Pureplay is doing. The page looks for these.
type linkState string

const (
	linkSearching linkState = "searching" // Pureplay is not running, or accessories are off
	linkApprove   linkState = "approve"   // waiting for the player to approve us
	linkRefused   linkState = "refused"   // needs a click before we ask again
	linkConnected linkState = "connected"
)

// useGame makes the client for an address. What the one before it still reports is ignored.
func (a *App) useGame(addr string) {
	a.handler = &gameHandler{App: a, addr: addr}
	a.client = pureplay.NewClient(addr, a.opts.Version, a.cfg.TokenFor(addr), a.handler)
}

// runGame keeps a connection to the chosen address, until ctx is done.
func (a *App) runGame(ctx context.Context) {
	for ctx.Err() == nil {
		a.mu.Lock()
		client := a.client
		a.mu.Unlock()
		clientCtx, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { client.Run(clientCtx); close(done) }()
		a.waitForNewGame(ctx, client)
		stop()
		<-done
	}
}

// waitForNewGame returns when the app uses another client than this one, or ctx is done.
func (a *App) waitForNewGame(ctx context.Context, client *pureplay.Client) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.gameChanged:
		}
		a.mu.Lock()
		changed := a.client != client
		a.mu.Unlock()
		if changed {
			return
		}
	}
}

// gameHandler applies what the Pureplay client for one address reports.
type gameHandler struct {
	*App
	addr string
}

// update runs f, unless the app has moved on to another address since.
func (h *gameHandler) update(f func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.handler == h {
		f()
		h.followPureplay()
		h.changed()
	}
}

func (h *gameHandler) Approving() {
	h.update(func() { h.game.link = linkApprove })
}

func (h *gameHandler) Connected(token string, control bool) {
	h.update(func() {
		h.game.link, h.game.control = linkConnected, control
		if h.cfg.TokenFor(h.addr) != token {
			h.cfg.SetToken(h.addr, token)
			h.save()
		}
	})
}

func (h *gameHandler) Event(e pureplay.Event) {
	h.update(func() { h.onEvent(e) })
}

func (h *gameHandler) Reply(id string, r pureplay.Reply) {
	h.update(func() { h.reply(id, &r) })
}

func (h *gameHandler) Disconnected(why pureplay.Disconnect) {
	h.update(func() {
		if why.TokenRevoked {
			h.cfg.SetToken(h.addr, "")
			h.save()
		}
		h.game = game{link: linkSearching}
		if why.Refused {
			h.game.link = linkRefused
		}
		h.linkLost()
	})
}

// linkLost answers everything that was waiting for Pureplay.
func (a *App) linkLost() {
	for id := range a.pending {
		a.reply(id, nil)
	}
	a.dropWant("Pureplay disconnected.")
}

// linkProblem says why nothing can be sent to Pureplay, or "". The page shows names between asterisks in bold.
func (a *App) linkProblem() string {
	switch {
	case a.game.link != linkConnected:
		return "Pureplay is not connected."
	case !a.game.control:
		return "Pureplay only lets simcaddie read. Remove it in *Settings > Accessories*, then choose *Aim and club*."
	case slices.Contains(a.game.blockers, "controls_disabled"):
		return "In Pureplay, open *Settings > Accessories* and turn on *Let Apps Change Aim and Club*."
	}
	return ""
}

func (a *App) linkStatus() status {
	s := status{Link: a.game.link}
	switch a.game.link {
	case linkConnected:
		s.OK, s.Text = a.game.control, "Connected"
		if !a.game.control {
			s.Text = "Connected, read only"
		}
	case linkApprove:
		s.Text = "Needs approval"
	case linkRefused:
		s.Text = "Not approved"
	default:
		s.Text = "Not connected"
		if host, _, err := net.SplitHostPort(a.handler.addr); err != nil || !isLoopback(host) {
			s.Text += " to " + pureplay.ShortAddress(a.handler.addr)
		}
	}
	return s
}
