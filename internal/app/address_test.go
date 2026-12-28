// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dkoshkin/simcaddie/internal/config"
	"github.com/dkoshkin/simcaddie/internal/pureplay"
	"github.com/dkoshkin/simcaddie/test/fakes"
)

const (
	elsewhere = "192.0.2.1" // reserved for documentation, so it is never this computer
	otherPort = "sim-pc:9771"
)

// saved is what is in the settings file now.
func saved(t *testing.T, a *App) config.Config {
	t.Helper()
	cfg, err := config.Load(a.opts.SettingsPath)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestSavePureplayAddress(t *testing.T) {
	a, _ := newTestApp(t)
	for _, x := range []struct{ typed, stored, shown string }{
		{" 192.0.2.1 ", "192.0.2.1:9770", "192.0.2.1"},
		{"Sim-PC:9771", otherPort, otherPort},
		{"", "", ""},
	} {
		setAddress(t, a, x.typed)
		if got := saved(t, a).Pureplay; got != x.stored {
			t.Errorf("%q: saved %q, want %q", x.typed, got, x.stored)
		}
		if got := a.view().PureplayCfg; got.Addr != x.shown || got.Fixed {
			t.Errorf("%q: shows %+v", x.typed, got)
		}
	}
}

func TestBadPureplayAddress(t *testing.T) {
	a, g := play(t)
	before := saved(t, a).Pureplay
	for typed, part := range map[string]string{
		"http://192.0.2.1": "without http", "::1": "IPv4", "192.0.2.1:99999": "port", "sim pc": "not an IP address",
	} {
		resp := ask(t, a, http.MethodPost, "/api/do", `{"do":"pureplay","name":"`+typed+`"}`)
		if got := text(t, resp); resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(got, part) {
			t.Errorf("%s: %s: %s", typed, resp.Status, got)
		}
	}
	if got := saved(t, a).Pureplay; got != before {
		t.Errorf("saved %q", got)
	}
	g.NewShot(1, "d") // still the same connection
	ready(t, a)
	if g.Prompts() != 1 {
		t.Error("connected again")
	}
}

func TestChangePureplayAddress(t *testing.T) {
	a, first := play(t)
	first.NewShot(1, "d")
	ready(t, a)
	second, addr := fakes.ServeGame(t)

	setAddress(t, a, addr)
	if s := a.view(); s.Pureplay.Link != linkSearching || s.Player != "" {
		t.Errorf("kept the round from the first game: %+v", s)
	}
	connected(t, a)
	until(t, "the first connection closed", func() bool { return !first.Connected() })
	second.NewShot(1, "d")
	ready(t, a)
	a.say(saySevenIron)
	until(t, "7 iron", func() bool { return second.Current() == "7" && a.last().State == stateDone })
	if got := first.Commands(); len(got) != 0 {
		t.Errorf("the first game was sent %v", got)
	}
	first.NewShot(1, "9") // nobody is listening
	time.Sleep(50 * time.Millisecond)
	if got := a.view().Club; got != sevenIron {
		t.Errorf("shows %s", got)
	}

	setAddress(t, a, addr) // the same one, so nothing changes
	if a.view().Pureplay.Link != linkConnected {
		t.Error("saving the same address disconnected")
	}
}

func TestChangeAddressWhileWaiting(t *testing.T) {
	// Accepts connections and says nothing, so that connecting to it hangs.
	silent, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = silent.Close() }()
	refusing, refusingAddr := fakes.ServeGame(t)
	refusing.Refuse(4403)

	for name, x := range map[string]struct {
		addr string
		link linkState
	}{
		"refused": {refusingAddr, linkRefused},
		"hanging": {silent.Addr().String(), linkSearching},
		"closed":  {"127.0.0.1:1", linkSearching},
	} {
		t.Run(name, func(t *testing.T) {
			_, addr := fakes.ServeGame(t)
			a, _ := newTestApp(t)
			setAddress(t, a, x.addr)
			runGame(t, a)
			until(t, string(x.link), func() bool { return a.view().Pureplay.Link == x.link })
			time.Sleep(100 * time.Millisecond) // into the wait before the next attempt
			began := time.Now()
			setAddress(t, a, addr)
			connected(t, a)
			if took := time.Since(began); took > 700*time.Millisecond { // attempts are at least a second apart
				t.Errorf("took %v", took)
			}
		})
	}
}

func TestChangeAddressAnswersEverything(t *testing.T) {
	a, g := play(t)
	g.NewShot(1, "d")
	ready(t, a)
	g.Mute()
	a.say("jupiter aim left")
	g.Hit()
	until(t, "the ball in the air", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return len(a.game.allowed) == 0
	})
	a.say(saySevenIron)
	for _, e := range a.view().History {
		if e.State != stateWaiting {
			t.Fatalf("%+v", e)
		}
	}
	setAddress(t, a, elsewhere)
	h := a.view().History
	if h[0].State != stateFailed || h[0].Result != "Pureplay disconnected." || h[1].State != stateFailed {
		t.Errorf("%+v", h)
	}
}

func TestTokenPerAddress(t *testing.T) {
	first, firstAddr := fakes.ServeGame(t)
	second, secondAddr := fakes.ServeGame(t)
	a, _ := newTestApp(t)
	setAddress(t, a, firstAddr)
	stop := runGame(t, a)
	connected(t, a)
	for _, addr := range []string{secondAddr, firstAddr, secondAddr} {
		setAddress(t, a, addr)
		connected(t, a)
	}
	stop()

	again, err := New(&a.opts)
	if err != nil {
		t.Fatal(err)
	}
	runGame(t, again)
	connected(t, again)
	if got := again.view().PureplayCfg.Addr; got != secondAddr {
		t.Errorf("started with %q", got)
	}
	setAddress(t, again, firstAddr)
	connected(t, again)
	if first.Prompts() != 1 || second.Prompts() != 1 {
		t.Errorf("asked %d and %d times", first.Prompts(), second.Prompts())
	}
}

func TestTokenRevokedForOneAddress(t *testing.T) {
	a, _ := newTestApp(t)
	a.handler.Connected("here", true)
	setAddress(t, a, elsewhere)
	a.handler.Connected("there", true)
	if cfg := saved(t, a); cfg.Token != "here" || cfg.TokenFor(elsewhere+":9770") != "there" {
		t.Fatalf("%+v", cfg)
	}
	revoked := pureplay.Disconnect{Refused: true, TokenRevoked: true}
	a.handler.Disconnected(revoked)
	if cfg := saved(t, a); cfg.Token != "here" || len(cfg.Tokens) != 0 {
		t.Errorf("%+v", cfg)
	}
	a.handler.Connected("there", true)
	setAddress(t, a, "")
	a.handler.Disconnected(revoked)
	if cfg := saved(t, a); cfg.Token != "" || cfg.TokenFor(elsewhere+":9770") != "there" {
		t.Errorf("%+v", cfg)
	}
}

func TestOldConnectionIsIgnored(t *testing.T) {
	a, _ := newTestApp(t)
	a.handler.Connected("first", true)
	old := a.handler
	setAddress(t, a, elsewhere)
	setAddress(t, a, "") // back at the old address, but over a new connection
	is := func(what string) {
		t.Helper()
		if s := a.view(); s.Pureplay.Link != linkSearching || s.Player != "" || a.cfg.Token != "first" {
			t.Errorf("used %s from the old connection: %+v", what, s)
		}
	}
	old.Approving()
	is("a question")
	old.Connected("late", true)
	is("a token")
	old.Event(&pureplay.Snapshot{Active: 1, Players: []pureplay.Player{{ID: 1, Name: "Dimitri"}}})
	if len(a.game.players) != 0 {
		t.Error("used an event from the old connection")
	}
	a.handler.Connected("first", true)
	old.Disconnected(pureplay.Disconnect{Refused: true, TokenRevoked: true})
	if a.view().Pureplay.Link != linkConnected || a.cfg.Token != "first" {
		t.Error("used a disconnect from the old connection")
	}
}

func TestKeysNeedPureplayHere(t *testing.T) {
	a, pressed := newTestApp(t)
	setAddress(t, a, elsewhere)
	a.say(sayMulligan)
	until(t, "told about it", func() bool { return a.last().State == stateFailed })
	if got := a.last().Result; got != "Keys only work when simcaddie runs on the same computer as Pureplay." {
		t.Error(got)
	}
	if len(pressed) != 0 {
		t.Error("pressed a key")
	}

	if onThisComputer("no-such-computer.invalid:9770") {
		t.Error("a name that cannot be looked up counts as this computer")
	}

	here := []string{"", "localhost:9771", "127.0.0.1"}
	own, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, addr := range own {
		if n, ok := addr.(*net.IPNet); ok && n.IP.To4() != nil {
			here = append(here, n.IP.String())
		}
	}
	for _, addr := range here {
		setAddress(t, a, addr)
		a.say(sayMulligan)
		until(t, "pressed with Pureplay at "+addr, func() bool { return a.last().State == stateDone })
		if got := <-pressed; got != mulliganKey {
			t.Error(got)
		}
	}
}

func TestStatusNamesTheAddress(t *testing.T) {
	a, _ := newTestApp(t)
	for addr, want := range map[string]string{
		"": "Not connected", "127.0.0.1:9771": "Not connected", elsewhere: "Not connected to 192.0.2.1",
		otherPort: "Not connected to sim-pc:9771",
	} {
		setAddress(t, a, addr)
		if got := a.view().Pureplay.Text; got != want {
			t.Errorf("%q: got %q, want %q", addr, got, want)
		}
	}
}

func TestPureplayFlagWins(t *testing.T) {
	a, _ := newTestApp(t)
	setAddress(t, a, elsewhere)
	g, addr := fakes.ServeGame(t)
	a.opts.PureplayAddr = addr
	flagged, err := New(&a.opts)
	if err != nil {
		t.Fatal(err)
	}
	runGame(t, flagged)
	connected(t, flagged)
	if g.Prompts() != 1 {
		t.Error("connected to something else")
	}
	if got := flagged.view().PureplayCfg; !got.Fixed || got.Addr != addr {
		t.Errorf("%+v", got)
	}
	if err := flagged.act(&action{Do: doPureplay, Name: "sim-pc"}); err == nil {
		t.Error("changed the address")
	}
	if got := saved(t, flagged).Pureplay; got != elsewhere+":9770" {
		t.Errorf("saved %q", got)
	}
	a.opts.PureplayAddr = "http://sim-pc"
	if _, err := New(&a.opts); err == nil {
		t.Error("started with a bad address")
	}
}
