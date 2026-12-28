// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"embed"
	"encoding/binary"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"math"
	"net"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/dkoshkin/simcaddie"
)

//go:embed web
var webFiles embed.FS

// Handler serves the web page and what it needs, to this PC only.
func (a *App) Handler() http.Handler {
	web, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err) // the directory is embedded, so this is a build mistake
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(web))
	mux.Handle("GET /licenses/", http.FileServerFS(simcaddie.Notices))
	mux.HandleFunc("GET /LICENSE.txt", getLicense)
	mux.HandleFunc("GET /api/events", a.getEvents)
	mux.HandleFunc("POST /api/do", a.postDo)
	mux.HandleFunc("GET /api/mics", a.getMics)
	mux.HandleFunc("GET /api/startup", a.getStartup)
	mux.HandleFunc("POST /api/startup", a.postStartup)
	mux.HandleFunc("GET /api/speakers", a.getSpeakers)
	mux.HandleFunc("POST /api/speakers/test", a.postTestSpeaker)
	mux.HandleFunc("POST /api/audio", a.postAudio)
	return localOnly(http.NewCrossOriginProtection().Handler(mux))
}

// localOnly rejects requests that reach this app through another site's hostname.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "localhost" && !net.ParseIP(host).IsLoopback() {
			http.Error(w, "open this app at http://127.0.0.1", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func getLicense(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if _, err := w.Write(simcaddie.License); err != nil {
		log.Printf("send license: %v", err)
	}
}

// getMics lists the microphones that can be read without the web page.
func (a *App) getMics(w http.ResponseWriter, _ *http.Request) {
	names := []string{}
	if a.opts.Mic != nil {
		names = append(names, a.opts.Mic.List()...)
	}
	writeJSON(w, names)
}

// getEvents streams the whole state each time it changes.
func (a *App) getEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	rc := http.NewResponseController(w)
	var last []byte
	beat := time.NewTicker(15 * time.Second)
	defer beat.Stop()
	for {
		data, changed := a.encodedState()
		if !bytes.Equal(data, last) {
			last = data
			if _, err := w.Write(slices.Concat([]byte("data: "), data, []byte("\n\n"))); err != nil {
				return
			}
			if rc.Flush() != nil {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-changed:
		case <-beat.C:
			if _, err := io.WriteString(w, ": still here\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		}
	}
}

// encodedState is what the page shows now, and a channel that closes when that may have changed.
func (a *App) encodedState() (data []byte, changed <-chan struct{}) {
	a.mu.Lock()
	defer a.mu.Unlock()
	data, _ = json.Marshal(a.state()) // these types always encode
	return data, a.watchers
}

func (a *App) postDo(w http.ResponseWriter, r *http.Request) {
	var x action
	if !readJSON(w, r, &x) {
		return
	}
	if err := a.act(&x); err != nil {
		writeProblem(w, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// postAudio takes mono little-endian float32 samples from the browser's microphone.
func (a *App) postAudio(w http.ResponseWriter, r *http.Request) {
	rate, err := strconv.Atoi(r.URL.Query().Get("rate"))
	body, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
	if err != nil || readErr != nil || len(body)%4 != 0 {
		http.Error(w, "bad audio", http.StatusBadRequest)
		return
	}
	a.mu.Lock()
	isUnwanted := a.usesOwnMic()
	a.mu.Unlock()
	if isUnwanted {
		http.Error(w, "another microphone is in use", http.StatusConflict)
		return
	}
	source := "browser " + r.URL.Query().Get("session")
	if err := a.hear(source, rate, decodeSamples(body), time.Now()); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeSamples(body []byte) []float32 {
	samples := make([]float32, len(body)/4)
	for i := range samples {
		v := math.Float32frombits(binary.LittleEndian.Uint32(body[i*4:]))
		if v >= -8 && v <= 8 { // also drops NaN
			samples[i] = v
		}
	}
	return samples
}

// readJSON reads a small request. When it cannot, it has answered that and returns false.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(v); err != nil {
		http.Error(w, "bad request: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

// writeProblem answers with text that the page shows to the player.
func writeProblem(w http.ResponseWriter, problem string) {
	http.Error(w, sentence(problem), http.StatusUnprocessableEntity)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write response: %v", err)
	}
}
