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

	"github.com/dkoshkin/simcaddie/internal/audio"
	"github.com/dkoshkin/simcaddie/internal/phrases"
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
	mux.HandleFunc("GET /api/events", a.getEvents)
	mux.HandleFunc("POST /api/do", a.postDo)
	mux.HandleFunc("GET /api/mics", a.getMics)
	mux.HandleFunc("GET /api/startup", a.getStartup)
	mux.HandleFunc("POST /api/startup", a.postStartup)
	mux.HandleFunc("GET /api/recording.wav", a.getRecording)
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
		if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			http.Error(w, "open this app at http://127.0.0.1", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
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
		a.mu.Lock()
		data, _ := json.Marshal(a.state()) // these types always encode
		watch := a.watchers
		a.mu.Unlock()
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
		case <-watch:
		case <-beat.C:
			if _, err := io.WriteString(w, ": still here\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		}
	}
}

func (a *App) postDo(w http.ResponseWriter, r *http.Request) {
	var x action
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&x); err != nil {
		http.Error(w, "bad request: "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := a.act(&x); err != nil {
		http.Error(w, phrases.Sentence(err.Error())+".", http.StatusUnprocessableEntity)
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
	wanted := a.cfg.Mic.Browser || a.opts.Mic == nil
	a.mu.Unlock()
	if !wanted {
		http.Error(w, "another microphone is in use", http.StatusConflict)
		return
	}
	samples := make([]float32, len(body)/4)
	for i := range samples {
		v := math.Float32frombits(binary.LittleEndian.Uint32(body[i*4:]))
		if v >= -8 && v <= 8 { // also drops NaN
			samples[i] = v
		}
	}
	if err := a.hear("browser "+r.URL.Query().Get("session"), rate, samples, time.Now()); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) getRecording(w http.ResponseWriter, _ *http.Request) {
	a.mu.Lock()
	samples, rate := slices.Clone(a.audio), a.rate
	a.mu.Unlock()
	if len(samples) == 0 {
		http.Error(w, "nothing recorded yet", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Content-Disposition", `attachment; filename="simcaddie.wav"`)
	if _, err := w.Write(audio.EncodeWAV(samples, rate)); err != nil {
		log.Printf("send recording: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write response: %v", err)
	}
}
