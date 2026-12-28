// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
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
	a.addr = addr
	a.handler = &gameHandler{app: a, addr: addr}
	a.client = pureplay.NewClient(addr, a.opts.Version, a.cfg.TokenFor(addr), a.handler)
}

// runGame keeps a connection to the chosen address, until ctx is done.
func (a *App) runGame(ctx context.Context) {
	for ctx.Err() == nil {
		a.mu.Lock()
		client := a.client
		a.gameChanged.clear() // this is already what it changed to
		a.mu.Unlock()
		clientCtx, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { client.Run(clientCtx); close(done) }()
		select {
		case <-ctx.Done():
		case <-a.gameChanged:
		}
		stop()
		<-done
	}
}

// gameHandler applies what the Pureplay client for one address reports.
type gameHandler struct {
	app  *App
	addr string
}

// update runs f, unless the app has moved on to another address since.
func (h *gameHandler) update(f func(a *App)) {
	h.app.update(func() {
		if h.app.handler == h {
			f(h.app)
		}
	})
}

func (h *gameHandler) Approving() {
	h.update(func(a *App) { a.game.link = linkApprove })
}

func (h *gameHandler) Connected(token string, control bool) {
	h.update(func(a *App) {
		a.game.link, a.game.control = linkConnected, control
		a.game.lostRound = false
		if a.cfg.TokenFor(h.addr) != token {
			a.cfg.SetToken(h.addr, token)
			a.save()
		}
	})
}

func (h *gameHandler) Event(e pureplay.Event) {
	h.update(func(a *App) { a.onEvent(e) })
}

func (h *gameHandler) Reply(id string, r pureplay.Reply) {
	h.update(func(a *App) { a.reply(id, &r) })
}

func (h *gameHandler) Disconnected(why pureplay.Disconnect) {
	h.update(func(a *App) {
		if why.TokenRevoked {
			a.cfg.SetToken(h.addr, "")
			a.save()
		}
		// On this computer, no answer means that Pureplay is closed. On another one, the network may be down.
		lostRound := a.game.lostRound || a.game.isPlaying && !pureplay.IsLocal(h.addr)
		a.hadGame = a.hadGame || a.game.link == linkConnected
		a.game = game{link: linkSearching, isClosed: why.NoAnswer && !lostRound, lostRound: lostRound}
		if why.Refused {
			a.game.link = linkRefused
		}
		if a.game.isClosed && a.hadGame {
			a.hadGame = false
			a.checkChanged.send() // a good moment for an update
		}
		a.linkLost()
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
		if !pureplay.IsLocal(a.addr) {
			s.Text += " to " + pureplay.ShortAddress(a.addr)
		}
	}
	return s
}
