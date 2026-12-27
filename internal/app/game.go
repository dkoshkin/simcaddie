// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"fmt"
	"net"
	"slices"
	"time"

	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

// How the connection to Pureplay is doing.
const (
	linkSearching = "searching" // Pureplay is not running, or accessories are off
	linkApprove   = "approve"   // waiting for the player to approve us
	linkRefused   = "refused"   // needs a click before we ask again
	linkConnected = "connected"
)

const replyWithin = 5 * time.Second // before giving up on an answer

// pendingReply is a command that Pureplay has not answered yet.
type pendingReply struct {
	done  func(*pureplay.Reply) // gets nil when there will be no answer
	until time.Time
}

// game is what Pureplay last told us.
type game struct {
	link      string // one of the link... constants
	control   bool   // the player allowed "Aim and club"
	isPlaying bool   // a round is being played
	players   []pureplay.Player
	active    int // playerId who is up, 0 when nobody is
	shot      string
	allowed   []string // commands Pureplay accepts right now
	blockers  []string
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

// onEvent applies one event. The caller holds a.mu.
func (a *App) onEvent(e pureplay.Event) {
	switch e := e.(type) {
	case *pureplay.Snapshot:
		a.game.isPlaying, a.game.players, a.game.active = e.Playing, e.Players, e.Active
		a.learnClubs()
		a.setReadiness(e.Readiness)
	case *pureplay.Readiness:
		a.setReadiness(e)
	case *pureplay.ShotStarted:
		a.game.active = e.PlayerID
		if p := a.player(e.PlayerID); p != nil {
			p.ClubID, p.Distance = e.ClubID, e.Distance
			p.Ball, p.Aim = nil, nil // from the shot before
		}
		a.startShot(e.ShotID)
	case *pureplay.ShotLaunched:
		// A club asked for from here on is for the next shot. When someone on another PC hits,
		// a club that is waiting is still for this PC's next shot.
		if a.active() != nil {
			a.dropWant("The shot was hit first.")
		}
	case *pureplay.ClubChanged:
		if p := a.player(e.PlayerID); p != nil {
			p.ClubID = e.ClubID
		}
		if e.PlayerID == a.game.active && e.ByHand() {
			a.dropWant("You chose a club in Pureplay instead.")
		}
		a.apply()
	case *pureplay.BagChanged:
		if p := a.player(e.PlayerID); p != nil {
			p.Bag = e.Bag
		}
		a.learnClubs()
		a.apply()
	}
}

func (a *App) setReadiness(r *pureplay.Readiness) {
	a.game.allowed, a.game.blockers = nil, nil
	if r == nil {
		return
	}
	a.game.blockers = r.Blockers
	if r.Controllable {
		a.game.allowed = r.AllowedCommands
	}
	if r.PlayerID != nil {
		a.game.active = *r.PlayerID
	}
	if r.ShotID != nil {
		a.startShot(*r.ShotID)
	}
	a.apply()
}

func (a *App) startShot(id string) {
	if id != a.game.shot {
		a.game.shot = id
		if a.want != nil && a.want.done {
			a.want = nil // it was for the shot before
		}
	}
}

// command sends one command for the player who is up and reports how it went.
func (a *App) command(name string, data map[string]any, e *Entry, done func(pureplay.Reply) string) {
	if problem := a.linkProblem(); problem != "" {
		e.finish(false, "%s", problem)
		return
	}
	if a.active() == nil || !slices.Contains(a.game.allowed, name) {
		e.finish(false, "Pureplay cannot do that right now.")
		return
	}
	a.send(name, data, func(r *pureplay.Reply) {
		switch {
		case r == nil:
			e.finish(false, "Pureplay did not answer.")
		case !r.OK:
			e.finish(false, "Pureplay did not accept it.")
		default:
			e.finish(true, "%s", done(*r))
			return
		}
		a.sound(false)
	})
}

func (a *App) send(name string, data map[string]any, done func(*pureplay.Reply)) {
	if data == nil {
		data = map[string]any{}
	}
	data["playerId"] = a.game.active
	a.commandNo++
	id := fmt.Sprint("c-", a.commandNo)
	a.pending[id] = pendingReply{done: done, until: time.Now().Add(replyWithin)}
	a.client.Send(id, name, data)
}

// reply gives a command its answer, or nil if there is none. An answer that comes too late is ignored.
func (a *App) reply(id string, r *pureplay.Reply) {
	if p, ok := a.pending[id]; ok {
		delete(a.pending, id)
		p.done(r)
	}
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

func (a *App) player(id int) *pureplay.Player {
	for i := range a.game.players {
		if a.game.players[i].ID == id {
			return &a.game.players[i]
		}
	}
	return nil
}

// active is the player who is up, if they are on this PC.
func (a *App) active() *pureplay.Player {
	if p := a.player(a.game.active); p != nil && p.Bag != nil {
		return p
	}
	return nil
}

// learnClubs keeps the club names of everyone on this PC, so they can be said.
func (a *App) learnClubs() {
	var clubs []phrases.Club
	for _, p := range a.game.players {
		for _, c := range p.Bag {
			c.Owner = p.Name
			clubs = append(clubs, c)
		}
	}
	if len(clubs) > 0 && !slices.Equal(clubs, a.cfg.Bags) {
		a.cfg.Bags = clubs
		a.save()
		a.rebuild()
	}
}
