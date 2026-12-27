// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package pureplaytest

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

// TestServeFakeGame runs the fake for trying the app without Pureplay:
//
//	FAKE_GAME=127.0.0.1:9770 go test -run TestServeFakeGame -timeout 0 ./...
//
// Then steer it with /shot?player=1&club=8, /hit and /choose?club=9.
func TestServeFakeGame(t *testing.T) {
	addr := os.Getenv("FAKE_GAME")
	if addr == "" {
		t.Skip("set FAKE_GAME to an address to run it")
	}
	g := New()
	// A fuller bag than the tests use, with wedges named the way players do.
	g.bag = []phrases.Club{
		{ID: "d", Type: "Driver", Name: "Driver"},
		{ID: "4w", Type: "Wood4", Name: "4 Wood"},
		{ID: "3h", Type: "Hybrid3", Name: "3 Hybrid"},
		{ID: "5h", Type: "Hybrid5", Name: "5 Hybrid"},
		{ID: "6", Type: "Iron6", Name: "6 Iron"},
		{ID: "7", Type: "Iron7", Name: "7 Iron"},
		{ID: "8", Type: "Iron8", Name: "8 Iron"},
		{ID: "9", Type: "Iron9", Name: "9 Iron"},
		{ID: "pw", Type: "PitchingWedge", Name: "PW"},
		{ID: "aw", Type: "GapWedge", Name: "AW"},
		{ID: "52", Type: "GapWedge", Name: "52"},
		{ID: "56", Type: "SandWedge", Name: "56"},
		{ID: "p", Type: "Putter", Name: "Putter"},
	}
	g.NewShot(1, "d") // Pureplay sends no clubs before a round
	mux := http.NewServeMux()
	mux.Handle("/", g)
	do := func(f func(url.Values)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			f(r.URL.Query())
			_, _ = fmt.Fprintln(w, g.Current())
		}
	}
	mux.HandleFunc("/shot", do(func(q url.Values) {
		player := 1
		if q.Get("player") == "2" {
			player = 2
		}
		g.NewShot(player, q.Get("club"))
	}))
	mux.HandleFunc("/hit", do(func(url.Values) { g.Hit() }))
	mux.HandleFunc("/choose", do(func(q url.Values) { g.Choose(q.Get("club")) }))
	mux.HandleFunc("/current", do(func(url.Values) {}))
	server := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	t.Fatal(server.ListenAndServe())
}
